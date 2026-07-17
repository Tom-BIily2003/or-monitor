package detailquery

import (
	"sort"

	"or-monitor/internal/detaildb"
)

func topFromMap(m map[string]int64, limit int) []detaildb.TopItem {
	var out []detaildb.TopItem
	for v, c := range m {
		out = append(out, detaildb.TopItem{Value: v, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func ClientMerged(dbs []*detaildb.DB, day0, day1 int64) (detaildb.Dist, bool) {
	out := detaildb.Dist{Devices: map[int]int64{}}
	brow := map[string]int64{}
	osm := map[string]int64{}
	for _, d := range dbs {
		cd, err := d.ClientDist(day0, day1)
		if err != nil {
			continue
		}
		for k, v := range cd.Devices {
			out.Devices[k] += v
		}
		for _, b := range cd.Browsers {
			brow[b.Value] += b.Count
		}
		for _, o := range cd.OS {
			osm[o.Value] += o.Count
		}
	}
	out.Browsers = topFromMap(brow, 20)
	out.OS = topFromMap(osm, 20)
	return out, len(dbs) > 1
}

func RegionMerged(dbs []*detaildb.DB, day0, day1 int64, limit int) ([]detaildb.RegionCount, bool) {
	agg := map[int64]int64{}
	for _, d := range dbs {
		rs, err := d.RegionDist(day0, day1, limit*5)
		if err != nil {
			continue
		}
		for _, r := range rs {
			agg[r.RegionID] += r.Count
		}
	}
	var out []detaildb.RegionCount
	for id, c := range agg {
		out = append(out, detaildb.RegionCount{RegionID: id, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, len(dbs) > 1
}

func SpiderMerged(dbs []*detaildb.DB, day0, day1 int64) ([]detaildb.SpiderCount, bool) {
	agg := map[int]int64{}
	for _, d := range dbs {
		ss, err := d.SpiderDist(day0, day1)
		if err != nil {
			continue
		}
		for _, s := range ss {
			agg[s.SpiderID] += s.Count
		}
	}
	var out []detaildb.SpiderCount
	for id, c := range agg {
		out = append(out, detaildb.SpiderCount{SpiderID: id, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out, len(dbs) > 1
}

func StatusMerged(dbs []*detaildb.DB, day0, day1 int64) (map[int]int64, bool) {
	out := map[int]int64{}
	for _, d := range dbs {
		m, err := d.StatusDist(day0, day1)
		if err != nil {
			continue
		}
		for k, v := range m {
			out[k] += v
		}
	}
	return out, len(dbs) > 1
}
