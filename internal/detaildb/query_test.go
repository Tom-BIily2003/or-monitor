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

func TestLogsFilterBySpiderID(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "2026-07.db"), DictLimits{URI: 1000, UA: 1000, Referer: 1000, IP: 1000})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	base := int64(1752710400)
	d.Write([]Row{
		{TS: base + 1, IP: "66.249.66.1", URI: "/a", UA: "Googlebot", Status: 200, SpiderState: 1, SpiderID: 2},
		{TS: base + 2, IP: "66.249.66.2", URI: "/b", UA: "Googlebot", Status: 200, SpiderState: 1, SpiderID: 2},
		{TS: base + 3, IP: "111.7.0.1", URI: "/c", UA: "Baiduspider", Status: 200, SpiderState: 1, SpiderID: 5},
		{TS: base + 4, IP: "1.1.1.1", URI: "/d", UA: "Chrome", Status: 200, SpiderState: 0, SpiderID: 0},
	})
	rows, err := d.Logs(LogFilter{Day0: base, Day1: base + 86400, SpiderState: -1, SpiderID: 2, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("spider_id=2 want 2 got %d", len(rows))
	}
	for _, r := range rows {
		if r.URI != "/a" && r.URI != "/b" {
			t.Fatalf("非该蜘蛛记录混入: %+v", r)
		}
	}
	// 不过滤(SpiderID=0)应返回全部 4 条
	all, _ := d.Logs(LogFilter{Day0: base, Day1: base + 86400, SpiderState: -1, SpiderID: 0, Limit: 10})
	if len(all) != 4 {
		t.Fatalf("不过滤 want 4 got %d", len(all))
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
