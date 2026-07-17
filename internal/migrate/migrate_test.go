package migrate

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestApplyForward(t *testing.T) {
	db, _ := sql.Open("sqlite", ":memory:")
	defer db.Close()
	steps := []Step{
		{To: 1, SQL: "CREATE TABLE t(a INTEGER)"},
		{To: 2, SQL: "ALTER TABLE t ADD COLUMN b INTEGER"},
	}
	if err := Apply(db, steps); err != nil {
		t.Fatal(err)
	}
	var v int
	db.QueryRow("PRAGMA user_version").Scan(&v)
	if v != 2 {
		t.Fatalf("user_version want 2 got %d", v)
	}
	if err := Apply(db, steps); err != nil { // 幂等
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO t(a,b) VALUES(1,2)"); err != nil {
		t.Fatalf("schema not as expected: %v", err)
	}
}
