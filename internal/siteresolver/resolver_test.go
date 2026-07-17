package siteresolver

import (
	"sync"
	"testing"
	"time"

	"or-monitor/internal/metadb"
)

type fakeStore struct {
	mu       sync.Mutex
	sites    map[string]*metadb.SiteRec
	nextID   int64
	seenCall int
	preload  []metadb.SiteRec
}

func (f *fakeStore) UpsertSeen(host string, add int64) (int64, int, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seenCall++
	r, ok := f.sites[host]
	if !ok {
		f.nextID++
		r = &metadb.SiteRec{ID: f.nextID, Host: host, Status: 0}
		f.sites[host] = r
	}
	return r.ID, r.Status, r.AliasOf, nil
}
func (f *fakeStore) AllSites() ([]metadb.SiteRec, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.preload, nil
}
func newFake() *fakeStore { return &fakeStore{sites: map[string]*metadb.SiteRec{}} }

func TestResolveNeverBlocksOnUnknown(t *testing.T) {
	f := newFake()
	r := New(f, time.Hour)
	id, keep := r.Resolve("new-site.com")
	if !keep || id != 0 {
		t.Fatalf("unknown → default(0): id=%d keep=%v", id, keep)
	}
	f.mu.Lock()
	calls := f.seenCall
	f.mu.Unlock()
	if calls != 0 {
		t.Fatalf("Resolve must not synchronously write DB, got %d calls", calls)
	}
	r.Flush()
	f.mu.Lock()
	calls = f.seenCall
	f.mu.Unlock()
	if calls == 0 {
		t.Fatal("Flush should register pending host")
	}
}

func TestPreloadedPromotedRoutesImmediately(t *testing.T) {
	f := newFake()
	f.preload = []metadb.SiteRec{{ID: 7, Host: "shop.com", Status: 1}}
	r := New(f, time.Hour)
	r.Load()
	id, keep := r.Resolve("shop.com")
	if !keep || id != 7 {
		t.Fatalf("preloaded promoted should route to 7: id=%d keep=%v", id, keep)
	}
}

func TestIgnoredDropped(t *testing.T) {
	f := newFake()
	f.preload = []metadb.SiteRec{{ID: 9, Host: "spam.com", Status: 2}}
	r := New(f, time.Hour)
	r.Load()
	if _, keep := r.Resolve("spam.com"); keep {
		t.Fatal("ignored host must be dropped")
	}
}

func TestAliasMerge(t *testing.T) {
	f := newFake()
	f.preload = []metadb.SiteRec{{ID: 8, Host: "www.shop.com", Status: 1, AliasOf: 7}}
	r := New(f, time.Hour)
	r.Load()
	if id, _ := r.Resolve("www.shop.com"); id != 7 {
		t.Fatalf("alias should merge to 7 got %d", id)
	}
}

func TestInvalidHostDefault(t *testing.T) {
	f := newFake()
	r := New(f, time.Hour)
	id, keep := r.Resolve("../etc/passwd")
	if !keep || id != 0 {
		t.Fatalf("invalid host → default: id=%d keep=%v", id, keep)
	}
}
