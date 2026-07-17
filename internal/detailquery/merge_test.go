package detailquery

import (
	"path/filepath"
	"testing"

	"or-monitor/internal/detaildb"
)

func TestStatusAndClientMerged(t *testing.T) {
	mk := func(name string, rows []detaildb.Row) *detaildb.DB {
		d, _ := detaildb.Open(filepath.Join(t.TempDir(), name), detaildb.DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
		d.Write(rows)
		return d
	}
	base := int64(1752710400)
	a := mk("a.db", []detaildb.Row{{TS: base + 1, IP: "1", URI: "/", UA: "c", Browser: "Chrome", OS: "Windows", Device: 0, Status: 200, SpiderState: 0}})
	b := mk("b.db", []detaildb.Row{{TS: base + 2, IP: "2", URI: "/", UA: "c", Browser: "Chrome", OS: "Windows", Device: 0, Status: 404, SpiderState: 0}})
	dbs := []*detaildb.DB{a, b}
	st, approx := StatusMerged(dbs, base, base+86400)
	if !approx || st[2] != 1 || st[4] != 1 {
		t.Fatalf("status merged: %+v approx=%v", st, approx)
	}
	cd, _ := ClientMerged(dbs, base, base+86400)
	if cd.Devices[0] != 2 || len(cd.Browsers) == 0 || cd.Browsers[0].Value != "Chrome" || cd.Browsers[0].Count != 2 {
		t.Fatalf("client merged: %+v", cd)
	}
}
