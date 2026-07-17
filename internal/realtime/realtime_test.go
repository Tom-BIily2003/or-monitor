package realtime

import "testing"

func TestRingAddAndSnapshot(t *testing.T) {
	r := New(5, 12)
	now := int64(1000000000)
	r.Add(now, 100)
	r.Add(now+1, 200)
	r.Add(now+6, 50)
	pts := r.Snapshot(now + 6)
	if len(pts) != 12 {
		t.Fatalf("want 12 points got %d", len(pts))
	}
	var totReq, totBytes int64
	for _, p := range pts {
		totReq += p.Requests
		totBytes += p.Bytes
	}
	if totReq != 3 || totBytes != 350 {
		t.Fatalf("totals req=%d bytes=%d", totReq, totBytes)
	}
}

func TestRingExpiresOldBuckets(t *testing.T) {
	r := New(5, 12)
	now := int64(1000000000)
	r.Add(now, 100)
	pts := r.Snapshot(now + 120)
	var tot int64
	for _, p := range pts {
		tot += p.Requests
	}
	if tot != 0 {
		t.Fatalf("expired buckets should be zero, got %d", tot)
	}
}
