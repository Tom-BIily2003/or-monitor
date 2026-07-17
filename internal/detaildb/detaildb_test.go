package detaildb

import (
	"path/filepath"
	"testing"
)

func openTmp(t *testing.T) *DB {
	d, err := Open(filepath.Join(t.TempDir(), "2026-07.db"), DictLimits{URI: 1000, UA: 1000, Referer: 1000, IP: 1000})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestWriteAndDictReuse(t *testing.T) {
	d := openTmp(t)
	rows := []Row{
		{TS: 1721131200, IP: "1.1.1.1", URI: "/a", UA: "Chrome", Status: 200, SpiderState: 0, Device: 0},
		{TS: 1721131201, IP: "1.1.1.1", URI: "/a", UA: "Chrome", Status: 200, SpiderState: 0, Device: 0},
		{TS: 1721131202, IP: "2.2.2.2", URI: "/b", UA: "curl", Status: 404, SpiderState: 2, Device: 3},
	}
	if err := d.Write(rows); err != nil {
		t.Fatal(err)
	}
	n, err := d.countAccess()
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("access rows want 3 got %d", n)
	}
	if got := d.dictSize("dict_ip"); got != 2 {
		t.Fatalf("dict_ip distinct want 2 got %d", got)
	}
}

func TestBackfillSpider(t *testing.T) {
	d := openTmp(t)
	d.Write([]Row{
		{TS: 1721131200, IP: "66.249.66.1", URI: "/", UA: "Googlebot", Status: 200, SpiderState: 3, SpiderID: 2, Device: 3},
	})
	affected, err := d.BackfillSpider(map[string]int{"66.249.66.1": 2}, 1721131200, 1721217600)
	if err != nil {
		t.Fatal(err)
	}
	if affected != 1 {
		t.Fatalf("backfill affected want 1 got %d", affected)
	}
	if st := d.spiderStateOf("66.249.66.1"); st != 1 {
		t.Fatalf("after backfill state want 1(real) got %d", st)
	}
}
