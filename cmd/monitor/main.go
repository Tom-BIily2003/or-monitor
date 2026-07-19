package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"or-monitor/internal/aggregate"
	"or-monitor/internal/api"
	"or-monitor/internal/auth"
	"or-monitor/internal/backfill"
	"or-monitor/internal/config"
	"or-monitor/internal/dbmanager"
	"or-monitor/internal/detailbuf"
	"or-monitor/internal/detaildb"
	"or-monitor/internal/detailquery"
	"or-monitor/internal/enrich"
	"or-monitor/internal/geoip"
	"or-monitor/internal/ingest"
	"or-monitor/internal/logentry"
	"or-monitor/internal/metadb"
	"or-monitor/internal/rdns"
	"or-monitor/internal/realip"
	"or-monitor/internal/realtime"
	"or-monitor/internal/retention"
	"or-monitor/internal/session"
	"or-monitor/internal/siteresolver"
	"or-monitor/internal/spiderrule"
	"or-monitor/internal/spiderverify"
	"or-monitor/internal/summaryquery"
	"or-monitor/internal/syslogframe"
)

// netResolver 适配 *net.Resolver 到 rdns.Resolver。
type netResolver struct{ r *net.Resolver }

func (n netResolver) LookupAddr(ctx context.Context, ip string) ([]string, error) {
	return n.r.LookupAddr(ctx, ip)
}
func (n netResolver) LookupHost(ctx context.Context, h string) ([]string, error) {
	return n.r.LookupHost(ctx, h)
}

// sinkAdapter 把 detailbuf.Sink 接到 dbmanager。
type sinkAdapter struct{ mgr *dbmanager.Manager }

func (s sinkAdapter) Write(siteID, tsUnix int64, rows []detaildb.Row) error {
	db, err := s.mgr.Detail(siteID, tsUnix)
	if err != nil {
		return err
	}
	return db.Write(rows)
}

func dayBounds(loc *time.Location, date int) (int64, int64) {
	y, m, d := date/10000, (date/100)%100, date%100
	start := time.Date(y, time.Month(m), d, 0, 0, 0, 0, loc)
	return start.Unix(), start.AddDate(0, 0, 1).Unix()
}

// todayInt 返回配置时区下的今天(YYYYMMDD),口径与 aggregate.dateOf 一致。
func (q queryAdapter) todayInt() int {
	d := time.Now().In(q.loc)
	return d.Year()*10000 + int(d.Month())*100 + d.Day()
}

// indepSites 枚举独立站点(status=1)及其统计库,并返回 id→host。
func (q queryAdapter) indepSites() ([]summaryquery.SiteStore, map[int64]string) {
	list, err := q.meta.ListSites(1)
	if err != nil {
		log.Printf("indepSites: %v", err)
		return nil, nil
	}
	stores := make([]summaryquery.SiteStore, 0, len(list))
	hosts := make(map[int64]string, len(list))
	for _, s := range list {
		st, err := q.mgr.Stats(s.ID)
		if err != nil {
			continue
		}
		stores = append(stores, summaryquery.SiteStore{ID: s.ID, Store: st})
		hosts[s.ID] = s.Host
	}
	return stores, hosts
}

// ---------- API 适配器 ----------

type queryAdapter struct {
	mgr   *dbmanager.Manager
	meta  *metadb.DB
	rules *spiderrule.Set
	rt    *realtime.Manager
	agg   *aggregate.Sharded
	loc   *time.Location
}

func toAPITop(items []detaildb.TopItem) []api.TopItem {
	out := make([]api.TopItem, len(items))
	for i, it := range items {
		out[i] = api.TopItem{Value: it.Value, Count: it.Count}
	}
	return out
}

func (q queryAdapter) Top(site int64, kind string, startDate, endDate, limit int) ([]api.TopItem, bool) {
	d0, _ := dayBounds(q.loc, startDate)
	_, d1 := dayBounds(q.loc, endDate)
	items, approx := detailquery.TopNMerged(q.mgr.DetailsForRange(site, d0, d1), kind, d0, d1, limit)
	return toAPITop(items), approx
}

func (q queryAdapter) Logs(site int64, f api.LogQuery) []api.LogItem {
	d0, _ := dayBounds(q.loc, f.StartDate)
	_, d1 := dayBounds(q.loc, f.EndDate)
	rows := detailquery.LogsMerged(q.mgr.DetailsForRange(site, d0, d1), detaildb.LogFilter{
		Day0: d0, Day1: d1, StatusMin: f.StatusMin, TakeMin: f.TakeMin, SpiderState: f.Spider, SpiderID: f.SpiderID,
		CursorTS: f.CursorTS, CursorID: f.CursorID, Limit: f.Limit,
	})
	out := make([]api.LogItem, len(rows))
	for i, r := range rows {
		out[i] = api.LogItem{ID: r.ID, TS: r.TS, IP: r.IP, URI: r.URI, UA: r.UA, Status: r.Status,
			TakeMs: r.TakeMs, Device: r.Device, SpiderState: r.SpiderState, SentBytes: r.SentBytes}
	}
	return out
}

func (q queryAdapter) Clients(site int64, startDate, endDate int) api.ClientDist {
	d0, _ := dayBounds(q.loc, startDate)
	_, d1 := dayBounds(q.loc, endDate)
	cd, approx := detailquery.ClientMerged(q.mgr.DetailsForRange(site, d0, d1), d0, d1)
	return api.ClientDist{Devices: cd.Devices, Browsers: toAPITop(cd.Browsers), OS: toAPITop(cd.OS), Approximate: approx}
}

func (q queryAdapter) Regions(site int64, startDate, endDate, limit int) ([]api.RegionItem, bool) {
	d0, _ := dayBounds(q.loc, startDate)
	_, d1 := dayBounds(q.loc, endDate)
	rs, approx := detailquery.RegionMerged(q.mgr.DetailsForRange(site, d0, d1), d0, d1, limit)
	out := make([]api.RegionItem, 0, len(rs))
	for _, r := range rs {
		_, province, _ := q.meta.RegionName(r.RegionID)
		if province == "" {
			province = "未知"
		}
		out = append(out, api.RegionItem{Name: province, Count: r.Count})
	}
	return out, approx
}

func (q queryAdapter) Spiders(site int64, startDate, endDate int) ([]api.SpiderItem, bool) {
	d0, _ := dayBounds(q.loc, startDate)
	_, d1 := dayBounds(q.loc, endDate)
	ss, approx := detailquery.SpiderMerged(q.mgr.DetailsForRange(site, d0, d1), d0, d1)
	out := make([]api.SpiderItem, 0, len(ss))
	for _, s := range ss {
		out = append(out, api.SpiderItem{ID: s.SpiderID, Name: q.rules.NameByID(s.SpiderID), Count: s.Count})
	}
	return out, approx
}

func (q queryAdapter) Status(site int64, startDate, endDate int) (map[string]int64, bool) {
	d0, _ := dayBounds(q.loc, startDate)
	_, d1 := dayBounds(q.loc, endDate)
	m, approx := detailquery.StatusMerged(q.mgr.DetailsForRange(site, d0, d1), d0, d1)
	return map[string]int64{"s2xx": m[2], "s3xx": m[3], "s4xx": m[4], "s5xx": m[5]}, approx
}

func (q queryAdapter) Realtime(site int64) api.RealtimeView {
	v := q.rt.Snapshot(site, time.Now().Unix())
	secs := make([]api.RealtimeSecond, len(v.Seconds))
	for i, p := range v.Seconds {
		secs[i] = api.RealtimeSecond{TS: p.TS, Requests: p.Requests, QPS: p.QPS,
			AvgTakeMs: p.AvgTakeMs, UpBytes: p.UpBytes, DownBytes: p.DownBytes}
	}
	mins := make([]api.RealtimeMinute, len(v.Active10m.Minutes))
	for i, m := range v.Active10m.Minutes {
		mins[i] = api.RealtimeMinute{TS: m.TS, Users: m.Users}
	}
	return api.RealtimeView{Seconds: secs, Active10m: api.RealtimeActive{Minutes: mins, Total: v.Active10m.Total}}
}

func (q queryAdapter) TrendSite(site int64, granularity string, start, end int) ([]aggregate.TrendRow, bool, error) {
	var sites []summaryquery.TrendSite
	if site > 0 {
		st, err := q.mgr.Stats(site)
		if err != nil {
			return nil, false, err
		}
		sites = []summaryquery.TrendSite{{ID: site, Src: st}}
	} else {
		list, err := q.meta.ListSites(1)
		if err != nil {
			return nil, false, err
		}
		for _, s := range list {
			if st, e := q.mgr.Stats(s.ID); e == nil {
				sites = append(sites, summaryquery.TrendSite{ID: s.ID, Src: st})
			}
		}
	}
	return summaryquery.TrendSeries(q.loc, sites, granularity, start, end)
}

func (q queryAdapter) UVRange(site int64, s, e int) uint64 {
	st, err := q.mgr.Stats(site)
	if err != nil {
		log.Printf("uvrange stats: %v", err)
		return 0
	}
	v, err := st.QueryUVRange(s, e)
	if err != nil {
		log.Printf("uvrange query: %v", err)
		return 0
	}
	return v
}

func (q queryAdapter) Summary(site int64, start, end int) api.SummaryView {
	today := q.todayInt()
	var r summaryquery.Result
	var err error
	if site > 0 {
		st, e := q.mgr.Stats(site)
		if e != nil {
			log.Printf("summary stats: %v", e)
			return api.SummaryView{}
		}
		r, err = summaryquery.SiteSummary(site, st, q.agg, start, end, today)
	} else {
		stores, _ := q.indepSites()
		r, err = summaryquery.CrossSummary(stores, q.agg, start, end, today)
	}
	if err != nil {
		log.Printf("summary: %v", err)
		return api.SummaryView{}
	}
	return api.SummaryView{PV: r.PV, UV: r.UV, IP: r.IP, Requests: r.Requests,
		Bytes: r.Bytes, Spider: r.Spider, Approximate: false}
}

func (q queryAdapter) SitesRank(metric string, start, end int, order string, limit int) []api.SiteRankItem {
	today := q.todayInt()
	stores, hosts := q.indepSites()
	items, err := summaryquery.Rank(stores, q.agg, metric, start, end, today, order, limit)
	if err != nil {
		log.Printf("rank: %v", err)
		return nil
	}
	out := make([]api.SiteRankItem, 0, len(items))
	for _, it := range items {
		out = append(out, api.SiteRankItem{ID: it.ID, Host: hosts[it.ID],
			PV: it.PV, UV: it.UV, IP: it.IP, Requests: it.Requests, Bytes: it.Bytes, Spider: it.Spider})
	}
	return out
}

type siteAdapter struct{ meta *metadb.DB }

func (a siteAdapter) List(status int) []api.SiteView {
	sites, err := a.meta.ListSites(status)
	if err != nil {
		log.Printf("listsites: %v", err)
		return nil
	}
	out := make([]api.SiteView, 0, len(sites))
	for _, s := range sites {
		out = append(out, api.SiteView{ID: s.ID, Host: s.Host, Status: s.Status})
	}
	return out
}
func (a siteAdapter) Promote(id int64) error       { return a.meta.Promote(id) }
func (a siteAdapter) Ignore(id int64) error        { return a.meta.Ignore(id) }
func (a siteAdapter) Merge(id, target int64) error { return a.meta.SetAlias(id, target) }

type authAdapter struct {
	mgr *auth.Manager
	cfg *config.Config
}

func (a authAdapter) Login(pw string) (string, bool)         { return a.mgr.Login(pw) }
func (a authAdapter) Middleware(n http.Handler) http.Handler { return a.mgr.Middleware(n) }
func (a authAdapter) ChangePassword(old, newPw string) bool {
	nh, ok := a.mgr.SetPassword(old, newPw)
	if !ok {
		return false
	}
	a.cfg.Auth.PasswordBcrypt = nh
	if err := a.cfg.Save(); err != nil {
		log.Printf("save config: %v", err)
	}
	return true
}

type configAdapter struct {
	cfg *config.Config
	ret *retention.Manager
}

func (a configAdapter) Get() api.ConfigView {
	return api.ConfigView{
		DetailDays: a.cfg.Retention.DetailDays,
		MinuteDays: a.cfg.Retention.MinuteDays,
		HourlyDays: a.cfg.Retention.HourlyDays,
		DailyDays:  a.cfg.Retention.DailyDays,
		IsCDN:      a.cfg.Ingest.IsCDN,
	}
}
func (a configAdapter) Put(v api.ConfigView) error {
	a.cfg.Retention.DetailDays = v.DetailDays
	a.cfg.Retention.MinuteDays = v.MinuteDays
	a.cfg.Retention.HourlyDays = v.HourlyDays
	a.cfg.Retention.DailyDays = v.DailyDays
	a.cfg.Ingest.IsCDN = v.IsCDN
	a.ret.UpdateConfig(retention.RetentionCfg{DetailDays: v.DetailDays, DiskMaxPercent: 80})
	return a.cfg.Save()
}

type healthAdapter struct {
	srv          *ingest.Server
	lastIngest   *atomic.Int64
	everIngested *atomic.Bool
}

func (h healthAdapter) Dropped() int64 { return h.srv.Dropped() }
func (h healthAdapter) NoIngest() bool {
	return h.everIngested.Load() && time.Now().Unix()-h.lastIngest.Load() > 300
}

func main() {
	dataDir := os.Getenv("OR_MONITOR_DATA")
	if dataDir == "" {
		dataDir = "/data"
	}
	cfg, err := config.Load(dataDir)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	loc, err := cfg.Location()
	if err != nil {
		log.Fatalf("timezone: %v", err)
	}

	meta, err := metadb.Open(dataDir + "/meta.db")
	if err != nil {
		log.Fatalf("metadb: %v", err)
	}
	defer meta.Close()

	geo := geoip.Open(dataDir + "/geoip/GeoLite2-City.mmdb")
	rules, err := spiderrule.Load(dataDir + "/spider/spider_rules.json")
	if err != nil {
		rules = spiderrule.LoadDefault()
	}
	rip, _ := realip.New(cfg.Ingest.IsCDN, dataDir+"/cdn_ranges.txt")
	sessions := session.New(30*time.Minute, 500000)
	sites := siteresolver.New(meta, 60*time.Second)
	sites.Load()
	sv := spiderverify.New(rdns.New(netResolver{r: net.DefaultResolver}, 3*time.Second),
		meta, 8, 30*24*time.Hour, 7*24*time.Hour, time.Now)
	mgr := dbmanager.New(dataDir, loc, detaildb.DictLimits{URI: 1_000_000, UA: 100_000, Referer: 200_000, IP: 500_000})
	defer mgr.CloseAll()

	enricher := enrich.New(enrich.Deps{
		RealIP: rip, Geo: geo, Rules: rules, Spider: sv,
		Sessions: sessions, Sites: sites, Loc: loc,
	})

	agg := aggregate.NewAggregatorSharded(loc, cfg.SlowMs, func(site int64) (aggregate.MinuteWriter, error) {
		st, err := mgr.Stats(site)
		if err != nil {
			return nil, err
		}
		return st, nil
	})
	agg.OnHour(func(site int64, date, hour int, uv uint64) {
		if st, err := mgr.Stats(site); err == nil {
			if c, e := st.SumMinutesForHour(date, hour); e == nil {
				_ = st.WriteHourly(date, hour, c, uv)
			}
		}
	})
	agg.OnDay(func(site int64, date int, uvHLL, ipHLL []byte) {
		day0, day1 := dayBounds(loc, date)
		if dd, err := mgr.Detail(site, day0); err == nil {
			if c, e := dd.DayCategoryCounts(day0, day1, cfg.SlowMs); e == nil {
				if st, e2 := mgr.Stats(site); e2 == nil {
					_ = st.WriteDailyCounts(date, c, uvHLL, ipHLL, false)
				}
			}
		}
	})

	buf := detailbuf.New(sinkAdapter{mgr: mgr}, loc, 2000, time.Second)
	bf := backfill.New()
	sv.OnVerified(func(ip string, spiderID int) { bf.Record(ip, spiderID) })
	ret := retention.New(dataDir, retention.RetentionCfg{DetailDays: cfg.Retention.DetailDays, DiskMaxPercent: 80}, loc)

	rt := realtime.NewManager(256)
	var lastIngest atomic.Int64
	var everIngested atomic.Bool
	authMgr := auth.New(cfg.Auth.PasswordBcrypt)

	srv, err := ingest.New(cfg.Listen.Syslog, cfg.SourceAllow, cfg.Ingest.QueueMaxBytes, cfg.Ingest.QueueMaxCount)
	if err != nil {
		log.Fatalf("ingest: %v", err)
	}

	ctx, cancel := signalContext()
	defer cancel()

	var wg sync.WaitGroup
	run := func(f func(context.Context)) {
		wg.Add(1)
		go func() { defer wg.Done(); f(ctx) }()
	}
	run(func(c context.Context) { srv.Run(c) })
	run(agg.Run)
	run(buf.Run)
	run(sites.Run)
	run(sv.Run)
	run(func(c context.Context) { periodic(c, loc, mgr, bf, ret) })

	for i := 0; i < cfg.Ingest.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case p := <-srv.Out():
					n := len(p.Data)
					if payload, ok := syslogframe.Strip(p.Data, "or_access"); ok {
						if le, ok := logentry.Parse(payload); ok {
							rec := enricher.Enrich(le)
							if rec.Keep {
								agg.AddRecord(rec)
								buf.Add(rec)
								rt.Add(rec.SiteID, rec.TSms/1000, rec.TakeMs, rec.RecvBytes, rec.SentBytes, rec.Fingerprint)
								lastIngest.Store(time.Now().Unix())
								everIngested.Store(true)
								if rec.RegionID != 0 {
									_ = meta.UpsertRegion(rec.RegionID, rec.Region.Country, rec.Region.Province, rec.Region.City)
								}
							}
						}
					}
					srv.Release(n)
				}
			}
		}()
	}

	httpSrv := api.NewSharded(api.Deps{
		Query:  queryAdapter{mgr: mgr, meta: meta, rules: rules, rt: rt, agg: agg, loc: loc},
		Sites:  siteAdapter{meta: meta},
		Auth:   authAdapter{mgr: authMgr, cfg: cfg},
		Config: configAdapter{cfg: cfg, ret: ret},
		Health: healthAdapter{srv: srv, lastIngest: &lastIngest, everIngested: &everIngested},
		Web:    api.WebHandler(),
	})
	go func() {
		log.Printf("HTTP listening on %s", cfg.Listen.HTTP)
		if err := httpSrv.ListenAndServe(cfg.Listen.HTTP); err != nil {
			log.Printf("http: %v", err)
		}
	}()

	log.Printf("or-monitor started, syslog %s", cfg.Listen.Syslog)
	<-ctx.Done()
	httpSrv.Shutdown()
	wg.Wait()
}

func periodic(ctx context.Context, loc *time.Location, mgr *dbmanager.Manager, bf *backfill.Batcher, ret *retention.Manager) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			n++
			refs := mgr.OpenMonthDBs()
			targets := make([]backfill.MonthTarget, 0, len(refs))
			for _, r := range refs {
				targets = append(targets, r.DB)
			}
			now := time.Now()
			d := now.In(loc)
			date := d.Year()*10000 + int(d.Month())*100 + d.Day()
			d0, d1 := dayBounds(loc, date)
			bf.Flush(targets, d0, d1)
			if n%5 == 0 {
				ret.DiskGuard(now.Unix())
				mgr.RetireOldMonthDBs(now.Unix())
			}
			if n%360 == 0 {
				ret.Sweep(now.Unix())
			}
		}
	}
}

func signalContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-ch; cancel() }()
	return ctx, cancel
}
