package realtime

import (
	"container/list"
	"sync"
)

const (
	secBuckets = 60 // 60×1s
	minBuckets = 10 // 10×1min
)

type SecPoint struct {
	TS        int64 `json:"ts"`
	Requests  int64 `json:"requests"`
	QPS       int64 `json:"qps"`
	AvgTakeMs int64 `json:"avg_take_ms"`
	UpBytes   int64 `json:"up_bytes"`
	DownBytes int64 `json:"down_bytes"`
}
type MinutePoint struct {
	TS    int64 `json:"ts"`
	Users int64 `json:"users"`
}
type Active10m struct {
	Minutes []MinutePoint `json:"minutes"`
	Total   int64         `json:"total"`
}
type View struct {
	Seconds   []SecPoint `json:"seconds"`
	Active10m Active10m  `json:"active_10m"`
}

type secBucket struct {
	slot                        int64
	requests, sumTake, up, down int64
}
type minBucket struct {
	slot  int64
	users map[string]struct{}
}
type siteRing struct {
	secs [secBuckets]secBucket
	mins [minBuckets]minBucket
}

func newSiteRing() *siteRing {
	sr := &siteRing{}
	for i := range sr.mins {
		sr.mins[i].users = map[string]struct{}{}
	}
	return sr
}

func (sr *siteRing) add(tsUnix int64, takeMs int, up, down int64, sess string) {
	sb := &sr.secs[int(((tsUnix%secBuckets)+secBuckets)%secBuckets)]
	if sb.slot != tsUnix {
		*sb = secBucket{slot: tsUnix}
	}
	sb.requests++
	sb.sumTake += int64(takeMs)
	sb.up += up
	sb.down += down

	mslot := tsUnix / 60
	mb := &sr.mins[int(((mslot%minBuckets)+minBuckets)%minBuckets)]
	if mb.slot != mslot {
		mb.slot = mslot
		mb.users = map[string]struct{}{}
	}
	if sess != "" {
		mb.users[sess] = struct{}{}
	}
}

type entry struct {
	site int64
	ring *siteRing
}

type Manager struct {
	mu       sync.Mutex
	maxSites int
	sites    map[int64]*list.Element // Value=*entry
	lru      *list.List
}

func NewManager(maxSites int) *Manager {
	if maxSites <= 0 {
		maxSites = 256
	}
	return &Manager{maxSites: maxSites, sites: map[int64]*list.Element{}, lru: list.New()}
}

func (m *Manager) Add(site, tsUnix int64, takeMs int, up, down int64, sess string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	el := m.sites[site]
	if el == nil {
		if m.lru.Len() >= m.maxSites {
			if old := m.lru.Back(); old != nil {
				m.lru.Remove(old)
				delete(m.sites, old.Value.(*entry).site)
			}
		}
		el = m.lru.PushFront(&entry{site: site, ring: newSiteRing()})
		m.sites[site] = el
	} else {
		m.lru.MoveToFront(el)
	}
	el.Value.(*entry).ring.add(tsUnix, takeMs, up, down, sess)
}

func (m *Manager) Snapshot(site, nowUnix int64) View {
	m.mu.Lock()
	defer m.mu.Unlock()
	if site > 0 {
		el := m.sites[site]
		if el == nil {
			return emptyView(nowUnix)
		}
		return m.mergeRings(nowUnix, []*siteRing{el.Value.(*entry).ring})
	}
	rings := make([]*siteRing, 0, len(m.sites))
	for _, el := range m.sites {
		rings = append(rings, el.Value.(*entry).ring)
	}
	return m.mergeRings(nowUnix, rings)
}

// mergeRings 合并任意条 ring(单站即长度 1);avg_take_ms 用 Σsumtake/Σreq 重算。
func (m *Manager) mergeRings(nowUnix int64, rings []*siteRing) View {
	type acc struct{ req, sumTake, up, down int64 }
	secAcc := make([]acc, secBuckets)
	minUsers := make([]map[string]struct{}, minBuckets)
	for i := range minUsers {
		minUsers[i] = map[string]struct{}{}
	}
	union := map[string]struct{}{}
	nowMin := nowUnix / 60
	for _, sr := range rings {
		for i := 0; i < secBuckets; i++ {
			slot := nowUnix - int64(secBuckets-1-i)
			b := sr.secs[int(((slot%secBuckets)+secBuckets)%secBuckets)]
			if b.slot == slot {
				secAcc[i].req += b.requests
				secAcc[i].sumTake += b.sumTake
				secAcc[i].up += b.up
				secAcc[i].down += b.down
			}
		}
		for i := 0; i < minBuckets; i++ {
			slot := nowMin - int64(minBuckets-1-i)
			b := sr.mins[int(((slot%minBuckets)+minBuckets)%minBuckets)]
			if b.slot == slot {
				for k := range b.users {
					minUsers[i][k] = struct{}{}
					union[k] = struct{}{}
				}
			}
		}
	}
	secs := make([]SecPoint, secBuckets)
	for i := 0; i < secBuckets; i++ {
		slot := nowUnix - int64(secBuckets-1-i)
		p := SecPoint{TS: slot, Requests: secAcc[i].req, QPS: secAcc[i].req, UpBytes: secAcc[i].up, DownBytes: secAcc[i].down}
		if secAcc[i].req > 0 {
			p.AvgTakeMs = secAcc[i].sumTake / secAcc[i].req
		}
		secs[i] = p
	}
	mins := make([]MinutePoint, minBuckets)
	for i := 0; i < minBuckets; i++ {
		slot := nowMin - int64(minBuckets-1-i)
		mins[i] = MinutePoint{TS: slot * 60, Users: int64(len(minUsers[i]))}
	}
	return View{Seconds: secs, Active10m: Active10m{Minutes: mins, Total: int64(len(union))}}
}

func emptyView(nowUnix int64) View {
	secs := make([]SecPoint, secBuckets)
	for i := 0; i < secBuckets; i++ {
		secs[i] = SecPoint{TS: nowUnix - int64(secBuckets-1-i)}
	}
	nowMin := nowUnix / 60
	mins := make([]MinutePoint, minBuckets)
	for i := 0; i < minBuckets; i++ {
		mins[i] = MinutePoint{TS: (nowMin - int64(minBuckets-1-i)) * 60}
	}
	return View{Seconds: secs, Active10m: Active10m{Minutes: mins}}
}
