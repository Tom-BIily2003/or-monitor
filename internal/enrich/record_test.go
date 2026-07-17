package enrich

import (
	"context"
	"testing"
	"time"

	"or-monitor/internal/geoip"
	"or-monitor/internal/logentry"
	"or-monitor/internal/metadb"
	"or-monitor/internal/rdns"
	"or-monitor/internal/realip"
	"or-monitor/internal/session"
	"or-monitor/internal/siteresolver"
	"or-monitor/internal/spiderrule"
	"or-monitor/internal/spiderverify"
)

// fakeSites 满足 siteresolver.Store（未知 host 归 default）。
type fakeSites struct{}

func (fakeSites) UpsertSeen(string, int64) (int64, int, int64, error) { return 0, 0, 0, nil }
func (fakeSites) AllSites() ([]metadb.SiteRec, error)                 { return nil, nil }

// failRes 满足 rdns.Resolver，PTR 恒失败 → 蜘蛛保持 pending。
type failRes struct{}

func (failRes) LookupAddr(context.Context, string) ([]string, error) { return nil, context.DeadlineExceeded }
func (failRes) LookupHost(context.Context, string) ([]string, error) { return nil, context.DeadlineExceeded }

// memCache 满足 spiderverify.Cache（永不命中）。
type memCache struct{}

func (memCache) Get(string) (int, bool) { return 0, false }
func (memCache) Put(string, int, int64) {}

func newEnricher() *Enricher {
	rip, _ := realip.New(false, "")
	sv := spiderverify.New(rdns.New(failRes{}, time.Second), memCache{}, 1, time.Hour, time.Hour, func() time.Time { return time.Unix(1000, 0) })
	return New(Deps{
		RealIP:   rip,
		Geo:      geoip.Open("/nonexistent.mmdb"),
		Rules:    spiderrule.LoadDefault(),
		Spider:   sv,
		Sessions: session.New(30*time.Minute, 1000),
		Sites:    siteresolver.New(fakeSites{}, time.Hour),
		Loc:      time.UTC,
	})
}

func TestEnrichHuman(t *testing.T) {
	e := newEnricher()
	rec := e.Enrich(logentry.Entry{
		TSms: time.Date(2026, 7, 17, 3, 0, 0, 0, time.UTC).UnixMilli(),
		Host: "example.com", Raddr: "8.8.8.8", Status: 200,
		UA: "Mozilla/5.0 (Windows NT 10.0) Chrome/120", URI: "/p",
	})
	if !rec.Keep {
		t.Fatal("should keep")
	}
	if rec.SpiderState != 0 || rec.Device != 0 {
		t.Fatalf("human want state0 device0 got %d/%d", rec.SpiderState, rec.Device)
	}
	if rec.RealIP != "8.8.8.8" {
		t.Fatalf("realip=%s", rec.RealIP)
	}
	if rec.SessionID == 0 {
		t.Fatal("session id should be assigned")
	}
}

func TestEnrichSpiderPending(t *testing.T) {
	e := newEnricher()
	rec := e.Enrich(logentry.Entry{
		TSms: time.Date(2026, 7, 17, 3, 0, 0, 0, time.UTC).UnixMilli(),
		Host: "example.com", Raddr: "66.249.66.1", Status: 200,
		UA: "Mozilla/5.0 (compatible; Googlebot/2.1)", URI: "/",
	})
	if rec.SpiderState != 3 {
		t.Fatalf("googlebot first-seen want pending(3) got %d", rec.SpiderState)
	}
	if rec.Device != 3 {
		t.Fatalf("spider UA must force device=3 got %d", rec.Device)
	}
}
