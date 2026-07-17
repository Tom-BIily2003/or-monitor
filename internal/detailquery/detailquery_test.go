package detailquery

import (
	"path/filepath"
	"testing"

	"or-monitor/internal/detaildb"
)

func TestTopNMergedAcrossDBs(t *testing.T) {
	mk := func(name string) *detaildb.DB {
		d, _ := detaildb.Open(filepath.Join(t.TempDir(), name), detaildb.DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
		return d
	}
	a := mk("a.db")
	b := mk("b.db")
	base := int64(1752710400)
	a.Write([]detaildb.Row{{TS: base + 1, URI: "/a", IP: "1", UA: "c"}, {TS: base + 2, URI: "/a", IP: "1", UA: "c"}})
	b.Write([]detaildb.Row{{TS: base + 3, URI: "/a", IP: "2", UA: "c"}, {TS: base + 4, URI: "/b", IP: "2", UA: "c"}})
	items, approx := TopNMerged([]*detaildb.DB{a, b}, "uri", base, base+86400, 10)
	if !approx {
		t.Fatal("multi-db should be approximate")
	}
	if items[0].Value != "/a" || items[0].Count != 3 {
		t.Fatalf("merged top: %+v", items)
	}
}
