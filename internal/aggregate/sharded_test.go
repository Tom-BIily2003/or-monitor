package aggregate

import (
	"sync"
	"testing"
	"time"

	"or-monitor/internal/enrich"
)

type writerFunc func(MinuteRow) error

func (f writerFunc) WriteMinute(r MinuteRow) error { return f(r) }

func TestShardedRoutesAndRollup(t *testing.T) {
	var mu sync.Mutex
	minutes := map[int64]int{}
	resolve := func(site int64) (MinuteWriter, error) {
		return writerFunc(func(MinuteRow) error {
			mu.Lock()
			minutes[site]++
			mu.Unlock()
			return nil
		}), nil
	}
	s := NewAggregatorSharded(time.UTC, 1000, resolve)

	var hourFires, dayFires int
	var lastHourUV uint64
	var lastDayBytes int
	s.OnHour(func(site int64, date, hour int, uv uint64) {
		mu.Lock()
		hourFires++
		lastHourUV = uv
		mu.Unlock()
	})
	s.OnDay(func(site int64, date int, uvHLL, ipHLL []byte) {
		mu.Lock()
		dayFires++
		lastDayBytes = len(uvHLL)
		mu.Unlock()
	})

	base := time.Date(2026, 7, 17, 3, 4, 0, 0, time.UTC)
	s.AddRecord(enrich.Record{SiteID: 1, RealIP: "1.1.1.1", UA: "Chrome", Fingerprint: "a", Status: 200, TSms: base.UnixMilli()})
	s.AddRecord(enrich.Record{SiteID: 1, RealIP: "1.1.1.2", UA: "Chrome", Fingerprint: "b", Status: 200, TSms: base.UnixMilli()})

	s.Flush(base.Add(71 * time.Second))
	mu.Lock()
	if minutes[1] == 0 {
		mu.Unlock()
		t.Fatal("minute not flushed for site 1")
	}
	mu.Unlock()

	s.Flush(base.Add(time.Hour + 30*time.Second))
	mu.Lock()
	if hourFires != 1 || lastHourUV != 2 {
		mu.Unlock()
		t.Fatalf("hour rollup: fires=%d uv=%d", hourFires, lastHourUV)
	}
	mu.Unlock()

	s.Flush(base.Add(24*time.Hour + time.Minute))
	mu.Lock()
	if dayFires != 1 || lastDayBytes == 0 {
		mu.Unlock()
		t.Fatalf("day rollup: fires=%d bytes=%d", dayFires, lastDayBytes)
	}
	mu.Unlock()
}
