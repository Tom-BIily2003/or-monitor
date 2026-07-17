package detailbuf

import (
	"context"
	"sync"
	"time"

	"or-monitor/internal/detaildb"
	"or-monitor/internal/enrich"
)

type Sink interface {
	Write(siteID, tsUnix int64, rows []detaildb.Row) error
}

type groupKey struct {
	site int64
	ym   int // year*100+month
}

type Buffer struct {
	sink     Sink
	loc      *time.Location
	maxRows  int
	interval time.Duration
	mu       sync.Mutex
	groups   map[groupKey][]detaildb.Row
	repTs    map[groupKey]int64
	count    int
}

func New(sink Sink, loc *time.Location, maxRows int, flush time.Duration) *Buffer {
	return &Buffer{
		sink: sink, loc: loc, maxRows: maxRows, interval: flush,
		groups: make(map[groupKey][]detaildb.Row),
		repTs:  make(map[groupKey]int64),
	}
}

func toRow(r enrich.Record) detaildb.Row {
	return detaildb.Row{
		TS: r.TSms / 1000, IP: r.RealIP, URI: r.URI, Referer: r.Referer, UA: r.UA,
		Method: r.Method, Status: r.Status, TakeMs: r.TakeMs, Device: r.Device,
		Browser: r.Browser, OS: r.OS,
		SpiderState: r.SpiderState, SpiderID: r.SpiderID,
		SentBytes: r.SentBytes, RecvBytes: r.RecvBytes, IsHTTPS: r.IsHTTPS,
		SessionID: r.SessionID, RegionID: r.RegionID,
	}
}

func (b *Buffer) Add(r enrich.Record) {
	t := time.UnixMilli(r.TSms).In(b.loc)
	k := groupKey{site: r.SiteID, ym: t.Year()*100 + int(t.Month())}
	b.mu.Lock()
	b.groups[k] = append(b.groups[k], toRow(r))
	if _, ok := b.repTs[k]; !ok {
		b.repTs[k] = r.TSms / 1000
	}
	b.count++
	over := b.count >= b.maxRows
	b.mu.Unlock()
	if over {
		b.Flush()
	}
}

func (b *Buffer) Flush() {
	b.mu.Lock()
	groups := b.groups
	reps := b.repTs
	b.groups = make(map[groupKey][]detaildb.Row)
	b.repTs = make(map[groupKey]int64)
	b.count = 0
	b.mu.Unlock()
	for k, rows := range groups {
		if len(rows) == 0 {
			continue
		}
		_ = b.sink.Write(k.site, reps[k], rows)
	}
}

func (b *Buffer) Run(ctx context.Context) {
	tick := time.NewTicker(b.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			b.Flush()
			return
		case <-tick.C:
			b.Flush()
		}
	}
}
