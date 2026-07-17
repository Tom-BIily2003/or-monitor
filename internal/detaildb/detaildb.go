package detaildb

import (
	"database/sql"
	"sync"

	_ "modernc.org/sqlite"
	"or-monitor/internal/storage"
)

type Row struct {
	TS          int64
	IP          string
	URI         string
	Referer     string
	UA          string
	Method      int
	Status      int
	TakeMs      int
	Device      int
	Browser     string
	OS          string
	SpiderState int
	SpiderID    int
	SentBytes   int64
	RecvBytes   int64
	IsHTTPS     bool
	SessionID   int64
	RegionID    int64
}

type DictLimits struct{ URI, UA, Referer, IP int }

// dictIDCache: value→id 内存缓存；涨到 limit 后新值一律归并到 __overflow__(id=1)，无淘汰。
type dictIDCache struct {
	m     map[string]int64
	limit int
}

func newDictIDCache(limit int) *dictIDCache {
	return &dictIDCache{m: make(map[string]int64), limit: limit}
}

type DB struct {
	db     *sql.DB
	limits DictLimits
	mu     sync.Mutex // 单写协程等价：所有写方法持锁串行

	ip, uri, ref, ua *dictIDCache
}

const detailSchema = `
CREATE TABLE IF NOT EXISTS access_log(
  id INTEGER PRIMARY KEY, ts INTEGER,
  ip_id INTEGER, uri_id INTEGER, referer_id INTEGER, ua_id INTEGER, method INTEGER,
  status INTEGER, take_ms INTEGER, sent_bytes INTEGER, recv_bytes INTEGER,
  is_https INTEGER, spider_state INTEGER, spider_id INTEGER, device INTEGER,
  session_id INTEGER, region_id INTEGER
);
CREATE INDEX IF NOT EXISTS idx_ts ON access_log(ts);
CREATE INDEX IF NOT EXISTS idx_ts_status ON access_log(ts,status);
CREATE INDEX IF NOT EXISTS idx_ts_uri ON access_log(ts,uri_id);
CREATE INDEX IF NOT EXISTS idx_ts_ip ON access_log(ts,ip_id);
CREATE INDEX IF NOT EXISTS idx_ts_spider ON access_log(ts,spider_state);
CREATE INDEX IF NOT EXISTS idx_ip_spider ON access_log(ip_id,spider_state);
CREATE TABLE IF NOT EXISTS dict_ip(id INTEGER PRIMARY KEY, value TEXT UNIQUE);
CREATE TABLE IF NOT EXISTS dict_uri(id INTEGER PRIMARY KEY, value TEXT UNIQUE);
CREATE TABLE IF NOT EXISTS dict_referer(id INTEGER PRIMARY KEY, value TEXT UNIQUE);
CREATE TABLE IF NOT EXISTS dict_ua(id INTEGER PRIMARY KEY, value TEXT UNIQUE,
  browser TEXT, browser_ver TEXT, os TEXT, device_type INTEGER, spider_id INTEGER);
INSERT OR IGNORE INTO dict_ip(id,value) VALUES(1,'__overflow__');
INSERT OR IGNORE INTO dict_uri(id,value) VALUES(1,'__overflow__');
INSERT OR IGNORE INTO dict_referer(id,value) VALUES(1,'__overflow__');
INSERT OR IGNORE INTO dict_ua(id,value) VALUES(1,'__overflow__');`

func Open(path string, limits DictLimits) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	for _, p := range []string{"PRAGMA journal_mode=WAL", "PRAGMA synchronous=NORMAL", "PRAGMA busy_timeout=5000"} {
		if _, err := db.Exec(p); err != nil {
			return nil, err
		}
	}
	if _, err := db.Exec(detailSchema); err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA user_version=1"); err != nil {
		return nil, err
	}
	return &DB{
		db: db, limits: limits,
		ip:  newDictIDCache(limits.IP),
		uri: newDictIDCache(limits.URI),
		ref: newDictIDCache(limits.Referer),
		ua:  newDictIDCache(limits.UA),
	}, nil
}

// DB 暴露底层 *sql.DB 供同包扩展使用。
func (d *DB) conn() *sql.DB { return d.db }

// DayCategoryCounts 按 spec 口径从 access_log 聚合 [day0,day1) 区间，供日终重建。
func (d *DB) DayCategoryCounts(day0, day1 int64, slowMs int) (storage.DailyCounts, error) {
	var c storage.DailyCounts
	err := d.db.QueryRow(`SELECT
	 count(*),
	 COALESCE(sum(CASE WHEN spider_state=0 AND device!=3 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN spider_state=1 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN spider_state=3 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN device=3 AND spider_state IN (0,2) THEN 1 ELSE 0 END),0),
	 COALESCE(sum(sent_bytes),0),COALESCE(sum(recv_bytes),0),
	 COALESCE(sum(CASE WHEN take_ms>=? THEN 1 ELSE 0 END),0),
	 COALESCE(CAST(avg(take_ms) AS INTEGER),0),
	 COALESCE(sum(CASE WHEN status>=200 AND status<300 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status>=300 AND status<400 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status=404 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status>=400 AND status<500 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status=499 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status=500 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status=502 THEN 1 ELSE 0 END),0),
	 COALESCE(sum(CASE WHEN status>=500 AND status<600 AND status!=500 AND status!=502 THEN 1 ELSE 0 END),0)
	 FROM access_log WHERE ts>=? AND ts<?`, slowMs, day0, day1).Scan(
		&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount,
		&c.SentBytes, &c.RecvBytes, &c.SlowCount, &c.AvgTakeMs,
		&c.S2xx, &c.S3xx, &c.S404, &c.S4xx, &c.S499, &c.S500, &c.S502, &c.S5xx)
	return c, err
}

func (d *DB) Close() error { return d.db.Close() }

func (d *DB) dictID(tx *sql.Tx, table string, c *dictIDCache, value string) (int64, error) {
	if id, ok := c.m[value]; ok {
		return id, nil
	}
	if len(c.m) >= c.limit {
		return 1, nil // __overflow__
	}
	var id int64
	err := tx.QueryRow(`SELECT id FROM `+table+` WHERE value=?`, value).Scan(&id)
	if err == sql.ErrNoRows {
		res, e := tx.Exec(`INSERT INTO `+table+`(value) VALUES(?)`, value)
		if e != nil {
			return 0, e
		}
		id, _ = res.LastInsertId()
	} else if err != nil {
		return 0, err
	}
	c.m[value] = id
	return id, nil
}

func (d *DB) Write(rows []Row) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO access_log
	  (ts,ip_id,uri_id,referer_id,ua_id,method,status,take_ms,sent_bytes,recv_bytes,
	   is_https,spider_state,spider_id,device,session_id,region_id)
	  VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	for _, r := range rows {
		ipID, e := d.dictID(tx, "dict_ip", d.ip, r.IP)
		if e != nil {
			tx.Rollback()
			return e
		}
		uriID, _ := d.dictID(tx, "dict_uri", d.uri, r.URI)
		refID, _ := d.dictID(tx, "dict_referer", d.ref, r.Referer)
		uaID, e2 := d.uaDictID(tx, r.UA, r.Browser, r.OS, r.Device)
		if e2 != nil {
			tx.Rollback()
			return e2
		}
		https := 0
		if r.IsHTTPS {
			https = 1
		}
		if _, e := stmt.Exec(r.TS, ipID, uriID, refID, uaID, r.Method, r.Status, r.TakeMs,
			r.SentBytes, r.RecvBytes, https, r.SpiderState, r.SpiderID, r.Device,
			r.SessionID, r.RegionID); e != nil {
			tx.Rollback()
			return e
		}
	}
	return tx.Commit()
}

// BackfillSpider 把 [day0,day1) 内 spider_state=3 且 IP 命中结论的行改写。
// spiderID>0 → state=1(real)；spiderID==0 → state=2(fake)。
func (d *DB) BackfillSpider(ipToSpider map[string]int, day0, day1 int64) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var total int64
	tx, err := d.db.Begin()
	if err != nil {
		return 0, err
	}
	for ip, sid := range ipToSpider {
		var ipID int64
		if err := tx.QueryRow(`SELECT id FROM dict_ip WHERE value=?`, ip).Scan(&ipID); err != nil {
			continue
		}
		state := 1
		if sid == 0 {
			state = 2
		}
		res, e := tx.Exec(`UPDATE access_log SET spider_state=?, spider_id=?
		  WHERE ip_id=? AND ts>=? AND ts<? AND spider_state=3`, state, sid, ipID, day0, day1)
		if e != nil {
			tx.Rollback()
			return 0, e
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, tx.Commit()
}

// --- 测试助手 ---
func (d *DB) countAccess() (int64, error) {
	var n int64
	err := d.db.QueryRow(`SELECT count(*) FROM access_log`).Scan(&n)
	return n, err
}
func (d *DB) dictSize(table string) int64 {
	var n int64
	d.db.QueryRow(`SELECT count(*) FROM ` + table + ` WHERE id>1`).Scan(&n)
	return n
}
func (d *DB) spiderStateOf(ip string) int {
	var st int
	d.db.QueryRow(`SELECT a.spider_state FROM access_log a JOIN dict_ip i ON a.ip_id=i.id WHERE i.value=? LIMIT 1`, ip).Scan(&st)
	return st
}
