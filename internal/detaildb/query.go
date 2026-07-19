package detaildb

import "fmt"

type TopItem struct {
	Value string
	Count int64
}

var topDictTable = map[string]struct{ table, col string }{
	"uri":     {"dict_uri", "uri_id"},
	"ip":      {"dict_ip", "ip_id"},
	"referer": {"dict_referer", "referer_id"},
	"ua":      {"dict_ua", "ua_id"},
}

func (d *DB) TopN(kind string, day0, day1 int64, limit int) ([]TopItem, error) {
	m, ok := topDictTable[kind]
	if !ok {
		return nil, fmt.Errorf("bad top kind %q", kind)
	}
	q := `SELECT x.value, count(*) c FROM access_log a JOIN ` + m.table + ` x ON a.` + m.col + `=x.id
	 WHERE a.ts>=? AND a.ts<? GROUP BY a.` + m.col + ` ORDER BY c DESC LIMIT ?`
	rows, err := d.db.Query(q, day0, day1, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopItem
	for rows.Next() {
		var it TopItem
		if err := rows.Scan(&it.Value, &it.Count); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

var methodVerb = map[int]string{1: "GET", 2: "POST", 3: "HEAD", 4: "PUT", 5: "DELETE"}

func (d *DB) TopMethod(day0, day1 int64, limit int) ([]TopItem, error) {
	rows, err := d.db.Query(`SELECT method, count(*) c FROM access_log
	 WHERE ts>=? AND ts<? GROUP BY method ORDER BY c DESC LIMIT ?`, day0, day1, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopItem
	for rows.Next() {
		var code int
		var cnt int64
		if err := rows.Scan(&code, &cnt); err != nil {
			return nil, err
		}
		verb, ok := methodVerb[code]
		if !ok {
			verb = "OTHER"
		}
		out = append(out, TopItem{Value: verb, Count: cnt})
	}
	return out, rows.Err()
}

type LogFilter struct {
	Day0, Day1           int64
	StatusMin, StatusMax int
	TakeMin              int
	SpiderState          int // -1=全部
	SpiderID             int // 0=不过滤;>0 仅该蜘蛛
	CursorTS, CursorID   int64
	Limit                int
}

type LogRow struct {
	ID, TS      int64
	IP, URI, UA string
	Status      int
	TakeMs      int
	Device      int
	SpiderState int
	SentBytes   int64
}

func (d *DB) Logs(f LogFilter) ([]LogRow, error) {
	q := `SELECT a.id,a.ts,ip.value,u.value,ua.value,a.status,a.take_ms,a.device,a.spider_state,a.sent_bytes
	 FROM access_log a
	 JOIN dict_ip ip ON a.ip_id=ip.id
	 JOIN dict_uri u ON a.uri_id=u.id
	 JOIN dict_ua ua ON a.ua_id=ua.id
	 WHERE a.ts>=? AND a.ts<?`
	args := []any{f.Day0, f.Day1}
	if f.StatusMin > 0 {
		q += ` AND a.status>=?`
		args = append(args, f.StatusMin)
	}
	if f.StatusMax > 0 {
		q += ` AND a.status<=?`
		args = append(args, f.StatusMax)
	}
	if f.TakeMin > 0 {
		q += ` AND a.take_ms>=?`
		args = append(args, f.TakeMin)
	}
	if f.SpiderState >= 0 {
		q += ` AND a.spider_state=?`
		args = append(args, f.SpiderState)
	}
	if f.SpiderID > 0 {
		q += ` AND a.spider_id=?`
		args = append(args, f.SpiderID)
	}
	if f.CursorTS > 0 {
		q += ` AND (a.ts<? OR (a.ts=? AND a.id<?))`
		args = append(args, f.CursorTS, f.CursorTS, f.CursorID)
	}
	q += ` ORDER BY a.ts DESC, a.id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := d.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LogRow
	for rows.Next() {
		var r LogRow
		if err := rows.Scan(&r.ID, &r.TS, &r.IP, &r.URI, &r.UA, &r.Status, &r.TakeMs, &r.Device, &r.SpiderState, &r.SentBytes); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
