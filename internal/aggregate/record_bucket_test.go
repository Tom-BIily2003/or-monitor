package aggregate

import (
	"testing"
	"time"

	"or-monitor/internal/enrich"
	"or-monitor/internal/spiderverify"
	"or-monitor/internal/uaparse"
)

func TestAddRecordExactCounts(t *testing.T) {
	b := NewBucket(time.UTC, 1000)
	b.AddRecord(enrich.Record{RealIP: "1.1.1.1", UA: "Chrome", Fingerprint: "a", Status: 200, SpiderState: spiderverify.StateHuman, Device: uaparse.DevicePC})
	b.AddRecord(enrich.Record{RealIP: "1.1.1.2", UA: "Chrome", Fingerprint: "b", Status: 200, SpiderState: spiderverify.StateHuman, Device: uaparse.DevicePC})
	b.AddRecord(enrich.Record{RealIP: "66.249.66.1", UA: "Googlebot", Fingerprint: "c", Status: 200, SpiderState: spiderverify.StateReal, Device: uaparse.DeviceBot})
	b.AddRecord(enrich.Record{RealIP: "66.249.66.2", UA: "Googlebot", Fingerprint: "d", Status: 200, SpiderState: spiderverify.StatePending, Device: uaparse.DeviceBot})
	b.AddRecord(enrich.Record{RealIP: "5.5.5.5", UA: "evilbot", Fingerprint: "e", Status: 200, SpiderState: spiderverify.StateFake, Device: uaparse.DeviceBot})

	r := b.Snapshot(time.Date(2026, 7, 17, 3, 4, 0, 0, time.UTC).Unix())
	if r.Requests != 5 || r.PV != 2 || r.SpiderCount != 1 || r.PendingCount != 1 || r.BotCount != 1 {
		t.Fatalf("counts: %+v", r)
	}
	if r.PV+r.SpiderCount+r.PendingCount+r.BotCount != r.Requests {
		t.Fatal("identity broken")
	}
	if r.UV != 2 {
		t.Fatalf("uv want 2 (humans only) got %d", r.UV)
	}
	if len(b.UVSketchBytes()) == 0 {
		t.Fatal("uv sketch bytes should be non-empty after human inserts")
	}
}
