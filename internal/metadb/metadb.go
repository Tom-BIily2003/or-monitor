package metadb

import (
	"database/sql"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const SitesLimit = 10000

type Site struct {
	ID       int64
	Host     string
	Status   int
	AliasOf  int64
	ReqCount int64
}

// SiteRec 供 siteresolver 预载用。
type SiteRec struct {
	ID      int64
	Host    string
	Status  int
	AliasOf int64
}

type DB struct {
	db *sql.DB
	mu sync.Mutex // 串行化写（meta.db 单写）
}

const metaSchema = `
CREATE TABLE IF NOT EXISTS sites(
  site_id INTEGER PRIMARY KEY AUTOINCREMENT,
  host TEXT UNIQUE, status INTEGER DEFAULT 0,
  alias_of INTEGER DEFAULT 0, first_seen INTEGER, req_count INTEGER DEFAULT 0
);
CREATE TABLE IF NOT EXISTS spider_ip_verify(
  ip TEXT PRIMARY KEY, spider_id INTEGER, hostname TEXT,
  verified_at INTEGER, expire_at INTEGER
);
CREATE TABLE IF NOT EXISTS region_names(
  region_id INTEGER PRIMARY KEY, country TEXT, province TEXT, city TEXT
);`

func Open(path string) (*DB, error) {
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
	if _, err := db.Exec(metaSchema); err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA user_version=1"); err != nil {
		return nil, err
	}
	return &DB{db: db}, nil
}

func (d *DB) Close() error { return d.db.Close() }

func (d *DB) UpsertSeen(host string, add int64) (int64, int, int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.db.Exec(`INSERT INTO sites(host,status,first_seen,req_count)
	  VALUES(?,0,strftime('%s','now'),?)
	  ON CONFLICT(host) DO UPDATE SET req_count=req_count+excluded.req_count`, host, add)
	if err != nil {
		return 0, 0, 0, err
	}
	var id, aliasOf int64
	var status int
	err = d.db.QueryRow(`SELECT site_id,status,alias_of FROM sites WHERE host=?`, host).Scan(&id, &status, &aliasOf)
	return id, status, aliasOf, err
}

func (d *DB) AllSites() ([]SiteRec, error) {
	rows, err := d.db.Query(`SELECT site_id,host,status,alias_of FROM sites`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SiteRec
	for rows.Next() {
		var s SiteRec
		if err := rows.Scan(&s.ID, &s.Host, &s.Status, &s.AliasOf); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) ListSites(status int) ([]Site, error) {
	rows, err := d.db.Query(`SELECT site_id,host,status,alias_of,req_count FROM sites WHERE status=? ORDER BY req_count DESC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Site
	for rows.Next() {
		var s Site
		if err := rows.Scan(&s.ID, &s.Host, &s.Status, &s.AliasOf, &s.ReqCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) setStatus(siteID int64, status int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.db.Exec(`UPDATE sites SET status=? WHERE site_id=?`, status, siteID)
	return err
}

func (d *DB) Promote(siteID int64) error { return d.setStatus(siteID, 1) }
func (d *DB) Ignore(siteID int64) error  { return d.setStatus(siteID, 2) }

func (d *DB) SetAlias(siteID, target int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.db.Exec(`UPDATE sites SET alias_of=? WHERE site_id=?`, target, siteID)
	return err
}

func (d *DB) Get(ip string) (int, bool) {
	var spiderID int
	var expire int64
	err := d.db.QueryRow(`SELECT spider_id,expire_at FROM spider_ip_verify WHERE ip=?`, ip).Scan(&spiderID, &expire)
	if err != nil {
		return 0, false
	}
	if expire < time.Now().Unix() {
		return 0, false
	}
	return spiderID, true
}

func (d *DB) Put(ip string, spiderID int, expireUnix int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.db.Exec(`INSERT INTO spider_ip_verify(ip,spider_id,hostname,verified_at,expire_at)
	  VALUES(?,?,'',strftime('%s','now'),?)
	  ON CONFLICT(ip) DO UPDATE SET spider_id=excluded.spider_id, verified_at=excluded.verified_at, expire_at=excluded.expire_at`,
		ip, spiderID, expireUnix)
}

func (d *DB) UpsertRegion(id int64, country, province, city string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.db.Exec(`INSERT INTO region_names(region_id,country,province,city) VALUES(?,?,?,?)
	  ON CONFLICT(region_id) DO NOTHING`, id, country, province, city)
	return err
}
