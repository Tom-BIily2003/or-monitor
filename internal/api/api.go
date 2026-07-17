package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"or-monitor/internal/aggregate"
)

type TrendSource interface {
	QueryTrend(startDate, endDate int) ([]aggregate.MinuteRow, error)
}

type DropSource interface {
	Dropped() int64
}

// --- Plan 1 单库 Server（保留兼容） ---

type Server struct {
	trend TrendSource
	drops DropSource
	http  *http.Server
}

func New(trend TrendSource, drops DropSource) *Server {
	return &Server{trend: trend, drops: drops}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/system/status", s.handleStatus)
	mux.HandleFunc("/api/v1/stats/trend", s.handleTrend)
	return mux
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]int64{"dropped": s.drops.Dropped()})
}

func (s *Server) handleTrend(w http.ResponseWriter, r *http.Request) {
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	end, _ := strconv.Atoi(r.URL.Query().Get("end"))
	rows, err := s.trend.QueryTrend(start, end)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"rows": rows})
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

// --- 多站 ShardedServer ---

type SiteView struct {
	ID     int64  `json:"id"`
	Host   string `json:"host"`
	Status int    `json:"status"`
}

type SiteTrendSource interface {
	QueryTrendSite(site int64, startDate, endDate int) ([]aggregate.MinuteRow, error)
}

type SiteLister interface {
	ListSites(status int) ([]SiteView, error)
}

type ShardedServer struct {
	trend SiteTrendSource
	drops DropSource
	sites SiteLister
	http  *http.Server
}

func NewSharded(t SiteTrendSource, d DropSource, s SiteLister) *ShardedServer {
	return &ShardedServer{trend: t, drops: d, sites: s}
}

func (s *ShardedServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/system/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]int64{"dropped": s.drops.Dropped()})
	})
	mux.HandleFunc("/api/v1/stats/trend", func(w http.ResponseWriter, r *http.Request) {
		site, _ := strconv.ParseInt(r.URL.Query().Get("site"), 10, 64)
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		end, _ := strconv.Atoi(r.URL.Query().Get("end"))
		rows, err := s.trend.QueryTrendSite(site, start, end)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"rows": rows})
	})
	mux.HandleFunc("/api/v1/sites", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.sites.ListSites(1)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"sites": list})
	})
	mux.HandleFunc("/api/v1/sites/pending", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.sites.ListSites(0)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"pending": list})
	})
	return mux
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
