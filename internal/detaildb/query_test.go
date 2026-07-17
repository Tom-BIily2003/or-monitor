package detaildb

import (
	"path/filepath"
	"testing"
)

func seed(t *testing.T) *DB {
	d, err := Open(filepath.Join(t.TempDir(), "2026-07.db"), DictLimits{URI: 1000, UA: 1000, Referer: 1000, IP: 1000})
	if err != nil {
		t.Fatal(err)
	}
	base := int64(1752710400)
	d.Write([]Row{
		{TS: base + 1, IP: "1.1.1.1", URI: "/a", UA: "Chrome", Status: 200, TakeMs: 50, Device: 0, SpiderState: 0},
		{TS: base + 2, IP: "1.1.1.1", URI: "/a", UA: "Chrome", Status: 200, TakeMs: 60, Device: 0, SpiderState: 0},
		{TS: base + 3, IP: "2.2.2.2", URI: "/b", UA: "Safari", Status: 404, TakeMs: 5, Device: 0, SpiderState: 0},
		{TS: base + 4, IP: "3.3.3.3", URI: "/a", UA: "Chrome", Status: 500, TakeMs: 2000, Device: 0, SpiderState: 0},
	})
	t.Cleanup(func() { d.Close() })
	return d
}

func TestTopNURI(t *testing.T) {
	d := seed(t)
	items, err := d.TopN("uri", 1752710400, 1752710400+86400, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 2 || items[0].Value != "/a" || items[0].Count != 3 {
		t.Fatalf("top uri: %+v", items)
	}
}

func TestLogsFilterStatusAndSlow(t *testing.T) {
	d := seed(t)
	rows, err := d.Logs(LogFilter{Day0: 1752710400, Day1: 1752710400 + 86400, StatusMin: 400, StatusMax: 599, SpiderState: -1, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("status>=400 want 2 got %d", len(rows))
	}
	slow, _ := d.Logs(LogFilter{Day0: 1752710400, Day1: 1752710400 + 86400, TakeMin: 1000, SpiderState: -1, Limit: 10})
	if len(slow) != 1 || slow[0].URI != "/a" {
		t.Fatalf("slow want 1 /a got %+v", slow)
	}
}
