package dbmanager

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"or-monitor/internal/detaildb"
)

func TestDetailCreatesShardedPath(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, time.UTC, detaildb.DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
	defer m.CloseAll()

	ts := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC).Unix()
	db, err := m.Detail(7, ts)
	if err != nil {
		t.Fatal(err)
	}
	if db == nil {
		t.Fatal("nil db")
	}
	want := filepath.Join(dir, "sites", "s_0007", "2026-07.db")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected sharded db at %s: %v", want, err)
	}
}

func TestDetailReusesHandle(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, time.UTC, detaildb.DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
	defer m.CloseAll()
	ts := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC).Unix()
	a, _ := m.Detail(7, ts)
	b, _ := m.Detail(7, ts)
	if a != b {
		t.Fatal("same site+month should return same handle")
	}
}

func TestDifferentMonthDifferentDB(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, time.UTC, detaildb.DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
	defer m.CloseAll()
	jul := time.Date(2026, 7, 31, 23, 0, 0, 0, time.UTC).Unix()
	aug := time.Date(2026, 8, 1, 1, 0, 0, 0, time.UTC).Unix()
	a, _ := m.Detail(7, jul)
	b, _ := m.Detail(7, aug)
	if a == b {
		t.Fatal("different months must be different DBs")
	}
}
