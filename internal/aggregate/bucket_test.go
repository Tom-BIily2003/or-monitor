package aggregate

import (
	"testing"
	"time"

	"or-monitor/internal/logentry"
)

func TestBucketAggregate(t *testing.T) {
	b := NewBucket(time.UTC, 1000)
	b.Add(logentry.Entry{Host: "a", Raddr: "1.1.1.1", UA: "Chrome", Status: 200, TakeMs: 100, SentBytes: 10, RecvBytes: 5})
	b.Add(logentry.Entry{Host: "a", Raddr: "1.1.1.1", UA: "Chrome", Status: 404, TakeMs: 2000, SentBytes: 20, RecvBytes: 6})
	b.Add(logentry.Entry{Host: "a", Raddr: "2.2.2.2", UA: "bingbot", Status: 502, TakeMs: 50, SentBytes: 1, RecvBytes: 1})

	// minuteStart 对应 2024-01-02 03:04:00 UTC
	ms := time.Date(2024, 1, 2, 3, 4, 0, 0, time.UTC).Unix()
	r := b.Snapshot(ms)

	if r.Date != 20240102 || r.Hour != 3 || r.Minute != 4 {
		t.Fatalf("time bucket wrong: %+v", r)
	}
	if r.Requests != 3 {
		t.Fatalf("requests=%d", r.Requests)
	}
	if r.S2xx != 1 || r.S404 != 1 || r.S4xx != 1 || r.S502 != 1 {
		t.Fatalf("status buckets wrong: %+v", r)
	}
	if r.SlowCount != 1 {
		t.Fatalf("slow=%d", r.SlowCount)
	}
	if r.PV != 2 { // Chrome×2 计 PV，bingbot 不计
		t.Fatalf("pv=%d", r.PV)
	}
	if r.SentBytes != 31 || r.RecvBytes != 12 {
		t.Fatalf("bytes wrong: %+v", r)
	}
	// 平均耗时 = (100+2000+50)/3 = 716
	if r.AvgTakeMs != 716 {
		t.Fatalf("avg=%d", r.AvgTakeMs)
	}
	// IP 去重 = 2（1.1.1.1, 2.2.2.2），HLL 近似允许等于 2
	if r.IPCount != 2 {
		t.Fatalf("ip_count=%d", r.IPCount)
	}
}
