package aggregate

import (
	"context"
	"sync"
	"time"

	"or-monitor/internal/logentry"
)

type MinuteWriter interface {
	WriteMinute(MinuteRow) error
}

const lateWindow = 10 * time.Second

type Aggregator struct {
	loc     *time.Location
	slowMs  int
	writer  MinuteWriter
	mu      sync.Mutex
	buckets map[int64]*Bucket // key = 分钟起始 unix 秒
}

func NewAggregator(loc *time.Location, slowMs int, w MinuteWriter) *Aggregator {
	return &Aggregator{
		loc:     loc,
		slowMs:  slowMs,
		writer:  w,
		buckets: make(map[int64]*Bucket),
	}
}

func minuteStart(tsMillis int64) int64 {
	return (tsMillis / 1000) / 60 * 60
}

func (a *Aggregator) Add(e logentry.Entry) {
	key := minuteStart(e.TSms)
	a.mu.Lock()
	b := a.buckets[key]
	if b == nil {
		b = NewBucket(a.loc, a.slowMs)
		a.buckets[key] = b
	}
	b.Add(e)
	a.mu.Unlock()
}

// Flush 落盘所有起始时间早于 (now - lateWindow) 所在分钟的桶。
func (a *Aggregator) Flush(now time.Time) {
	cutoff := minuteStart(now.Add(-lateWindow).UnixMilli())
	a.mu.Lock()
	var due []int64
	for k := range a.buckets {
		if k < cutoff {
			due = append(due, k)
		}
	}
	snaps := make(map[int64]MinuteRow, len(due))
	for _, k := range due {
		snaps[k] = a.buckets[k].Snapshot(k)
		delete(a.buckets, k)
	}
	a.mu.Unlock()
	for _, r := range snaps {
		_ = a.writer.WriteMinute(r)
	}
}

func (a *Aggregator) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			a.Flush(time.Now().Add(time.Hour)) // 退出前落盘全部
			return
		case <-tick.C:
			a.Flush(time.Now())
		}
	}
}
