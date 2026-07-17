package dbmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"or-monitor/internal/detaildb"
)

// DetailsForRange 打开 [day0,day1) 覆盖的各月库（含跨月），只开已存在的月库文件、缺失月跳过
// （不新建——否则用任意日期区间查询会静默生成大量空库文件）。逐月从当月 1 号步进，避免 AddDate 月末溢出。
func (m *Manager) DetailsForRange(siteID, day0, day1 int64) []*detaildb.DB {
	seen := map[string]bool{}
	var out []*detaildb.DB
	start := time.Unix(day0, 0).In(m.loc)
	end := time.Unix(day1, 0).In(m.loc)
	cur := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, m.loc)
	last := time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, m.loc)
	for !cur.After(last) {
		ym := cur.Format("2006-01")
		if !seen[ym] {
			seen[ym] = true
			m.mu.Lock()
			ref, opened := m.details[fmt.Sprintf("%d|%s", siteID, ym)]
			m.mu.Unlock()
			if opened {
				out = append(out, ref.DB)
			} else {
				path := filepath.Join(siteDir(m.dataDir, siteID), ym+".db")
				if _, err := os.Stat(path); err == nil {
					if db, e := m.Detail(siteID, cur.Unix()); e == nil {
						out = append(out, db)
					}
				}
			}
		}
		cur = cur.AddDate(0, 1, 0)
	}
	return out
}
