package storage

import (
	"path/filepath"
	"testing"

	"github.com/axiomhq/hyperloglog"
)

func TestWriteAndQueryIPRange(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 第一天：3 个不同 IP
	sk1 := hyperloglog.New14()
	for _, ip := range []string{"1.1.1.1", "2.2.2.2", "3.3.3.3"} {
		sk1.Insert([]byte(ip))
	}
	b1, _ := sk1.MarshalBinary()
	if err := s.WriteDailyCounts(20240101, DailyCounts{Requests: 3}, nil, b1, false); err != nil {
		t.Fatal(err)
	}
	// 第二天：2.2.2.2 重复 + 一个新 IP
	sk2 := hyperloglog.New14()
	for _, ip := range []string{"2.2.2.2", "4.4.4.4"} {
		sk2.Insert([]byte(ip))
	}
	b2, _ := sk2.MarshalBinary()
	if err := s.WriteDailyCounts(20240102, DailyCounts{Requests: 2}, nil, b2, false); err != nil {
		t.Fatal(err)
	}

	got, err := s.QueryIPRange(20240101, 20240102)
	if err != nil {
		t.Fatal(err)
	}
	if got != 4 { // 去重后应为 4（1,2,3,4），而非 3+2=5
		t.Fatalf("QueryIPRange=%d, 期望 4", got)
	}
}
