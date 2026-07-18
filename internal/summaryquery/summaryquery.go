package summaryquery

import (
	"sort"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/aggregate"
	"or-monitor/internal/storage"
)

// Result 是一站或跨站在某区间的汇总(整数指标 + 去重估计)。
type Result struct {
	PV, UV, IP, Requests, Bytes, Spider int64
}

// StatStore 是 summaryquery 需要的 storage.Store 子集(*storage.Store 满足)。
type StatStore interface {
	DailyCountsRange(startDate, endDate int) (storage.DailyCounts, error)
	SumMinutesForDay(date int) (storage.DailyCounts, error)
	MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error
	MergeIPInto(startDate, endDate int, dst *hyperloglog.Sketch) error
}

// Snapshot 提供当天内存 sketch 的只读副本(*aggregate.Sharded 满足)。
type Snapshot interface {
	TodayUVSketch(site int64) []byte
	TodayIPSketch(site int64) []byte
}

// SiteStore 绑定一个独立站点与其统计库。
type SiteStore struct {
	ID    int64
	Store StatStore
}

// Accumulate 把某站 [start,end] 的整数计数返回,并把 uv/ip 累积进 dstUV/dstIP。
// 当天(today ∈ [start,end])整数走 SumMinutesForDay、去重走内存快照(daily 尚未落盘)。
func Accumulate(site int64, st StatStore, snap Snapshot, start, end, today int,
	dstUV, dstIP *hyperloglog.Sketch) (pv, requests, bytes, spider int64, err error) {
	hist, err := st.DailyCountsRange(start, end)
	if err != nil {
		return
	}
	pv, requests, bytes, spider = hist.PV, hist.Requests, hist.SentBytes, hist.SpiderCount
	if err = st.MergeUVInto(start, end, dstUV); err != nil {
		return
	}
	if err = st.MergeIPInto(start, end, dstIP); err != nil {
		return
	}
	if today >= start && today <= end {
		var t storage.DailyCounts
		if t, err = st.SumMinutesForDay(today); err != nil {
			return
		}
		pv += t.PV
		requests += t.Requests
		bytes += t.SentBytes
		spider += t.SpiderCount
		if b := snap.TodayUVSketch(site); len(b) > 0 {
			sk := hyperloglog.New14()
			if sk.UnmarshalBinary(b) == nil {
				_ = dstUV.Merge(sk)
			}
		}
		if b := snap.TodayIPSketch(site); len(b) > 0 {
			sk := hyperloglog.New14()
			if sk.UnmarshalBinary(b) == nil {
				_ = dstIP.Merge(sk)
			}
		}
	}
	return
}

// SiteSummary 单站汇总。
func SiteSummary(site int64, st StatStore, snap Snapshot, start, end, today int) (Result, error) {
	dstUV, dstIP := hyperloglog.New14(), hyperloglog.New14()
	pv, req, by, sp, err := Accumulate(site, st, snap, start, end, today, dstUV, dstIP)
	if err != nil {
		return Result{}, err
	}
	return Result{PV: pv, UV: int64(dstUV.Estimate()), IP: int64(dstIP.Estimate()),
		Requests: req, Bytes: by, Spider: sp}, nil
}

// CrossSummary 跨站汇总:整数各站相加,uv/ip 对同一 sketch merge 后取基数。
func CrossSummary(sites []SiteStore, snap Snapshot, start, end, today int) (Result, error) {
	dstUV, dstIP := hyperloglog.New14(), hyperloglog.New14()
	var pv, req, by, sp int64
	for _, s := range sites {
		p, r, b, spd, err := Accumulate(s.ID, s.Store, snap, start, end, today, dstUV, dstIP)
		if err != nil {
			return Result{}, err
		}
		pv += p
		req += r
		by += b
		sp += spd
	}
	return Result{PV: pv, UV: int64(dstUV.Estimate()), IP: int64(dstIP.Estimate()),
		Requests: req, Bytes: by, Spider: sp}, nil
}

// RankItem 是排行榜一行(内嵌 Result)。
type RankItem struct {
	ID int64
	Result
}

// Rank 对各站 SiteSummary 后按 metric 排序,返回前 limit 项(limit<=0 全部)。
func Rank(sites []SiteStore, snap Snapshot, metric string, start, end, today int, order string, limit int) ([]RankItem, error) {
	items := make([]RankItem, 0, len(sites))
	for _, s := range sites {
		r, err := SiteSummary(s.ID, s.Store, snap, start, end, today)
		if err != nil {
			return nil, err
		}
		items = append(items, RankItem{ID: s.ID, Result: r})
	}
	val := func(r Result) int64 {
		switch metric {
		case "uv":
			return r.UV
		case "ip":
			return r.IP
		case "requests":
			return r.Requests
		case "bytes":
			return r.Bytes
		case "spider":
			return r.Spider
		default:
			return r.PV
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := val(items[i].Result), val(items[j].Result)
		if order == "asc" {
			return a < b
		}
		return a > b
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

// TrendSource 是 trend 需要的 storage.Store 子集(*storage.Store 满足)。
type TrendSource interface {
	QueryTrend(startDate, endDate int) ([]aggregate.MinuteRow, error)       // minute
	QueryHourlyRange(startDate, endDate int) ([]aggregate.MinuteRow, error) // hour
	QueryDailyRange(startDate, endDate int) ([]aggregate.MinuteRow, error)  // day
	MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error      // day all-uv 精确
}

// TrendSite 绑定一个站点与其趋势数据源。
type TrendSite struct {
	ID  int64
	Src TrendSource
}

func rowTS(loc *time.Location, r aggregate.MinuteRow, gran string) int64 {
	y, m, d := r.Date/10000, (r.Date/100)%100, r.Date%100
	hh, mm := 0, 0
	switch gran {
	case "minute":
		hh, mm = r.Hour, r.Minute
	case "hour":
		hh = r.Hour
	}
	return time.Date(y, time.Month(m), d, hh, mm, 0, 0, loc).Unix()
}

func srcRows(src TrendSource, gran string, start, end int) ([]aggregate.MinuteRow, error) {
	switch gran {
	case "hour":
		return src.QueryHourlyRange(start, end)
	case "day":
		return src.QueryDailyRange(start, end)
	default:
		return src.QueryTrend(start, end)
	}
}

// TrendSeries 生成跨颗粒度趋势序列。len(sites)==1 为单站;>1 为跨站桶累加。
func TrendSeries(loc *time.Location, sites []TrendSite, gran string, start, end int) ([]aggregate.TrendRow, bool, error) {
	if gran != "hour" && gran != "day" {
		gran = "minute"
	}
	byTS := map[int64]*aggregate.TrendRow{}
	var order []int64
	for _, s := range sites {
		rows, err := srcRows(s.Src, gran, start, end)
		if err != nil {
			return nil, false, err
		}
		for _, r := range rows {
			ts := rowTS(loc, r, gran)
			tr := byTS[ts]
			if tr == nil {
				tr = &aggregate.TrendRow{TS: ts}
				byTS[ts] = tr
				order = append(order, ts)
			}
			tr.PV += int64(r.PV)
			tr.Requests += int64(r.Requests)
			tr.Bytes += int64(r.SentBytes)
			tr.Spider += int64(r.SpiderCount)
			tr.UV += int64(r.UV) // 单站精确;跨站 minute/hour 为整数相加(近似)
		}
	}
	approximate := len(sites) > 1 && gran != "day"
	if len(sites) > 1 && gran == "day" { // 跨站 day:UV 改为逐日 HLL merge(精确)
		for ts, tr := range byTS {
			t := time.Unix(ts, 0).In(loc)
			date := t.Year()*10000 + int(t.Month())*100 + t.Day()
			dst := hyperloglog.New14()
			for _, s := range sites {
				_ = s.Src.MergeUVInto(date, date, dst)
			}
			tr.UV = int64(dst.Estimate())
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]aggregate.TrendRow, 0, len(order))
	for _, ts := range order {
		out = append(out, *byTS[ts])
	}
	return out, approximate, nil
}
