package realtime

import "sync"

type Point struct {
	TS       int64
	Requests int64
	Bytes    int64
}

type bucket struct {
	slot     int64
	requests int64
	bytes    int64
}

type Ring struct {
	bucketSec int64
	n         int
	mu        sync.Mutex
	buckets   []bucket
}

func New(bucketSec, buckets int) *Ring {
	return &Ring{bucketSec: int64(bucketSec), n: buckets, buckets: make([]bucket, buckets)}
}

func (r *Ring) Add(tsUnix, sentBytes int64) {
	slot := tsUnix / r.bucketSec
	idx := int(slot) % r.n
	r.mu.Lock()
	b := &r.buckets[idx]
	if b.slot != slot {
		b.slot = slot
		b.requests = 0
		b.bytes = 0
	}
	b.requests++
	b.bytes += sentBytes
	r.mu.Unlock()
}

func (r *Ring) Snapshot(nowUnix int64) []Point {
	nowSlot := nowUnix / r.bucketSec
	out := make([]Point, r.n)
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 0; i < r.n; i++ {
		slot := nowSlot - int64(r.n-1-i)
		idx := int(slot) % r.n
		if idx < 0 {
			idx += r.n
		}
		b := r.buckets[idx]
		p := Point{TS: slot * r.bucketSec}
		if b.slot == slot {
			p.Requests = b.requests
			p.Bytes = b.bytes
		}
		out[i] = p
	}
	return out
}
