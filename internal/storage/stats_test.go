package storage

import (
	"path/filepath"
	"testing"

	"or-monitor/internal/aggregate"
)

func TestWriteAndQueryMinute(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	row := aggregate.MinuteRow{
		Date: 20240102, Hour: 3, Minute: 4,
		Requests: 10, PV: 8, UV: 5, IPCount: 4,
		SentBytes: 100, RecvBytes: 50, AvgTakeMs: 200, SlowCount: 1,
		S2xx: 7, S404: 1, S4xx: 1, S502: 1,
	}
	if err := s.WriteMinute(row); err != nil {
		t.Fatal(err)
	}
	rows, err := s.QueryTrend(20240102, 20240102)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	if rows[0].Requests != 10 || rows[0].UV != 5 || rows[0].S502 != 1 {
		t.Fatalf("bad row: %+v", rows[0])
	}
}

func TestUpsertReplaces(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := aggregate.MinuteRow{Date: 20240102, Hour: 3, Minute: 4, Requests: 1}
	s.WriteMinute(base)
	base.Requests = 99
	s.WriteMinute(base)
	rows, _ := s.QueryTrend(20240102, 20240102)
	if len(rows) != 1 || rows[0].Requests != 99 {
		t.Fatalf("upsert failed: %+v", rows)
	}
}
