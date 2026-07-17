package backfill

import "sync"

type MonthTarget interface {
	BackfillSpider(m map[string]int, day0, day1 int64) (int64, error)
}

type Batcher struct {
	mu    sync.Mutex
	batch map[string]int
}

func New() *Batcher { return &Batcher{batch: make(map[string]int)} }

// Record 供 spiderverify.OnVerified 调用；spiderID>0 真蜘蛛，0 伪蜘蛛。
func (b *Batcher) Record(ip string, spiderID int) {
	b.mu.Lock()
	b.batch[ip] = spiderID
	b.mu.Unlock()
}

// Flush 把累计批一次性应用到各活跃月库，然后清空。
func (b *Batcher) Flush(targets []MonthTarget, day0, day1 int64) {
	b.mu.Lock()
	if len(b.batch) == 0 {
		b.mu.Unlock()
		return
	}
	cur := b.batch
	b.batch = make(map[string]int)
	b.mu.Unlock()
	for _, t := range targets {
		_, _ = t.BackfillSpider(cur, day0, day1)
	}
}
