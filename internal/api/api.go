package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"or-monitor/internal/aggregate"
)

// ---------- Plan 1 单库 Server（保留兼容） ----------

type TrendSource interface {
	QueryTrend(startDate, endDate int) ([]aggregate.MinuteRow, error)
}
type DropSource interface {
	Dropped() int64
}

type Server struct {
	trend TrendSource
	drops DropSource
	http  *http.Server
}

func New(trend TrendSource, drops DropSource) *Server { return &Server{trend: trend, drops: drops} }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/system/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]int64{"dropped": s.drops.Dropped()})
	})
	mux.HandleFunc("/api/v1/stats/trend", func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		end, _ := strconv.Atoi(r.URL.Query().Get("end"))
		rows, err := s.trend.QueryTrend(start, end)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"rows": rows})
	})
	return mux
}
func (s *Server) ListenAndServe(addr string) error {
	s.http = &http.Server{Addr: addr, Handler: s.Handler()}
	return s.http.ListenAndServe()
}
func (s *Server) Shutdown() {
	if s.http != nil {
		s.http.Shutdown(context.Background())
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// ---------- 多站 ShardedServer + DTO ----------

type TopItem struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}
type LogQuery struct {
	StartDate, EndDate int
	StatusMin, TakeMin int
	Spider             int
	SpiderID           int
	CursorTS, CursorID int64
	Limit              int
}
type LogItem struct {
	ID          int64  `json:"id"`
	TS          int64  `json:"ts"`
	IP          string `json:"ip"`
	URI         string `json:"uri"`
	UA          string `json:"ua"`
	Status      int    `json:"status"`
	TakeMs      int    `json:"take_ms"`
	Device      int    `json:"device"`
	SpiderState int    `json:"spider_state"`
	SentBytes   int64  `json:"sent_bytes"`
}
type ClientDist struct {
	Devices     map[int]int64 `json:"devices"`
	Browsers    []TopItem     `json:"browsers"`
	OS          []TopItem     `json:"os"`
	Approximate bool          `json:"approximate"`
}
type RegionItem struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}
type SpiderItem struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}
type RealtimeSecond struct {
	TS        int64 `json:"ts"`
	Requests  int64 `json:"requests"`
	QPS       int64 `json:"qps"`
	AvgTakeMs int64 `json:"avg_take_ms"`
	UpBytes   int64 `json:"up_bytes"`
	DownBytes int64 `json:"down_bytes"`
}
type RealtimeMinute struct {
	TS    int64 `json:"ts"`
	Users int64 `json:"users"`
}
type RealtimeActive struct {
	Minutes []RealtimeMinute `json:"minutes"`
	Total   int64            `json:"total"`
}
type RealtimeView struct {
	Seconds   []RealtimeSecond `json:"seconds"`
	Active10m RealtimeActive   `json:"active_10m"`
}
type SummaryView struct {
	PV          int64 `json:"pv"`
	UV          int64 `json:"uv"`
	IP          int64 `json:"ip"`
	Requests    int64 `json:"requests"`
	Bytes       int64 `json:"bytes"`
	Spider      int64 `json:"spider"`
	Approximate bool  `json:"approximate"`
}
type SiteRankItem struct {
	ID       int64  `json:"id"`
	Host     string `json:"host"`
	PV       int64  `json:"pv"`
	UV       int64  `json:"uv"`
	IP       int64  `json:"ip"`
	Requests int64  `json:"requests"`
	Bytes    int64  `json:"bytes"`
	Spider   int64  `json:"spider"`
}
type SiteView struct {
	ID     int64  `json:"id"`
	Host   string `json:"host"`
	Status int    `json:"status"`
}
type ConfigView struct {
	DetailDays int  `json:"detail_days"`
	MinuteDays int  `json:"minute_days"`
	HourlyDays int  `json:"hourly_days"`
	DailyDays  int  `json:"daily_days"`
	IsCDN      bool `json:"is_cdn"`
}

type QuerySvc interface {
	Top(site int64, kind string, startDate, endDate, limit int) ([]TopItem, bool)
	Logs(site int64, f LogQuery) []LogItem
	Clients(site int64, startDate, endDate int) ClientDist
	Regions(site int64, startDate, endDate, limit int) ([]RegionItem, bool)
	Spiders(site int64, startDate, endDate int) ([]SpiderItem, bool)
	Status(site int64, startDate, endDate int) (map[string]int64, bool)
	Realtime(site int64) RealtimeView
	TrendSite(site int64, granularity string, startDate, endDate int) ([]aggregate.TrendRow, bool, error)
	UVRange(site int64, s, e int) uint64
	Summary(site int64, startDate, endDate int) SummaryView
	SitesRank(metric string, startDate, endDate int, order string, limit int) []SiteRankItem
}
type SiteSvc interface {
	List(status int) []SiteView
	Promote(id int64) error
	Ignore(id int64) error
	Merge(id, target int64) error
}
type AuthSvc interface {
	Login(pw string) (string, bool)
	Middleware(http.Handler) http.Handler
	ChangePassword(old, new string) bool
}
type ConfigSvc interface {
	Get() ConfigView
	Put(ConfigView) error
}
type HealthSvc interface {
	Dropped() int64
	NoIngest() bool
}
type Deps struct {
	Query  QuerySvc
	Sites  SiteSvc
	Auth   AuthSvc
	Config ConfigSvc
	Health HealthSvc
	Web    http.Handler
}

type ShardedServer struct {
	d    Deps
	http *http.Server
}

func NewSharded(d Deps) *ShardedServer { return &ShardedServer{d: d} }

func qInt(r *http.Request, k string) int { n, _ := strconv.Atoi(r.URL.Query().Get(k)); return n }
func qI64(r *http.Request, k string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
	return n
}

func (s *ShardedServer) Handler() http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("/api/v1/auth/login", s.handleLogin)
	if s.d.Web != nil {
		root.Handle("/", s.d.Web)
	}
	api := http.NewServeMux()
	api.HandleFunc("/api/v1/auth/password", s.handleChangePassword)
	api.HandleFunc("/api/v1/system/status", s.handleStatus)
	api.HandleFunc("/api/v1/realtime", s.handleRealtime)
	api.HandleFunc("/api/v1/stats/trend", s.handleTrend)
	api.HandleFunc("/api/v1/stats/summary", s.handleSummary)
	api.HandleFunc("/api/v1/sites/rank", s.handleSitesRank)
	api.HandleFunc("/api/v1/stats/uv", s.handleUV)
	api.HandleFunc("/api/v1/stats/top", s.handleTop)
	api.HandleFunc("/api/v1/stats/status", s.handleStatusDist)
	api.HandleFunc("/api/v1/stats/clients", s.handleClients)
	api.HandleFunc("/api/v1/stats/regions", s.handleRegions)
	api.HandleFunc("/api/v1/spiders", s.handleSpiders)
	api.HandleFunc("/api/v1/logs", s.handleLogs)
	api.HandleFunc("/api/v1/sites", s.handleSites)
	api.HandleFunc("/api/v1/sites/pending", s.handlePending)
	api.HandleFunc("/api/v1/sites/merge", s.handleMerge)
	api.HandleFunc("/api/v1/sites/", s.handleSiteAction)
	api.HandleFunc("/api/v1/config", s.handleConfig)
	if s.d.Auth != nil {
		root.Handle("/api/v1/", s.d.Auth.Middleware(api))
	} else {
		root.Handle("/api/v1/", api)
	}
	return root
}

func (s *ShardedServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	tok, ok := s.d.Auth.Login(body.Password)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, map[string]string{"token": tok})
}

func (s *ShardedServer) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct{ Old, New string }
	json.NewDecoder(r.Body).Decode(&body)
	if !s.d.Auth.ChangePassword(body.Old, body.New) {
		http.Error(w, "bad password", http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *ShardedServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"dropped": s.d.Health.Dropped(), "no_ingest": s.d.Health.NoIngest()})
}

func (s *ShardedServer) handleRealtime(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.d.Query.Realtime(qI64(r, "site")))
}

func (s *ShardedServer) handleTrend(w http.ResponseWriter, r *http.Request) {
	gran := r.URL.Query().Get("granularity")
	if gran == "" {
		gran = "minute"
	}
	rows, approx, err := s.d.Query.TrendSite(qI64(r, "site"), gran, qInt(r, "start"), qInt(r, "end"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"rows": rows, "approximate": approx})
}

func (s *ShardedServer) handleSummary(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.d.Query.Summary(qI64(r, "site"), qInt(r, "start"), qInt(r, "end")))
}

func (s *ShardedServer) handleSitesRank(w http.ResponseWriter, r *http.Request) {
	metric := r.URL.Query().Get("metric")
	if metric == "" {
		metric = "pv"
	}
	order := r.URL.Query().Get("order")
	if order == "" {
		order = "desc"
	}
	items := s.d.Query.SitesRank(metric, qInt(r, "start"), qInt(r, "end"), order, qInt(r, "limit"))
	writeJSON(w, map[string]any{"sites": items, "approximate": false})
}

func (s *ShardedServer) handleUV(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"uv": s.d.Query.UVRange(qI64(r, "site"), qInt(r, "start"), qInt(r, "end"))})
}

func (s *ShardedServer) handleTop(w http.ResponseWriter, r *http.Request) {
	limit := qInt(r, "limit")
	if limit == 0 {
		limit = 10
	}
	items, approx := s.d.Query.Top(qI64(r, "site"), r.URL.Query().Get("kind"), qInt(r, "start"), qInt(r, "end"), limit)
	writeJSON(w, map[string]any{"items": items, "approximate": approx})
}

func (s *ShardedServer) handleStatusDist(w http.ResponseWriter, r *http.Request) {
	m, approx := s.d.Query.Status(qI64(r, "site"), qInt(r, "start"), qInt(r, "end"))
	out := map[string]any{"approximate": approx}
	for k, v := range m {
		out[k] = v
	}
	writeJSON(w, out)
}

func (s *ShardedServer) handleClients(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.d.Query.Clients(qI64(r, "site"), qInt(r, "start"), qInt(r, "end")))
}

func (s *ShardedServer) handleRegions(w http.ResponseWriter, r *http.Request) {
	limit := qInt(r, "limit")
	if limit == 0 {
		limit = 50
	}
	items, approx := s.d.Query.Regions(qI64(r, "site"), qInt(r, "start"), qInt(r, "end"), limit)
	writeJSON(w, map[string]any{"regions": items, "approximate": approx})
}

func (s *ShardedServer) handleSpiders(w http.ResponseWriter, r *http.Request) {
	items, approx := s.d.Query.Spiders(qI64(r, "site"), qInt(r, "start"), qInt(r, "end"))
	writeJSON(w, map[string]any{"spiders": items, "approximate": approx})
}

func (s *ShardedServer) handleLogs(w http.ResponseWriter, r *http.Request) {
	f := LogQuery{
		StartDate: qInt(r, "start"), EndDate: qInt(r, "end"),
		StatusMin: qInt(r, "status_min"), TakeMin: qInt(r, "take_min"),
		Spider: qInt(r, "spider"), SpiderID: qInt(r, "spider_id"), CursorTS: qI64(r, "cursor_ts"), CursorID: qI64(r, "cursor_id"),
		Limit: qInt(r, "limit"),
	}
	if f.Limit == 0 {
		f.Limit = 50
	}
	if r.URL.Query().Get("spider") == "" {
		f.Spider = -1
	}
	writeJSON(w, map[string]any{"rows": s.d.Query.Logs(qI64(r, "site"), f)})
}

func (s *ShardedServer) handleSites(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"sites": s.d.Sites.List(1)})
}
func (s *ShardedServer) handlePending(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"pending": s.d.Sites.List(0)})
}
func (s *ShardedServer) handleMerge(w http.ResponseWriter, r *http.Request) {
	var body struct{ ID, Target int64 }
	json.NewDecoder(r.Body).Decode(&body)
	if err := s.d.Sites.Merge(body.ID, body.Target); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// handleSiteAction 处理 /api/v1/sites/{id}/promote|ignore
func (s *ShardedServer) handleSiteAction(w http.ResponseWriter, r *http.Request) {
	// 路径形如 /api/v1/sites/7/promote
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/sites/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	id, _ := strconv.ParseInt(parts[0], 10, 64)
	var err error
	switch parts[1] {
	case "promote":
		err = s.d.Sites.Promote(id)
	case "ignore":
		err = s.d.Sites.Ignore(id)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *ShardedServer) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var v ConfigView
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.d.Config.Put(v); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	writeJSON(w, s.d.Config.Get())
}

func (s *ShardedServer) ListenAndServe(addr string) error {
	s.http = &http.Server{Addr: addr, Handler: s.Handler()}
	return s.http.ListenAndServe()
}
func (s *ShardedServer) Shutdown() {
	if s.http != nil {
		s.http.Shutdown(context.Background())
	}
}
