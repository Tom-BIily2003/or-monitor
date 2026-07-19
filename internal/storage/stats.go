package storage

import (
	"database/sql"
	"fmt"

	"github.com/axiomhq/hyperloglog"
	_ "modernc.org/sqlite"
	"or-monitor/internal/aggregate"
	"or-monitor/internal/migrate"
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

// DailyCounts 是按 spec 口径的一组计数（分钟汇总/日终重建共用）。
type DailyCounts struct {
	Requests, PV, SpiderCount, PendingCount, BotCount int64
	SentBytes, RecvBytes, SlowCount, AvgTakeMs        int64
	S2xx, S3xx, S404, S4xx, S499, S500, S502, S5xx    int64
}

const schema = `
CREATE TABLE IF NOT EXISTS minute_stats(
  date INTEGER, hour INTEGER, minute INTEGER,
  pv INTEGER, uv INTEGER, ip_count INTEGER, requests INTEGER,
  spider_count INTEGER, pending_count INTEGER, bot_count INTEGER,
  sent_bytes INTEGER, recv_bytes INTEGER, avg_take_ms INTEGER, slow_count INTEGER,
  s2xx INTEGER, s3xx INTEGER, s404 INTEGER, s4xx INTEGER,
  s499 INTEGER, s500 INTEGER, s502 INTEGER, s5xx INTEGER,
  PRIMARY KEY(date, hour, minute)
);
CREATE TABLE IF NOT EXISTS hourly_stats(
  date INTEGER, hour INTEGER, pv INTEGER, uv INTEGER, requests INTEGER,
  spider_count INTEGER, pending_count INTEGER, bot_count INTEGER,
  sent_bytes INTEGER, recv_bytes INTEGER, avg_take_ms INTEGER, slow_count INTEGER,
  s2xx INTEGER, s3xx INTEGER, s404 INTEGER, s4xx INTEGER, s499 INTEGER, s500 INTEGER, s502 INTEGER, s5xx INTEGER,
  PRIMARY KEY(date,hour));
CREATE TABLE IF NOT EXISTS daily_stats(
  date INTEGER PRIMARY KEY, pv INTEGER, uv INTEGER, requests INTEGER,
  spider_count INTEGER, pending_count INTEGER, bot_count INTEGER,
  sent_bytes INTEGER, recv_bytes INTEGER, avg_take_ms INTEGER, slow_count INTEGER,
  s2xx INTEGER, s3xx INTEGER, s404 INTEGER, s4xx INTEGER, s499 INTEGER, s500 INTEGER, s502 INTEGER, s5xx INTEGER,
  uv_hll BLOB, quality_flag INTEGER DEFAULT 0);
CREATE TABLE IF NOT EXISTS spider_stats(date INTEGER, hour INTEGER, spider_id INTEGER, requests INTEGER, PRIMARY KEY(date,hour,spider_id));`

// storageMigrations：基线为 user_version 隐含的 v1（建表），v2 给 daily_stats 加 ip_hll。
var storageMigrations = []migrate.Step{
	{To: 2, SQL: "ALTER TABLE daily_stats ADD COLUMN ip_hll BLOB"},
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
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
	if err := migrate.Apply(db, storageMigrations); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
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
	  (date,hour,minute,pv,uv,ip_count,requests,spider_count,pending_count,bot_count,
	   sent_bytes,recv_bytes,avg_take_ms,slow_count,
	   s2xx,s3xx,s404,s4xx,s499,s500,s502,s5xx)
	  VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	  ON CONFLICT(date,hour,minute) DO UPDATE SET
	   pv=excluded.pv, uv=excluded.uv, ip_count=excluded.ip_count, requests=excluded.requests,
	   spider_count=excluded.spider_count, pending_count=excluded.pending_count, bot_count=excluded.bot_count,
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
				r.SpiderCount, r.PendingCount, r.BotCount,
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
	  spider_count,pending_count,bot_count,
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
			&r.SpiderCount, &r.PendingCount, &r.BotCount,
			&r.SentBytes, &r.RecvBytes, &r.AvgTakeMs, &r.SlowCount,
			&r.S2xx, &r.S3xx, &r.S404, &r.S4xx, &r.S499, &r.S500, &r.S502, &r.S5xx); err != nil {
			return nil, err
		}
		r.UV, r.IPCount = uint64(uv), uint64(ip)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) QueryTrendSite(_ int64, startDate, endDate int) ([]aggregate.MinuteRow, error) {
	return s.QueryTrend(startDate, endDate)
}

// QueryHourlyRange 从 hourly_stats 读取按小时颗粒度的趋势原始行(Minute 置 0)。
func (s *Store) QueryHourlyRange(startDate, endDate int) ([]aggregate.MinuteRow, error) {
	rows, err := s.db.Query(`SELECT date,hour,pv,uv,requests,spider_count,sent_bytes,recv_bytes,avg_take_ms,slow_count
	  FROM hourly_stats WHERE date>=? AND date<=? ORDER BY date,hour`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []aggregate.MinuteRow
	for rows.Next() {
		var r aggregate.MinuteRow
		if err := rows.Scan(&r.Date, &r.Hour, &r.PV, &r.UV, &r.Requests, &r.SpiderCount,
			&r.SentBytes, &r.RecvBytes, &r.AvgTakeMs, &r.SlowCount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// QueryDailyRange 从 daily_stats 读取按天颗粒度的趋势原始行(Hour/Minute 置 0,UV 取整数 uv 列)。
func (s *Store) QueryDailyRange(startDate, endDate int) ([]aggregate.MinuteRow, error) {
	rows, err := s.db.Query(`SELECT date,pv,uv,requests,spider_count,sent_bytes,recv_bytes,avg_take_ms,slow_count
	  FROM daily_stats WHERE date>=? AND date<=? ORDER BY date`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []aggregate.MinuteRow
	for rows.Next() {
		var r aggregate.MinuteRow
		if err := rows.Scan(&r.Date, &r.PV, &r.UV, &r.Requests, &r.SpiderCount,
			&r.SentBytes, &r.RecvBytes, &r.AvgTakeMs, &r.SlowCount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func uvEstimate(b []byte) int64 {
	if len(b) == 0 {
		return 0
	}
	sk := hyperloglog.New14()
	if err := sk.UnmarshalBinary(b); err != nil {
		return 0
	}
	return int64(sk.Estimate())
}

func (s *Store) WriteDailyCounts(date int, c DailyCounts, uvHLL, ipHLL []byte, degraded bool) error {
	q := 0
	if degraded {
		q = 1
	}
	_, err := s.db.Exec(`INSERT INTO daily_stats
	 (date,pv,uv,requests,spider_count,pending_count,bot_count,sent_bytes,recv_bytes,avg_take_ms,slow_count,
	  s2xx,s3xx,s404,s4xx,s499,s500,s502,s5xx,uv_hll,ip_hll,quality_flag)
	 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	 ON CONFLICT(date) DO UPDATE SET pv=excluded.pv,uv=excluded.uv,requests=excluded.requests,
	  spider_count=excluded.spider_count,pending_count=excluded.pending_count,bot_count=excluded.bot_count,
	  sent_bytes=excluded.sent_bytes,recv_bytes=excluded.recv_bytes,avg_take_ms=excluded.avg_take_ms,
	  slow_count=excluded.slow_count,s2xx=excluded.s2xx,s3xx=excluded.s3xx,s404=excluded.s404,
	  s4xx=excluded.s4xx,s499=excluded.s499,s500=excluded.s500,s502=excluded.s502,s5xx=excluded.s5xx,
	  uv_hll=excluded.uv_hll,ip_hll=excluded.ip_hll,quality_flag=excluded.quality_flag`,
		date, c.PV, uvEstimate(uvHLL), c.Requests, c.SpiderCount, c.PendingCount, c.BotCount,
		c.SentBytes, c.RecvBytes, c.AvgTakeMs, c.SlowCount,
		c.S2xx, c.S3xx, c.S404, c.S4xx, c.S499, c.S500, c.S502, c.S5xx, uvHLL, ipHLL, q)
	return err
}

func (s *Store) QueryIPRange(startDate, endDate int) (uint64, error) {
	rows, err := s.db.Query(`SELECT ip_hll FROM daily_stats WHERE date>=? AND date<=? AND ip_hll IS NOT NULL`, startDate, endDate)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	merged := hyperloglog.New14()
	any := false
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return 0, err
		}
		if len(blob) == 0 {
			continue
		}
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(blob); err != nil {
			continue
		}
		if err := merged.Merge(sk); err != nil {
			return 0, err
		}
		any = true
	}
	if !any {
		return 0, rows.Err()
	}
	return merged.Estimate(), rows.Err()
}

func (s *Store) QueryUVRange(startDate, endDate int) (uint64, error) {
	rows, err := s.db.Query(`SELECT uv_hll FROM daily_stats WHERE date>=? AND date<=? AND uv_hll IS NOT NULL`, startDate, endDate)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	merged := hyperloglog.New14()
	any := false
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return 0, err
		}
		if len(blob) == 0 {
			continue
		}
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(blob); err != nil {
			continue
		}
		if err := merged.Merge(sk); err != nil {
			return 0, err
		}
		any = true
	}
	if !any {
		return 0, rows.Err()
	}
	return merged.Estimate(), rows.Err()
}

func (s *Store) WriteHourly(date, hour int, c DailyCounts, uv uint64) error {
	_, err := s.db.Exec(`INSERT INTO hourly_stats
	 (date,hour,pv,uv,requests,spider_count,pending_count,bot_count,sent_bytes,recv_bytes,avg_take_ms,slow_count,
	  s2xx,s3xx,s404,s4xx,s499,s500,s502,s5xx)
	 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	 ON CONFLICT(date,hour) DO UPDATE SET pv=excluded.pv,uv=excluded.uv,requests=excluded.requests,
	  spider_count=excluded.spider_count,pending_count=excluded.pending_count,bot_count=excluded.bot_count,
	  sent_bytes=excluded.sent_bytes,recv_bytes=excluded.recv_bytes,avg_take_ms=excluded.avg_take_ms,slow_count=excluded.slow_count,
	  s2xx=excluded.s2xx,s3xx=excluded.s3xx,s404=excluded.s404,s4xx=excluded.s4xx,s499=excluded.s499,
	  s500=excluded.s500,s502=excluded.s502,s5xx=excluded.s5xx`,
		date, hour, c.PV, int64(uv), c.Requests, c.SpiderCount, c.PendingCount, c.BotCount,
		c.SentBytes, c.RecvBytes, c.AvgTakeMs, c.SlowCount,
		c.S2xx, c.S3xx, c.S404, c.S4xx, c.S499, c.S500, c.S502, c.S5xx)
	return err
}

func (s *Store) SumMinutesForHour(date, hour int) (DailyCounts, error) {
	var c DailyCounts
	err := s.db.QueryRow(`SELECT
	 COALESCE(sum(requests),0),COALESCE(sum(pv),0),COALESCE(sum(spider_count),0),COALESCE(sum(pending_count),0),
	 COALESCE(sum(bot_count),0),COALESCE(sum(sent_bytes),0),COALESCE(sum(recv_bytes),0),COALESCE(sum(slow_count),0),
	 COALESCE(sum(s2xx),0),COALESCE(sum(s3xx),0),COALESCE(sum(s404),0),COALESCE(sum(s4xx),0),
	 COALESCE(sum(s499),0),COALESCE(sum(s500),0),COALESCE(sum(s502),0),COALESCE(sum(s5xx),0)
	 FROM minute_stats WHERE date=? AND hour=?`, date, hour).Scan(
		&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount, &c.SentBytes, &c.RecvBytes, &c.SlowCount,
		&c.S2xx, &c.S3xx, &c.S404, &c.S4xx, &c.S499, &c.S500, &c.S502, &c.S5xx)
	return c, err
}

func (s *Store) SumMinutesForDay(date int) (DailyCounts, error) {
	var c DailyCounts
	err := s.db.QueryRow(`SELECT
	 COALESCE(sum(requests),0),COALESCE(sum(pv),0),COALESCE(sum(spider_count),0),COALESCE(sum(pending_count),0),
	 COALESCE(sum(bot_count),0),COALESCE(sum(sent_bytes),0),COALESCE(sum(recv_bytes),0),COALESCE(sum(slow_count),0),
	 COALESCE(sum(s2xx),0),COALESCE(sum(s3xx),0),COALESCE(sum(s404),0),COALESCE(sum(s4xx),0),
	 COALESCE(sum(s499),0),COALESCE(sum(s500),0),COALESCE(sum(s502),0),COALESCE(sum(s5xx),0)
	 FROM minute_stats WHERE date=?`, date).Scan(
		&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount, &c.SentBytes, &c.RecvBytes, &c.SlowCount,
		&c.S2xx, &c.S3xx, &c.S404, &c.S4xx, &c.S499, &c.S500, &c.S502, &c.S5xx)
	return c, err
}

// DailyCountsRange 对 daily_stats 整数列做区间求和(历史日聚合用,配当天的 SumMinutesForDay)。
func (s *Store) DailyCountsRange(startDate, endDate int) (DailyCounts, error) {
	var c DailyCounts
	err := s.db.QueryRow(`SELECT
	 COALESCE(sum(requests),0),COALESCE(sum(pv),0),COALESCE(sum(spider_count),0),COALESCE(sum(pending_count),0),
	 COALESCE(sum(bot_count),0),COALESCE(sum(sent_bytes),0),COALESCE(sum(recv_bytes),0),COALESCE(sum(slow_count),0),
	 COALESCE(sum(s2xx),0),COALESCE(sum(s3xx),0),COALESCE(sum(s404),0),COALESCE(sum(s4xx),0),
	 COALESCE(sum(s499),0),COALESCE(sum(s500),0),COALESCE(sum(s502),0),COALESCE(sum(s5xx),0)
	 FROM daily_stats WHERE date>=? AND date<=?`, startDate, endDate).Scan(
		&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount, &c.SentBytes, &c.RecvBytes, &c.SlowCount,
		&c.S2xx, &c.S3xx, &c.S404, &c.S4xx, &c.S499, &c.S500, &c.S502, &c.S5xx)
	return c, err
}

// mergeHLLInto 把区间内 daily_stats.col 列的 HLL 逐个 merge 进 dst。col 为受控常量(uv_hll/ip_hll),无注入风险。
func (s *Store) mergeHLLInto(col string, startDate, endDate int, dst *hyperloglog.Sketch) error {
	rows, err := s.db.Query(`SELECT `+col+` FROM daily_stats WHERE date>=? AND date<=? AND `+col+` IS NOT NULL`, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return err
		}
		if len(blob) == 0 {
			continue
		}
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(blob); err != nil {
			continue
		}
		if err := dst.Merge(sk); err != nil {
			return err
		}
	}
	return rows.Err()
}

// MergeUVInto 把区间内 uv_hll 逐个 merge 进 dst(跨站 summary 时对同一个 dst 累积所有站点)。
func (s *Store) MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error {
	return s.mergeHLLInto("uv_hll", startDate, endDate, dst)
}

// MergeIPInto 把区间内 ip_hll 逐个 merge 进 dst。
func (s *Store) MergeIPInto(startDate, endDate int, dst *hyperloglog.Sketch) error {
	return s.mergeHLLInto("ip_hll", startDate, endDate, dst)
}

func (s *Store) Close() error {
	close(s.closing)
	return s.db.Close()
}

// --- 测试助手 ---
func (s *Store) readDailyForTest(date int) (DailyCounts, error) {
	var c DailyCounts
	err := s.db.QueryRow(`SELECT requests,pv,spider_count,pending_count,bot_count FROM daily_stats WHERE date=?`, date).
		Scan(&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount)
	return c, err
}
func (s *Store) qualityFlagForTest(date int) int {
	var q int
	s.db.QueryRow(`SELECT quality_flag FROM daily_stats WHERE date=?`, date).Scan(&q)
	return q
}
