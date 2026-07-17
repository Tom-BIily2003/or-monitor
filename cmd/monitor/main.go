package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"or-monitor/internal/aggregate"
	"or-monitor/internal/api"
	"or-monitor/internal/backfill"
	"or-monitor/internal/config"
	"or-monitor/internal/dbmanager"
	"or-monitor/internal/detaildb"
	"or-monitor/internal/detailbuf"
	"or-monitor/internal/enrich"
	"or-monitor/internal/geoip"
	"or-monitor/internal/ingest"
	"or-monitor/internal/logentry"
	"or-monitor/internal/metadb"
	"or-monitor/internal/rdns"
	"or-monitor/internal/realip"
	"or-monitor/internal/retention"
	"or-monitor/internal/session"
	"or-monitor/internal/siteresolver"
	"or-monitor/internal/spiderrule"
	"or-monitor/internal/spiderverify"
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

// trendAdapter 把 api.SiteTrendSource 接到 dbmanager 的每站 stats.db。
type trendAdapter struct{ mgr *dbmanager.Manager }

func (t trendAdapter) QueryTrendSite(site int64, s, e int) ([]aggregate.MinuteRow, error) {
	st, err := t.mgr.Stats(site)
	if err != nil {
		return nil, err
	}
	return st.QueryTrend(s, e)
}

// siteListAdapter 把 metadb.ListSites 适配为 api.SiteLister。
type siteListAdapter struct{ meta *metadb.DB }

func (a siteListAdapter) ListSites(status int) ([]api.SiteView, error) {
	sites, err := a.meta.ListSites(status)
	if err != nil {
		return nil, err
	}
	out := make([]api.SiteView, 0, len(sites))
	for _, s := range sites {
		out = append(out, api.SiteView{ID: s.ID, Host: s.Host, Status: s.Status})
	}
	return out, nil
}

func dayBounds(loc *time.Location, date int) (int64, int64) {
	y, m, d := date/10000, (date/100)%100, date%100
	start := time.Date(y, time.Month(m), d, 0, 0, 0, 0, loc)
	return start.Unix(), start.AddDate(0, 0, 1).Unix()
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
	agg.OnDay(func(site int64, date int, uvHLL []byte) {
		day0, day1 := dayBounds(loc, date)
		if dd, err := mgr.Detail(site, day0); err == nil {
			if c, e := dd.DayCategoryCounts(day0, day1, cfg.SlowMs); e == nil {
				if st, e2 := mgr.Stats(site); e2 == nil {
					_ = st.WriteDailyCounts(date, c, uvHLL, false)
				}
			}
		}
	})

	buf := detailbuf.New(sinkAdapter{mgr: mgr}, loc, 2000, time.Second)
	bf := backfill.New()
	sv.OnVerified(func(ip string, spiderID int) { bf.Record(ip, spiderID) })
	ret := retention.New(dataDir, retention.RetentionCfg{
		DetailDays: cfg.Retention.MinuteDays, DiskMaxPercent: 80,
	}, loc)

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

	httpSrv := api.NewSharded(trendAdapter{mgr: mgr}, srv, siteListAdapter{meta: meta})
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
			// rDNS 回写：每分钟对活跃月库批量收尾
			refs := mgr.OpenMonthDBs()
			targets := make([]backfill.MonthTarget, 0, len(refs))
			for _, r := range refs {
				targets = append(targets, r.DB)
			}
			now := time.Now()
			date := now.In(loc).Year()*10000 + int(now.In(loc).Month())*100 + now.In(loc).Day()
			d0, d1 := dayBounds(loc, date)
			bf.Flush(targets, d0, d1)
			// 每 5 分钟：磁盘保护 + 退休旧月库
			if n%5 == 0 {
				ret.DiskGuard(now.Unix())
				mgr.RetireOldMonthDBs(now.Unix())
			}
			// 每 6 小时：过期清理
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
