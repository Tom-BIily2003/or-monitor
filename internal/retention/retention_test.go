package retention

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepDeletesExpiredMonthDBs(t *testing.T) {
	dir := t.TempDir()
	sitesDir := filepath.Join(dir, "sites", "s_0001")
	os.MkdirAll(sitesDir, 0o755)
	now := time.Date(2026, 7, 17, 0, 0, 0, 0, time.UTC)
	cur := filepath.Join(sitesDir, "2026-07.db")
	old := filepath.Join(sitesDir, "2026-04.db")
	os.WriteFile(cur, []byte("x"), 0o644)
	os.WriteFile(old, []byte("x"), 0o644)

	m := New(dir, RetentionCfg{DetailDays: 31}, time.UTC)
	m.Sweep(now.Unix())

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old month db should be deleted")
	}
	if _, err := os.Stat(cur); err != nil {
		t.Fatal("current month db must survive")
	}
}
