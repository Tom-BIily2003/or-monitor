package realtime

import "testing"

func TestManagerPerSiteSeconds(t *testing.T) {
	m := NewManager(8)
	now := int64(1_700_000_000)
	// 同一秒 site=1 两条:take 10/30 → avg 20;up 5+7;down 100+200
	m.Add(1, now, 10, 5, 100, "s1")
	m.Add(1, now, 30, 7, 200, "s2")
	m.Add(2, now, 50, 0, 9, "sx") // 另一站,不应串
	v := m.Snapshot(1, now)
	if len(v.Seconds) != 60 {
		t.Fatalf("秒桶数=%d 期望 60", len(v.Seconds))
	}
	last := v.Seconds[len(v.Seconds)-1] // 最新一秒 = now
	if last.TS != now || last.Requests != 2 || last.QPS != 2 {
		t.Fatalf("最新秒错: %+v", last)
	}
	if last.AvgTakeMs != 20 || last.UpBytes != 12 || last.DownBytes != 300 {
		t.Fatalf("秒级聚合错: %+v", last)
	}
}

func TestManagerActive10mDedup(t *testing.T) {
	m := NewManager(8)
	now := int64(1_700_000_000)
	// 同一会话 s1 在两个不同分钟出现 → 并集只算 1;s2 出现 1 次
	m.Add(1, now-120, 5, 0, 0, "s1") // 2 分钟前
	m.Add(1, now, 5, 0, 0, "s1")     // 现在
	m.Add(1, now, 5, 0, 0, "s2")
	v := m.Snapshot(1, now)
	if len(v.Active10m.Minutes) != 10 {
		t.Fatalf("分钟桶数=%d 期望 10", len(v.Active10m.Minutes))
	}
	if v.Active10m.Total != 2 { // s1,s2 并集去重
		t.Fatalf("活跃合计=%d 期望 2", v.Active10m.Total)
	}
}

func TestManagerAllMergeRecomputesAvg(t *testing.T) {
	m := NewManager(8)
	now := int64(1_700_000_000)
	m.Add(1, now, 10, 1, 10, "a") // site1:1 req,take10
	m.Add(2, now, 30, 2, 20, "b") // site2:1 req,take30
	v := m.Snapshot(0, now)       // all
	last := v.Seconds[len(v.Seconds)-1]
	if last.Requests != 2 || last.UpBytes != 3 || last.DownBytes != 30 {
		t.Fatalf("all 秒级相加错: %+v", last)
	}
	if last.AvgTakeMs != 20 { // (10+30)/2,不是 (10+30)/1 也不是均值的均值
		t.Fatalf("all avg 应重算=20, got %d", last.AvgTakeMs)
	}
	if v.Active10m.Total != 2 {
		t.Fatalf("all 活跃并集=%d 期望 2", v.Active10m.Total)
	}
}

func TestManagerLRUEvicts(t *testing.T) {
	m := NewManager(2)
	now := int64(1_700_000_000)
	m.Add(1, now, 1, 0, 0, "a")
	m.Add(2, now, 1, 0, 0, "b")
	m.Add(3, now, 1, 0, 0, "c") // 触发淘汰最久未写的 site1
	if v := m.Snapshot(1, now); v.Seconds[len(v.Seconds)-1].Requests != 0 {
		t.Fatal("site1 应已被淘汰(空)")
	}
	if v := m.Snapshot(3, now); v.Seconds[len(v.Seconds)-1].Requests != 1 {
		t.Fatal("site3 应在")
	}
}
