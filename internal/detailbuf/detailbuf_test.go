package detailbuf

import (
	"sync"
	"testing"
	"time"

	"or-monitor/internal/detaildb"
	"or-monitor/internal/enrich"
)

type group struct {
	site int64
	rows int
}

type fakeSink struct {
	mu     sync.Mutex
	groups []group
}

func (f *fakeSink) Write(site, _ int64, rows []detaildb.Row) error {
	f.mu.Lock()
	f.groups = append(f.groups, group{site: site, rows: len(rows)})
	f.mu.Unlock()
	return nil
}

func TestBufferGroupsBySiteAndMonth(t *testing.T) {
	sink := &fakeSink{}
	b := New(sink, time.UTC, 10000, time.Hour)
	jul := time.Date(2026, 7, 17, 1, 0, 0, 0, time.UTC).UnixMilli()
	aug := time.Date(2026, 8, 1, 1, 0, 0, 0, time.UTC).UnixMilli()
	b.Add(enrich.Record{SiteID: 1, TSms: jul, RealIP: "1.1.1.1", Status: 200})
	b.Add(enrich.Record{SiteID: 1, TSms: jul, RealIP: "1.1.1.2", Status: 200})
	b.Add(enrich.Record{SiteID: 2, TSms: jul, RealIP: "2.2.2.2", Status: 200})
	b.Add(enrich.Record{SiteID: 1, TSms: aug, RealIP: "1.1.1.3", Status: 200})
	b.Flush()

	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.groups) != 3 {
		t.Fatalf("want 3 groups, got %d: %+v", len(sink.groups), sink.groups)
	}
	total := 0
	for _, g := range sink.groups {
		total += g.rows
	}
	if total != 4 {
		t.Fatalf("total rows want 4 got %d", total)
	}
}

func TestBufferFlushOnMaxRows(t *testing.T) {
	sink := &fakeSink{}
	b := New(sink, time.UTC, 2, time.Hour)
	ts := time.Date(2026, 7, 17, 1, 0, 0, 0, time.UTC).UnixMilli()
	b.Add(enrich.Record{SiteID: 1, TSms: ts, RealIP: "1.1.1.1", Status: 200})
	b.Add(enrich.Record{SiteID: 1, TSms: ts, RealIP: "1.1.1.2", Status: 200})
	sink.mu.Lock()
	n := len(sink.groups)
	sink.mu.Unlock()
	if n == 0 {
		t.Fatal("maxRows should trigger auto flush")
	}
}
