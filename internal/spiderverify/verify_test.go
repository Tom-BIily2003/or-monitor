package spiderverify

import (
	"context"
	"sync"
	"testing"
	"time"

	"or-monitor/internal/rdns"
	"or-monitor/internal/spiderrule"
)

type memCache struct {
	mu sync.Mutex
	m  map[string]int
}

func (c *memCache) Get(ip string) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[ip]
	return v, ok
}
func (c *memCache) Put(ip string, id int, _ int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[ip] = id
}

type fakeRes struct{ ok bool }

func (f fakeRes) LookupAddr(_ context.Context, ip string) ([]string, error) {
	if f.ok {
		return []string{"x.googlebot.com."}, nil
	}
	return nil, context.DeadlineExceeded
}
func (f fakeRes) LookupHost(_ context.Context, h string) ([]string, error) {
	return []string{"66.249.66.1"}, nil
}

func TestClassifyCacheMissThenVerify(t *testing.T) {
	cache := &memCache{m: map[string]int{}}
	v := rdns.New(fakeRes{ok: true}, time.Second)
	now := func() time.Time { return time.Unix(1000, 0) }
	m := New(v, cache, 2, time.Hour, time.Hour, now)

	var mu sync.Mutex
	verified := map[string]int{}
	m.OnVerified(func(ip string, id int) {
		mu.Lock()
		verified[ip] = id
		mu.Unlock()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Run(ctx)

	rule := &spiderrule.Rule{Name: "google", SpiderID: 2, RDNSSuffix: []string{".googlebot.com"}}
	st, id := m.Classify("66.249.66.1", rule)
	if st != StatePending || id != 2 {
		t.Fatalf("first classify want pending/2 got %d/%d", st, id)
	}
	deadline := time.After(2 * time.Second)
	for {
		mu.Lock()
		_, done := verified["66.249.66.1"]
		mu.Unlock()
		if done {
			break
		}
		select {
		case <-deadline:
			t.Fatal("verify did not complete")
		case <-time.After(10 * time.Millisecond):
		}
	}
	st2, id2 := m.Classify("66.249.66.1", rule)
	if st2 != StateReal || id2 != 2 {
		t.Fatalf("second classify want real/2 got %d/%d", st2, id2)
	}
}

func TestClassifyFakeCached(t *testing.T) {
	cache := &memCache{m: map[string]int{"1.2.3.4": 0}}
	m := New(rdns.New(fakeRes{}, time.Second), cache, 1, time.Hour, time.Hour, func() time.Time { return time.Unix(1000, 0) })
	st, _ := m.Classify("1.2.3.4", &spiderrule.Rule{SpiderID: 2})
	if st != StateFake {
		t.Fatalf("cached 0 must be fake, got %d", st)
	}
}
