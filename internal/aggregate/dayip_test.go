package aggregate

import (
	"sync"
	"testing"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/enrich"
)

func TestOnDayCarriesIPSketch(t *testing.T) {
	resolve := func(int64) (MinuteWriter, error) {
		return writerFunc(func(MinuteRow) error { return nil }), nil
	}
	s := NewAggregatorSharded(time.UTC, 1000, resolve)

	var mu sync.Mutex
	var ipEstimate uint64
	s.OnDay(func(site int64, date int, uvHLL, ipHLL []byte) {
		mu.Lock()
		defer mu.Unlock()
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(ipHLL); err != nil {
			t.Errorf("ipHLL unmarshal: %v", err)
			return
		}
		ipEstimate = sk.Estimate()
	})

	base := time.Date(2026, 7, 17, 3, 4, 0, 0, time.UTC)
	// 两个真人、不同 IP(需 SpiderState=Human 且 Device!=Bot,即默认 0 值即可)
	s.AddRecord(enrich.Record{SiteID: 1, RealIP: "1.1.1.1", Fingerprint: "a", Status: 200, TSms: base.UnixMilli()})
	s.AddRecord(enrich.Record{SiteID: 1, RealIP: "2.2.2.2", Fingerprint: "b", Status: 200, TSms: base.UnixMilli()})

	s.Flush(base.Add(24*time.Hour + time.Minute)) // 跨天触发 OnDay
	mu.Lock()
	defer mu.Unlock()
	if ipEstimate != 2 {
		t.Fatalf("ip HLL estimate=%d, 期望 2", ipEstimate)
	}
}
