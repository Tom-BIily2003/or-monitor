package summaryquery

import (
	"testing"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/storage"
)

// fakeStore 实现 StatStore:历史日给固定整数 + 两个 uv/ip sketch;当天整数单独给。
type fakeStore struct {
	hist           storage.DailyCounts // DailyCountsRange 返回
	today          storage.DailyCounts // SumMinutesForDay 返回
	histUV, histIP [][]byte            // 历史 daily sketch 序列
}

func (f *fakeStore) DailyCountsRange(_, _ int) (storage.DailyCounts, error) { return f.hist, nil }
func (f *fakeStore) SumMinutesForDay(_ int) (storage.DailyCounts, error)    { return f.today, nil }
func (f *fakeStore) MergeUVInto(_, _ int, dst *hyperloglog.Sketch) error    { return mergeAll(f.histUV, dst) }
func (f *fakeStore) MergeIPInto(_, _ int, dst *hyperloglog.Sketch) error    { return mergeAll(f.histIP, dst) }

func mergeAll(blobs [][]byte, dst *hyperloglog.Sketch) error {
	for _, b := range blobs {
		sk := hyperloglog.New14()
		if sk.UnmarshalBinary(b) == nil {
			_ = dst.Merge(sk)
		}
	}
	return nil
}

// fakeSnap 实现 Snapshot:当天 uv/ip 内存快照。
type fakeSnap struct{ uv, ip []byte }

func (f fakeSnap) TodayUVSketch(int64) []byte { return f.uv }
func (f fakeSnap) TodayIPSketch(int64) []byte { return f.ip }

func mkSketch(items ...string) []byte {
	sk := hyperloglog.New14()
	for _, s := range items {
		sk.Insert([]byte(s))
	}
	b, _ := sk.MarshalBinary()
	return b
}

func TestSiteSummaryTodayFallback(t *testing.T) {
	st := &fakeStore{
		hist:   storage.DailyCounts{PV: 100, Requests: 120, SentBytes: 1000, SpiderCount: 10},
		today:  storage.DailyCounts{PV: 5, Requests: 6, SentBytes: 50, SpiderCount: 1},
		histUV: [][]byte{mkSketch("u1", "u2", "u3")},
		histIP: [][]byte{mkSketch("1.1.1.1", "2.2.2.2")},
	}
	snap := fakeSnap{uv: mkSketch("u3", "u4"), ip: mkSketch("2.2.2.2", "3.3.3.3")}
	// today=20240110 落在 [20240101,20240110] 内 → 叠加当天
	r, err := SiteSummary(1, st, snap, 20240101, 20240110, 20240110)
	if err != nil {
		t.Fatal(err)
	}
	if r.PV != 105 || r.Requests != 126 || r.Bytes != 1050 || r.Spider != 11 {
		t.Fatalf("整数回退错: %+v", r)
	}
	if r.UV != 4 { // u1..u4 去重
		t.Fatalf("uv=%d 期望 4", r.UV)
	}
	if r.IP != 3 { // 1,2,3 去重
		t.Fatalf("ip=%d 期望 3", r.IP)
	}
}

func TestSiteSummaryNoTodayWhenOutOfRange(t *testing.T) {
	st := &fakeStore{
		hist:   storage.DailyCounts{PV: 100},
		today:  storage.DailyCounts{PV: 999}, // 不应被计入
		histUV: [][]byte{mkSketch("u1")},
	}
	// today=20240201 不在 [20240101,20240105] 内
	r, err := SiteSummary(1, st, fakeSnap{uv: mkSketch("zzz")}, 20240101, 20240105, 20240201)
	if err != nil {
		t.Fatal(err)
	}
	if r.PV != 100 || r.UV != 1 {
		t.Fatalf("越界不应叠加当天: %+v", r)
	}
}

func TestCrossSummaryMergesUV(t *testing.T) {
	a := &fakeStore{hist: storage.DailyCounts{PV: 10, Requests: 10}, histUV: [][]byte{mkSketch("x", "y")}, histIP: [][]byte{mkSketch("1.1.1.1")}}
	b := &fakeStore{hist: storage.DailyCounts{PV: 20, Requests: 20}, histUV: [][]byte{mkSketch("y", "z")}, histIP: [][]byte{mkSketch("2.2.2.2")}}
	snap := fakeSnap{} // 无当天
	r, err := CrossSummary([]SiteStore{{ID: 1, Store: a}, {ID: 2, Store: b}}, snap, 20240101, 20240105, 20231231)
	if err != nil {
		t.Fatal(err)
	}
	if r.PV != 30 || r.Requests != 30 {
		t.Fatalf("整数相加错: %+v", r)
	}
	if r.UV != 3 { // x,y,z merge 去重
		t.Fatalf("uv=%d 期望 3(禁止整数相加=4)", r.UV)
	}
	if r.IP != 2 {
		t.Fatalf("ip=%d 期望 2", r.IP)
	}
}
