package enrich

import (
	"time"

	"or-monitor/internal/geoip"
	"or-monitor/internal/logentry"
	"or-monitor/internal/realip"
	"or-monitor/internal/session"
	"or-monitor/internal/siteresolver"
	"or-monitor/internal/spiderrule"
	"or-monitor/internal/spiderverify"
	"or-monitor/internal/uaparse"
)

type Record struct {
	TSms        int64
	SiteID      int64
	Keep        bool
	RealIP      string
	IPVerified  bool
	URI         string
	Referer     string
	UA          string
	Method      int
	Status      int
	TakeMs      int
	SentBytes   int64
	RecvBytes   int64
	IsHTTPS     bool
	Device      int
	Browser     string
	OS          string
	SpiderState int
	SpiderID    int
	RegionID    int64
	Region      geoip.Region
	SessionID   int64
	Fingerprint string
}

// VisitorKey 供聚合层 HLL 访客去重使用。
func (rec Record) VisitorKey() string { return rec.Fingerprint }

type Deps struct {
	RealIP   *realip.Resolver
	Geo      *geoip.DB
	Rules    *spiderrule.Set
	Spider   *spiderverify.Manager
	Sessions *session.Tracker
	Sites    *siteresolver.Resolver
	Loc      *time.Location
}

type Enricher struct{ d Deps }

func New(d Deps) *Enricher { return &Enricher{d: d} }

func methodCode(m string) int {
	switch m {
	case "GET":
		return 1
	case "POST":
		return 2
	case "HEAD":
		return 3
	case "PUT":
		return 4
	case "DELETE":
		return 5
	default:
		return 0
	}
}

func (e *Enricher) Enrich(le logentry.Entry) Record {
	rec := Record{
		TSms: le.TSms, URI: le.URI, Referer: le.Referer, UA: le.UA,
		Method: methodCode(le.Method), Status: le.Status, TakeMs: le.TakeMs,
		SentBytes: le.SentBytes, RecvBytes: le.RecvBytes, IsHTTPS: le.HTTPS,
	}
	// 1. site
	siteID, keep := e.d.Sites.Resolve(le.Host)
	rec.SiteID, rec.Keep = siteID, keep
	if !keep {
		return rec
	}
	// 2. real ip
	ipr := e.d.RealIP.Resolve(le)
	rec.RealIP, rec.IPVerified = ipr.IP, ipr.Verified
	// 3. UA / device
	ua := uaparse.Parse(le.UA)
	rec.Device = ua.Device
	rec.Browser, rec.OS = ua.Browser, ua.OS
	// 4. spider
	if rule, ok := e.d.Rules.Match(le.UA); ok {
		rec.Device = uaparse.DeviceBot // 命中规则恒置 bot
		st, sid := e.d.Spider.Classify(rec.RealIP, rule)
		rec.SpiderState, rec.SpiderID = st, sid
	} else {
		rec.SpiderState = spiderverify.StateHuman
	}
	// 5. geoip
	if reg, ok := e.d.Geo.Lookup(rec.RealIP); ok {
		rec.RegionID, rec.Region = reg.ID, reg
	}
	// 6. session（按天硬切）
	day := time.UnixMilli(le.TSms).In(e.d.Loc).Format("20060102")
	base := le.SID
	if base == "" {
		base = rec.RealIP + "\x00" + le.UA
	}
	rec.Fingerprint = base + "\x00" + day
	rec.SessionID, _ = e.d.Sessions.Touch(rec.Fingerprint, le.TSms/1000)
	return rec
}
