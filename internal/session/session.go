package session

import (
	"sync"
	"time"
)

type entry struct {
	id     int64
	lastTs int64
}

type Tracker struct {
	timeout   int64 // 秒
	maxActive int
	mu        sync.Mutex
	active    map[string]*entry
	nextID    int64
}

func New(timeout time.Duration, maxActive int) *Tracker {
	return &Tracker{
		timeout:   int64(timeout.Seconds()),
		maxActive: maxActive,
		active:    make(map[string]*entry),
	}
}

func (t *Tracker) Touch(fingerprint string, tsUnix int64) (int64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if e, ok := t.active[fingerprint]; ok {
		if tsUnix-e.lastTs <= t.timeout {
			e.lastTs = tsUnix
			return e.id, false
		}
		t.nextID++
		e.id = t.nextID
		e.lastTs = tsUnix
		return e.id, true
	}

	if len(t.active) >= t.maxActive {
		t.evictOldest()
	}
	t.nextID++
	t.active[fingerprint] = &entry{id: t.nextID, lastTs: tsUnix}
	return t.nextID, true
}

func (t *Tracker) evictOldest() {
	var oldestKey string
	var oldestTs int64 = 1<<63 - 1
	for k, e := range t.active {
		if e.lastTs < oldestTs {
			oldestTs = e.lastTs
			oldestKey = k
		}
	}
	if oldestKey != "" {
		delete(t.active, oldestKey)
	}
}
