package storage

import (
	"path/filepath"
	"testing"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/aggregate"
)

func sketchOf(vals ...string) []byte {
	s := hyperloglog.New14()
	for _, v := range vals {
		s.Insert([]byte(v))
	}
	b, _ := s.MarshalBinary()
	return b
}

func TestQueryUVRangeMergesDays(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// 20260717: a,b,c ; 20260718: b,c,d → 并集 {a,b,c,d}=4
	st.WriteDailyCounts(20260717, DailyCounts{Requests: 3, PV: 3}, sketchOf("a", "b", "c"), nil, false)
	st.WriteDailyCounts(20260718, DailyCounts{Requests: 3, PV: 3}, sketchOf("b", "c", "d"), nil, false)
	uv, err := st.QueryUVRange(20260717, 20260718)
	if err != nil {
		t.Fatal(err)
	}
	if uv != 4 {
		t.Fatalf("merged uv want 4 got %d", uv)
	}
}

func TestWriteDailyCountsReadback(t *testing.T) {
	st, _ := Open(filepath.Join(t.TempDir(), "stats.db"))
	defer st.Close()
	c := DailyCounts{Requests: 5, PV: 2, SpiderCount: 1, PendingCount: 1, BotCount: 1}
	if c.PV+c.SpiderCount+c.PendingCount+c.BotCount != c.Requests {
		t.Fatal("test fixture identity broken")
	}
	st.WriteDailyCounts(20260717, c, nil, nil, false)
	got, err := st.readDailyForTest(20260717)
	if err != nil {
		t.Fatal(err)
	}
	if got.PV != 2 || got.Requests != 5 || got.SpiderCount != 1 {
		t.Fatalf("daily readback: %+v", got)
	}
}

func TestWriteDailyDegradedSetsFlag(t *testing.T) {
	st, _ := Open(filepath.Join(t.TempDir(), "stats.db"))
	defer st.Close()
	st.WriteDailyCounts(20260717, DailyCounts{Requests: 1}, nil, nil, true)
	if q := st.qualityFlagForTest(20260717); q != 1 {
		t.Fatalf("quality_flag want 1 got %d", q)
	}
}

func TestSumMinutesForHour(t *testing.T) {
	st, _ := Open(filepath.Join(t.TempDir(), "stats.db"))
	defer st.Close()
	st.WriteMinute(aggregate.MinuteRow{Date: 20260717, Hour: 3, Minute: 4, Requests: 10, PV: 8})
	st.WriteMinute(aggregate.MinuteRow{Date: 20260717, Hour: 3, Minute: 5, Requests: 20, PV: 15})
	c, err := st.SumMinutesForHour(20260717, 3)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requests != 30 || c.PV != 23 {
		t.Fatalf("sum hour: %+v", c)
	}
}
