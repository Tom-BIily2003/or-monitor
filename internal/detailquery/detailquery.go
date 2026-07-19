package detailquery

import (
	"sort"

	"or-monitor/internal/detaildb"
)

func TopNMerged(dbs []*detaildb.DB, kind string, day0, day1 int64, limit int) ([]detaildb.TopItem, bool) {
	agg := map[string]int64{}
	for _, d := range dbs {
		var items []detaildb.TopItem
		var err error
		if kind == "method" {
			items, err = d.TopMethod(day0, day1, limit*5)
		} else {
			items, err = d.TopN(kind, day0, day1, limit*5)
		}
		if err != nil {
			continue
		}
		for _, it := range items {
			agg[it.Value] += it.Count
		}
	}
	out := make([]detaildb.TopItem, 0, len(agg))
	for v, c := range agg {
		out = append(out, detaildb.TopItem{Value: v, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, len(dbs) > 1
}

func LogsMerged(dbs []*detaildb.DB, f detaildb.LogFilter) []detaildb.LogRow {
	var all []detaildb.LogRow
	for _, d := range dbs {
		rows, err := d.Logs(f)
		if err != nil {
			continue
		}
		all = append(all, rows...)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].TS != all[j].TS {
			return all[i].TS > all[j].TS
		}
		return all[i].ID > all[j].ID
	})
	if len(all) > f.Limit {
		all = all[:f.Limit]
	}
	return all
}
