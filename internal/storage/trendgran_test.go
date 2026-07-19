package storage

import (
	"path/filepath"
	"testing"
)

func TestQueryHourlyAndDailyRange(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// hourly:WriteHourly(date,hour,counts,uv)
	s.WriteHourly(20240104, 5, DailyCounts{Requests: 9, PV: 7, SentBytes: 500, SpiderCount: 2}, 6)
	hr, err := s.QueryHourlyRange(20240104, 20240104)
	if err != nil {
		t.Fatal(err)
	}
	if len(hr) != 1 || hr[0].Hour != 5 || hr[0].Requests != 9 || hr[0].UV != 6 || hr[0].SentBytes != 500 {
		t.Fatalf("hourly bad: %+v", hr)
	}

	// daily:WriteDailyCounts(date,counts,uvHLL,ipHLL,degraded)——uv 整数由 counts 无法带,需 daily_stats 的 uv 列
	// daily_stats 的整数 uv 列由 WriteDailyCounts 写入(现有实现把 counts + uv 估计写入);此处校验 requests/sent。
	s.WriteDailyCounts(20240104, DailyCounts{Requests: 20, PV: 15, SentBytes: 900, SpiderCount: 3}, nil, nil, false)
	dr, err := s.QueryDailyRange(20240104, 20240104)
	if err != nil {
		t.Fatal(err)
	}
	if len(dr) != 1 || dr[0].Requests != 20 || dr[0].SentBytes != 900 || dr[0].SpiderCount != 3 {
		t.Fatalf("daily bad: %+v", dr)
	}
}
