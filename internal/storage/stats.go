package storage

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
	"or-monitor/internal/aggregate"
)

type writeReq struct {
	row  aggregate.MinuteRow
	done chan error
}

type Store struct {
	db      *sql.DB
	writes  chan writeReq
	closing chan struct{}
}

const schema = `
CREATE TABLE IF NOT EXISTS minute_stats(
  date INTEGER, hour INTEGER, minute INTEGER,
  pv INTEGER, uv INTEGER, ip_count INTEGER, requests INTEGER,
  sent_bytes INTEGER, recv_bytes INTEGER, avg_take_ms INTEGER, slow_count INTEGER,
  s2xx INTEGER, s3xx INTEGER, s404 INTEGER, s4xx INTEGER,
  s499 INTEGER, s500 INTEGER, s502 INTEGER, s5xx INTEGER,
  PRIMARY KEY(date, hour, minute)
);`

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4) // 1 写 + 多读；写经单协程串行化
	for _, p := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
	} {
		if _, err := db.Exec(p); err != nil {
			return nil, fmt.Errorf("pragma %q: %w", p, err)
		}
	}
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA user_version=1"); err != nil {
		return nil, err
	}
	s := &Store{
		db:      db,
		writes:  make(chan writeReq, 256),
		closing: make(chan struct{}),
	}
	go s.writeLoop()
	return s, nil
}

func (s *Store) writeLoop() {
	stmt := `INSERT INTO minute_stats
	  (date,hour,minute,pv,uv,ip_count,requests,sent_bytes,recv_bytes,avg_take_ms,slow_count,
	   s2xx,s3xx,s404,s4xx,s499,s500,s502,s5xx)
	  VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	  ON CONFLICT(date,hour,minute) DO UPDATE SET
	   pv=excluded.pv, uv=excluded.uv, ip_count=excluded.ip_count, requests=excluded.requests,
	   sent_bytes=excluded.sent_bytes, recv_bytes=excluded.recv_bytes,
	   avg_take_ms=excluded.avg_take_ms, slow_count=excluded.slow_count,
	   s2xx=excluded.s2xx, s3xx=excluded.s3xx, s404=excluded.s404, s4xx=excluded.s4xx,
	   s499=excluded.s499, s500=excluded.s500, s502=excluded.s502, s5xx=excluded.s5xx`
	for {
		select {
		case <-s.closing:
			return
		case req := <-s.writes:
			r := req.row
			_, err := s.db.Exec(stmt,
				r.Date, r.Hour, r.Minute, r.PV, int64(r.UV), int64(r.IPCount), r.Requests,
				r.SentBytes, r.RecvBytes, r.AvgTakeMs, r.SlowCount,
				r.S2xx, r.S3xx, r.S404, r.S4xx, r.S499, r.S500, r.S502, r.S5xx)
			req.done <- err
		}
	}
}

func (s *Store) WriteMinute(r aggregate.MinuteRow) error {
	done := make(chan error, 1)
	s.writes <- writeReq{row: r, done: done}
	return <-done
}

func (s *Store) QueryTrend(startDate, endDate int) ([]aggregate.MinuteRow, error) {
	rows, err := s.db.Query(`SELECT date,hour,minute,pv,uv,ip_count,requests,
	  sent_bytes,recv_bytes,avg_take_ms,slow_count,s2xx,s3xx,s404,s4xx,s499,s500,s502,s5xx
	  FROM minute_stats WHERE date>=? AND date<=? ORDER BY date,hour,minute`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []aggregate.MinuteRow
	for rows.Next() {
		var r aggregate.MinuteRow
		var uv, ip int64
		if err := rows.Scan(&r.Date, &r.Hour, &r.Minute, &r.PV, &uv, &ip, &r.Requests,
			&r.SentBytes, &r.RecvBytes, &r.AvgTakeMs, &r.SlowCount,
			&r.S2xx, &r.S3xx, &r.S404, &r.S4xx, &r.S499, &r.S500, &r.S502, &r.S5xx); err != nil {
			return nil, err
		}
		r.UV, r.IPCount = uint64(uv), uint64(ip)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Close() error {
	close(s.closing)
	return s.db.Close()
}
