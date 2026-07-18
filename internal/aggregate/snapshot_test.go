package aggregate

import (
	"testing"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/enrich"
)

func TestTodaySketchSnapshot(t *testing.T) {
	resolve := func(int64) (MinuteWriter, error) {
		return writerFunc(func(MinuteRow) error { return nil }), nil
	}
	s := NewAggregatorSharded(time.UTC, 1000, resolve)
	base := time.Date(2026, 7, 18, 10, 0, 0, 0, time.UTC)
	s.AddRecord(enrich.Record{SiteID: 7, RealIP: "9.9.9.9", Fingerprint: "u1", Status: 200, TSms: base.UnixMilli()})
	s.AddRecord(enrich.Record{SiteID: 7, RealIP: "8.8.8.8", Fingerprint: "u2", Status: 200, TSms: base.UnixMilli()})

	uvB := s.TodayUVSketch(7)
	ipB := s.TodayIPSketch(7)
	if uvB == nil || ipB == nil {
		t.Fatal("快照为空")
	}
	uv := hyperloglog.New14()
	_ = uv.UnmarshalBinary(uvB)
	ip := hyperloglog.New14()
	_ = ip.UnmarshalBinary(ipB)
	if uv.Estimate() != 2 || ip.Estimate() != 2 {
		t.Fatalf("uv=%d ip=%d, 期望 2/2", uv.Estimate(), ip.Estimate())
	}
	// 无数据站点返回 nil
	if s.TodayUVSketch(999) != nil {
		t.Fatal("无数据站点应返回 nil")
	}
}
