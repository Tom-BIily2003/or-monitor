package migrate

import (
	"database/sql"
	"strconv"
)

type Step struct {
	To  int
	SQL string
}

// Apply 按 PRAGMA user_version 逐级前向迁移（幂等）。
func Apply(db *sql.DB, steps []Step) error {
	var cur int
	if err := db.QueryRow("PRAGMA user_version").Scan(&cur); err != nil {
		return err
	}
	for _, s := range steps {
		if s.To <= cur {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(s.SQL); err != nil {
			tx.Rollback()
			return err
		}
		// user_version 不支持参数占位；To 为受控 int，无注入风险
		if _, err := tx.Exec("PRAGMA user_version=" + strconv.Itoa(s.To)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		cur = s.To
	}
	return nil
}
