package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// 新库：Open 后 daily_stats 必须有 ip_hll 列，user_version=2。
func TestOpenAddsIPHLLColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !hasColumn(t, s.db, "daily_stats", "ip_hll") {
		t.Fatal("daily_stats 缺少 ip_hll 列")
	}
	var ver int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != 2 {
		t.Fatalf("user_version=%d, 期望 2", ver)
	}
}

// 旧库模拟：一个 user_version=1、daily_stats 无 ip_hll 的库，Open 后应被加列。
func TestOpenUpgradesLegacyDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE daily_stats(date INTEGER PRIMARY KEY, pv INTEGER, uv_hll BLOB);
	PRAGMA user_version=1;`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	s, err := Open(path) // 二次打开也必须幂等（不 duplicate column）
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	defer s.Close()
	if !hasColumn(t, s.db, "daily_stats", "ip_hll") {
		t.Fatal("旧库升级后仍缺 ip_hll 列")
	}
	// 再开一次验证幂等
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("二次 Open 应幂等: %v", err)
	}
	s2.Close()
}

func hasColumn(t *testing.T, db *sql.DB, table, col string) bool {
	t.Helper()
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if name == col {
			return true
		}
	}
	return false
}
