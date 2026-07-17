package spiderverify

import (
	"context"
	"sync"
	"time"

	"or-monitor/internal/rdns"
	"or-monitor/internal/spiderrule"
)

const (
	StateHuman   = 0
	StateReal    = 1
	StateFake    = 2
	StatePending = 3
)

type Cache interface {
	Get(ip string) (spiderID int, ok bool)
	Put(ip string, spiderID int, expireUnix int64)
}

type job struct {
	ip   string
	rule *spiderrule.Rule
}

type Manager struct {
	v        *rdns.Verifier
	cache    Cache
	realTTL  time.Duration
	fakeTTL  time.Duration
	now      func() time.Time
	jobs     chan job
	inflight sync.Map
	cbMu     sync.RWMutex
	cbs      []func(ip string, spiderID int)
	workers  int
}

func New(v *rdns.Verifier, cache Cache, concurrency int, realTTL, fakeTTL time.Duration, now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	return &Manager{
		v: v, cache: cache, realTTL: realTTL, fakeTTL: fakeTTL, now: now,
		jobs: make(chan job, 4096), workers: concurrency,
	}
}

func (m *Manager) OnVerified(cb func(ip string, spiderID int)) {
	m.cbMu.Lock()
	m.cbs = append(m.cbs, cb)
	m.cbMu.Unlock()
}

func (m *Manager) Classify(ip string, rule *spiderrule.Rule) (int, int) {
	if id, ok := m.cache.Get(ip); ok {
		if id == 0 {
			return StateFake, 0
		}
		return StateReal, id
	}
	if _, dup := m.inflight.LoadOrStore(ip, struct{}{}); !dup {
		select {
		case m.jobs <- job{ip: ip, rule: rule}:
		default:
			m.inflight.Delete(ip)
		}
	}
	return StatePending, rule.SpiderID
}

func (m *Manager) Run(ctx context.Context) {
	for i := 0; i < m.workers; i++ {
		go m.worker(ctx)
	}
}

func (m *Manager) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-m.jobs:
			legit := m.v.Verify(j.ip, j.rule.RDNSSuffix)
			var spiderID int
			var ttl time.Duration
			if legit {
				spiderID, ttl = j.rule.SpiderID, m.realTTL
			} else {
				spiderID, ttl = 0, m.fakeTTL
			}
			m.cache.Put(j.ip, spiderID, m.now().Add(ttl).Unix())
			m.inflight.Delete(j.ip)
			m.cbMu.RLock()
			for _, cb := range m.cbs {
				cb(j.ip, spiderID)
			}
			m.cbMu.RUnlock()
		}
	}
}
