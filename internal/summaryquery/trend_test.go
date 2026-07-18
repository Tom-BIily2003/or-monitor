package summaryquery

import (
	"testing"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/aggregate"
)

// fakeTrendSrc 按 granularity 分别返回预置行;day 的 uv 精确 merge 用 dailyUV(按 date)。
type fakeTrendSrc struct {
	minute, hourly, daily []aggregate.MinuteRow
	dailyUV               map[int][][]byte // date → sketch 序列
}

func (f *fakeTrendSrc) QueryTrend(_, _ int) ([]aggregate.MinuteRow, error)       { return f.minute, nil }
func (f *fakeTrendSrc) QueryHourlyRange(_, _ int) ([]aggregate.MinuteRow, error) { return f.hourly, nil }
func (f *fakeTrendSrc) QueryDailyRange(_, _ int) ([]aggregate.MinuteRow, error)  { return f.daily, nil }
func (f *fakeTrendSrc) MergeUVInto(start, _ int, dst *hyperloglog.Sketch) error {
	for _, b := range f.dailyUV[start] { // 测试里 start==end==date
		sk := hyperloglog.New14()
		if sk.UnmarshalBinary(b) == nil {
			_ = dst.Merge(sk)
		}
	}
	return nil
}

func TestTrendSingleSiteMinuteTS(t *testing.T) {
	src := &fakeTrendSrc{minute: []aggregate.MinuteRow{
		{Date: 20240103, Hour: 1, Minute: 5, PV: 3, Requests: 4, SentBytes: 40, UV: 2},
		{Date: 20240103, Hour: 1, Minute: 6, PV: 1, Requests: 1, SentBytes: 10, UV: 1},
	}}
	rows, approx, err := TrendSeries(time.UTC, []TrendSite{{ID: 1, Src: src}}, "minute", 20240103, 20240103)
	if err != nil {
		t.Fatal(err)
	}
	if approx {
		t.Fatal("单站不应 approximate")
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	wantTS := time.Date(2024, 1, 3, 1, 5, 0, 0, time.UTC).Unix()
	if rows[0].TS != wantTS || rows[0].PV != 3 || rows[0].Bytes != 40 || rows[0].UV != 2 {
		t.Fatalf("第一桶错: %+v", rows[0])
	}
}

func TestTrendCrossSiteMinuteApproximate(t *testing.T) {
	a := &fakeTrendSrc{minute: []aggregate.MinuteRow{{Date: 20240103, Hour: 1, Minute: 5, PV: 3, UV: 2}}}
	b := &fakeTrendSrc{minute: []aggregate.MinuteRow{{Date: 20240103, Hour: 1, Minute: 5, PV: 4, UV: 3}}}
	rows, approx, err := TrendSeries(time.UTC, []TrendSite{{ID: 1, Src: a}, {ID: 2, Src: b}}, "minute", 20240103, 20240103)
	if err != nil {
		t.Fatal(err)
	}
	if !approx {
		t.Fatal("跨站 minute 应 approximate=true")
	}
	if len(rows) != 1 || rows[0].PV != 7 || rows[0].UV != 5 { // uv 整数相加=5(近似)
		t.Fatalf("跨站桶累加错: %+v", rows)
	}
}

func TestTrendCrossSiteDayPreciseUV(t *testing.T) {
	date := 20240103
	a := &fakeTrendSrc{
		daily:   []aggregate.MinuteRow{{Date: date, PV: 10, UV: 2}},
		dailyUV: map[int][][]byte{date: {mkSketch("x", "y")}},
	}
	b := &fakeTrendSrc{
		daily:   []aggregate.MinuteRow{{Date: date, PV: 20, UV: 2}},
		dailyUV: map[int][][]byte{date: {mkSketch("y", "z")}},
	}
	rows, approx, err := TrendSeries(time.UTC, []TrendSite{{ID: 1, Src: a}, {ID: 2, Src: b}}, "day", date, date)
	if err != nil {
		t.Fatal(err)
	}
	if approx {
		t.Fatal("day 颗粒度不应 approximate")
	}
	if len(rows) != 1 || rows[0].PV != 30 {
		t.Fatalf("day 整数累加错: %+v", rows)
	}
	if rows[0].UV != 3 { // x,y,z merge 去重(而非 2+2=4)
		t.Fatalf("day all-uv 应精确=3, got %d", rows[0].UV)
	}
	wantTS := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC).Unix()
	if rows[0].TS != wantTS {
		t.Fatalf("day TS 错: %d 期望 %d", rows[0].TS, wantTS)
	}
}
