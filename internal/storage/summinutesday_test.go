package storage

import (
	"path/filepath"
	"testing"

	"or-monitor/internal/aggregate"
)

func TestSumMinutesForDay(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.WriteMinute(aggregate.MinuteRow{Date: 20240103, Hour: 1, Minute: 1, Requests: 5, PV: 4, SentBytes: 100, SpiderCount: 1})
	s.WriteMinute(aggregate.MinuteRow{Date: 20240103, Hour: 2, Minute: 2, Requests: 7, PV: 6, SentBytes: 200, SpiderCount: 2})
	c, err := s.SumMinutesForDay(20240103)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requests != 12 || c.PV != 10 || c.SentBytes != 300 || c.SpiderCount != 3 {
		t.Fatalf("bad sum: %+v", c)
	}
}
