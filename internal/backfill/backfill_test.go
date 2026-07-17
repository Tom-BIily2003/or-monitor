package backfill

import "testing"

type fakeTarget struct {
	got  map[string]int
	day0 int64
}

func (f *fakeTarget) BackfillSpider(m map[string]int, day0, _ int64) (int64, error) {
	f.got = map[string]int{}
	for k, v := range m {
		f.got[k] = v
	}
	f.day0 = day0
	return int64(len(m)), nil
}

func TestBatcherAccumulatesAndFlushesOnce(t *testing.T) {
	b := New()
	b.Record("66.249.66.1", 2)
	b.Record("1.2.3.4", 0)
	tgt := &fakeTarget{}
	b.Flush([]MonthTarget{tgt}, 1000, 2000)
	if len(tgt.got) != 2 || tgt.got["66.249.66.1"] != 2 || tgt.got["1.2.3.4"] != 0 {
		t.Fatalf("batch not applied correctly: %+v", tgt.got)
	}
	tgt2 := &fakeTarget{}
	b.Flush([]MonthTarget{tgt2}, 1000, 2000)
	if len(tgt2.got) != 0 {
		t.Fatalf("batch should be empty after flush: %+v", tgt2.got)
	}
}
