package metadb

import (
	"path/filepath"
	"testing"
)

func openTmp(t *testing.T) *DB {
	d, err := Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestUpsertSeenNewSite(t *testing.T) {
	d := openTmp(t)
	id, status, _, err := d.UpsertSeen("example.com", 1)
	if err != nil {
		t.Fatal(err)
	}
	if id <= 0 || status != 0 {
		t.Fatalf("new site want status 0 got id=%d status=%d", id, status)
	}
	id2, _, _, _ := d.UpsertSeen("example.com", 5)
	if id2 != id {
		t.Fatalf("same host must reuse id: %d vs %d", id, id2)
	}
	sites, _ := d.ListSites(0)
	if len(sites) != 1 || sites[0].ReqCount != 6 {
		t.Fatalf("req_count want 6: %+v", sites)
	}
}

func TestPromoteAndIgnore(t *testing.T) {
	d := openTmp(t)
	id, _, _, _ := d.UpsertSeen("a.com", 1)
	if err := d.Promote(id); err != nil {
		t.Fatal(err)
	}
	_, status, _, _ := d.UpsertSeen("a.com", 1)
	if status != 1 {
		t.Fatalf("promoted status want 1 got %d", status)
	}
}

func TestAllSites(t *testing.T) {
	d := openTmp(t)
	d.UpsertSeen("a.com", 1)
	id, _, _, _ := d.UpsertSeen("b.com", 1)
	d.Promote(id)
	recs, err := d.AllSites()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("want 2 recs got %d", len(recs))
	}
}

func TestSpiderCacheTTL(t *testing.T) {
	d := openTmp(t)
	d.Put("66.249.66.1", 2, 9999999999)
	id, ok := d.Get("66.249.66.1")
	if !ok || id != 2 {
		t.Fatalf("cache get want 2 got %d %v", id, ok)
	}
	d.Put("1.2.3.4", 0, 1) // 已过期
	if _, ok := d.Get("1.2.3.4"); ok {
		t.Fatal("expired entry must not return")
	}
}
