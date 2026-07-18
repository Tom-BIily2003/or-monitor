package metadb

import "log"

// RegionName 查 region_id → 名称三段（供报表还原）。
func (d *DB) RegionName(id int64) (country, province, city string) {
	err := d.db.QueryRow(`SELECT country,province,city FROM region_names WHERE region_id=?`, id).Scan(&country, &province, &city)
	if err != nil && err.Error() != "sql: no rows in result set" {
		log.Printf("regionname: %v", err)
	}
	return
}
