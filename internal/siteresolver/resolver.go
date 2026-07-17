package siteresolver

import (
	"context"
	"sync"
	"time"

	"or-monitor/internal/hostnorm"
	"or-monitor/internal/metadb"
)

type Store interface {
	UpsertSeen(host string, add int64) (int64, int, int64, error)
	AllSites() ([]metadb.SiteRec, error)
}

type cached struct {
	siteID  int64
	status  int
	aliasOf int64
}

type Resolver struct {
	store    Store
	interval time.Duration
	mu       sync.Mutex
	cache    map[string]cached
	pending  map[string]int64
}

func New(store Store, interval time.Duration) *Resolver {
	return &Resolver{
		store: store, interval: interval,
		cache:   make(map[string]cached),
		pending: make(map[string]int64),
	}
}

// Load 预载已存在站点到缓存（启动 + 周期刷新，拾取 UI 升级）。
func (r *Resolver) Load() {
	sites, err := r.store.AllSites()
	if err != nil {
		return
	}
	r.mu.Lock()
	for _, s := range sites {
		r.cache[s.Host] = cached{siteID: s.ID, status: s.Status, aliasOf: s.AliasOf}
	}
	r.mu.Unlock()
}

// Resolve 永不阻塞 DB：命中缓存→路由；未命中→记增量待异步登记，返回 (0,true)。
func (r *Resolver) Resolve(rawHost string) (int64, bool) {
	host, ok := hostnorm.Normalize(rawHost)
	if !ok {
		return 0, true
	}
	r.mu.Lock()
	c, known := r.cache[host]
	r.pending[host]++
	r.mu.Unlock()
	if known {
		return route(c)
	}
	return 0, true
}

func route(c cached) (int64, bool) {
	switch c.status {
	case 2:
		return 0, false
	case 1:
		if c.aliasOf != 0 {
			return c.aliasOf, true
		}
		return c.siteID, true
	default:
		return 0, true
	}
}

func (r *Resolver) Flush() {
	r.mu.Lock()
	batch := r.pending
	r.pending = make(map[string]int64)
	r.mu.Unlock()
	for host, add := range batch {
		id, status, aliasOf, err := r.store.UpsertSeen(host, add)
		if err != nil {
			continue
		}
		r.mu.Lock()
		r.cache[host] = cached{siteID: id, status: status, aliasOf: aliasOf}
		r.mu.Unlock()
	}
}

func (r *Resolver) Run(ctx context.Context) {
	tick := time.NewTicker(r.interval)
	defer tick.Stop()
	reload := time.NewTicker(r.interval * 5)
	defer reload.Stop()
	for {
		select {
		case <-ctx.Done():
			r.Flush()
			return
		case <-tick.C:
			r.Flush()
		case <-reload.C:
			r.Load()
		}
	}
}
