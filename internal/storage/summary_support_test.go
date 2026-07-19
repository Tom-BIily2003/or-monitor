package storage

import (
	"path/filepath"
	"testing"

	"github.com/axiomhq/hyperloglog"
)

func TestSummarySupport(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	uvA := hyperloglog.New14()
	uvA.Insert([]byte("u1"))
	uvA.Insert([]byte("u2"))
	ba, _ := uvA.MarshalBinary()
	ipA := hyperloglog.New14()
	ipA.Insert([]byte("1.1.1.1"))
	ia, _ := ipA.MarshalBinary()
	s.WriteDailyCounts(20240201, DailyCounts{Requests: 10, PV: 8, SentBytes: 111, SpiderCount: 2}, ba, ia, false)
	s.WriteDailyCounts(20240202, DailyCounts{Requests: 5, PV: 4, SentBytes: 222, SpiderCount: 1}, nil, nil, false)

	c, err := s.DailyCountsRange(20240201, 20240202)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requests != 15 || c.PV != 12 || c.SentBytes != 333 || c.SpiderCount != 3 {
		t.Fatalf("range sum bad: %+v", c)
	}

	dstUV := hyperloglog.New14()
	if err := s.MergeUVInto(20240201, 20240202, dstUV); err != nil {
		t.Fatal(err)
	}
	if dstUV.Estimate() != 2 {
		t.Fatalf("uv merge=%d, 期望 2", dstUV.Estimate())
	}
	dstIP := hyperloglog.New14()
	if err := s.MergeIPInto(20240201, 20240202, dstIP); err != nil {
		t.Fatal(err)
	}
	if dstIP.Estimate() != 1 {
		t.Fatalf("ip merge=%d, 期望 1", dstIP.Estimate())
	}
}
