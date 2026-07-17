package detaildb

import "database/sql"

// uaDictID 安全取 dict_ua id：先 SELECT、命中用其 id；未命中带解析列 INSERT；不使用 ON CONFLICT+LastInsertId。
func (d *DB) uaDictID(tx *sql.Tx, value, browser, os string, deviceType int) (int64, error) {
	if id, ok := d.ua.m[value]; ok {
		return id, nil
	}
	if len(d.ua.m) >= d.ua.limit {
		return 1, nil // __overflow__
	}
	var id int64
	err := tx.QueryRow(`SELECT id FROM dict_ua WHERE value=?`, value).Scan(&id)
	if err == sql.ErrNoRows {
		res, e := tx.Exec(`INSERT INTO dict_ua(value,browser,os,device_type) VALUES(?,?,?,?)`, value, browser, os, deviceType)
		if e != nil {
			return 0, e
		}
		id, _ = res.LastInsertId()
	} else if err != nil {
		return 0, err
	}
	d.ua.m[value] = id
	return id, nil
}

type Dist struct {
	Devices  map[int]int64
	Browsers []TopItem
	OS       []TopItem
}

type RegionCount struct {
	RegionID int64
	Count    int64
}

type SpiderCount struct {
	SpiderID int
	Count    int64
}

func (d *DB) ClientDist(day0, day1 int64) (Dist, error) {
	out := Dist{Devices: map[int]int64{}}
	rows, err := d.db.Query(`SELECT device,count(*) FROM access_log WHERE ts>=? AND ts<? GROUP BY device`, day0, day1)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var dev int
		var c int64
		if err := rows.Scan(&dev, &c); err != nil {
			rows.Close()
			return out, err
		}
		out.Devices[dev] = c
	}
	rows.Close()
	out.Browsers, err = d.uaGroupTop(day0, day1, "browser")
	if err != nil {
		return out, err
	}
	out.OS, err = d.uaGroupTop(day0, day1, "os")
	return out, err
}

func (d *DB) uaGroupTop(day0, day1 int64, col string) ([]TopItem, error) {
	q := `SELECT COALESCE(NULLIF(ua.` + col + `,''),'unknown') g, count(*) c
	 FROM access_log a JOIN dict_ua ua ON a.ua_id=ua.id
	 WHERE a.ts>=? AND a.ts<? GROUP BY g ORDER BY c DESC LIMIT 20`
	rows, err := d.db.Query(q, day0, day1)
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

func (d *DB) RegionDist(day0, day1 int64, limit int) ([]RegionCount, error) {
	rows, err := d.db.Query(`SELECT region_id,count(*) c FROM access_log
	 WHERE ts>=? AND ts<? AND region_id>0 GROUP BY region_id ORDER BY c DESC LIMIT ?`, day0, day1, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RegionCount
	for rows.Next() {
		var r RegionCount
		if err := rows.Scan(&r.RegionID, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) SpiderDist(day0, day1 int64) ([]SpiderCount, error) {
	rows, err := d.db.Query(`SELECT spider_id,count(*) c FROM access_log
	 WHERE ts>=? AND ts<? AND spider_state=1 GROUP BY spider_id ORDER BY c DESC`, day0, day1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SpiderCount
	for rows.Next() {
		var s SpiderCount
		if err := rows.Scan(&s.SpiderID, &s.Count); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) StatusDist(day0, day1 int64) (map[int]int64, error) {
	rows, err := d.db.Query(`SELECT status/100 b, count(*) c FROM access_log
	 WHERE ts>=? AND ts<? GROUP BY b`, day0, day1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int64{}
	for rows.Next() {
		var b int
		var c int64
		if err := rows.Scan(&b, &c); err != nil {
			return nil, err
		}
		out[b] = c
	}
	return out, rows.Err()
}
