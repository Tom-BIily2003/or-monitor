package detaildb

import (
	"path/filepath"
	"testing"
)

func TestDayCategoryCountsIdentity(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "2026-07.db"), DictLimits{URI: 1000, UA: 1000, Referer: 1000, IP: 1000})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	day0 := int64(1752710400) // 2026-07-17 00:00:00 UTC
	day1 := day0 + 86400
	d.Write([]Row{
		{TS: day0 + 10, IP: "1.1.1.1", UA: "Chrome", Status: 200, SpiderState: 0, Device: 0},
		{TS: day0 + 11, IP: "1.1.1.2", UA: "Chrome", Status: 200, SpiderState: 0, Device: 0},
		{TS: day0 + 12, IP: "66.249.66.1", UA: "Googlebot", Status: 200, SpiderState: 1, Device: 3},
		{TS: day0 + 13, IP: "66.249.66.2", UA: "Googlebot", Status: 200, SpiderState: 3, Device: 3},
		{TS: day0 + 14, IP: "5.5.5.5", UA: "evilbot", Status: 404, SpiderState: 2, Device: 3},
	})
	c, err := d.DayCategoryCounts(day0, day1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requests != 5 || c.PV != 2 || c.SpiderCount != 1 || c.PendingCount != 1 || c.BotCount != 1 {
		t.Fatalf("counts: %+v", c)
	}
	if c.PV+c.SpiderCount+c.PendingCount+c.BotCount != c.Requests {
		t.Fatal("identity broken")
	}
	if c.S404 != 1 || c.S4xx != 1 {
		t.Fatalf("status counts: %+v", c)
	}
}
