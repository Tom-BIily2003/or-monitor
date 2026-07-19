package aggregate

import (
	"context"
	"sync"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/enrich"
	"or-monitor/internal/spiderverify"
	"or-monitor/internal/uaparse"
)

type shardKey struct {
	site   int64
	minute int64
}

type siteAgg struct {
	dayDate     int
	daySketch   *hyperloglog.Sketch
	dayIPSketch *hyperloglog.Sketch
	hourDate    int
	hour        int
	hourSketch  *hyperloglog.Sketch
}

type Sharded struct {
	loc     *time.Location
	slowMs  int
	resolve func(int64) (MinuteWriter, error)
	mu      sync.Mutex
	buckets map[shardKey]*Bucket
	sites   map[int64]*siteAgg
	onHour  func(int64, int, int, uint64)
	onDay   func(int64, int, []byte, []byte)
}

func NewAggregatorSharded(loc *time.Location, slowMs int, resolve func(int64) (MinuteWriter, error)) *Sharded {
	return &Sharded{
		loc: loc, slowMs: slowMs, resolve: resolve,
		buckets: make(map[shardKey]*Bucket),
		sites:   make(map[int64]*siteAgg),
	}
}

func (s *Sharded) OnHour(cb func(int64, int, int, uint64))   { s.onHour = cb }
func (s *Sharded) OnDay(cb func(int64, int, []byte, []byte)) { s.onDay = cb }

func dateOf(t time.Time) int { return t.Year()*10000 + int(t.Month())*100 + t.Day() }

func (s *Sharded) AddRecord(r enrich.Record) {
	mk := shardKey{site: r.SiteID, minute: minuteStart(r.TSms)}
	t := time.UnixMilli(r.TSms).In(s.loc)
	s.mu.Lock()
	b := s.buckets[mk]
	if b == nil {
		b = NewBucket(s.loc, s.slowMs)
		s.buckets[mk] = b
	}
	b.AddRecord(r)
	if r.SpiderState == spiderverify.StateHuman && r.Device != uaparse.DeviceBot {
		sa := s.sites[r.SiteID]
		if sa == nil {
			sa = &siteAgg{daySketch: hyperloglog.New14(), dayIPSketch: hyperloglog.New14(), hourSketch: hyperloglog.New14()}
			s.sites[r.SiteID] = sa
		}
		if sa.dayDate == 0 {
			sa.dayDate = dateOf(t)
		}
		if sa.hourDate == 0 {
			sa.hourDate, sa.hour = dateOf(t), t.Hour()
		}
		key := []byte(r.VisitorKey())
		sa.daySketch.Insert(key)
		sa.dayIPSketch.Insert([]byte(r.RealIP))
		sa.hourSketch.Insert(key)
	}
	s.mu.Unlock()
}

func (s *Sharded) Flush(now time.Time) {
	cutoff := minuteStart(now.Add(-lateWindow).UnixMilli())
	nowT := now.In(s.loc)
	nowDate, nowHour := dateOf(nowT), nowT.Hour()

	s.mu.Lock()
	type due struct {
		site int64
		row  MinuteRow
	}
	var flush []due
	for k, b := range s.buckets {
		if k.minute < cutoff {
			flush = append(flush, due{site: k.site, row: b.Snapshot(k.minute)})
			delete(s.buckets, k)
		}
	}
	type hourEv struct {
		site       int64
		date, hour int
		uv         uint64
	}
	type dayEv struct {
		site int64
		date int
		uv   []byte
		ip   []byte
	}
	var hours []hourEv
	var days []dayEv
	for site, sa := range s.sites {
		if sa.hourDate != 0 && (sa.hourDate < nowDate || (sa.hourDate == nowDate && sa.hour < nowHour)) {
			hours = append(hours, hourEv{site: site, date: sa.hourDate, hour: sa.hour, uv: sa.hourSketch.Estimate()})
			sa.hourSketch = hyperloglog.New14()
			sa.hourDate, sa.hour = 0, 0
		}
		if sa.dayDate != 0 && sa.dayDate < nowDate {
			ub, _ := sa.daySketch.MarshalBinary()
			ib, _ := sa.dayIPSketch.MarshalBinary()
			days = append(days, dayEv{site: site, date: sa.dayDate, uv: ub, ip: ib})
			sa.daySketch = hyperloglog.New14()
			sa.dayIPSketch = hyperloglog.New14()
			sa.dayDate = 0
		}
	}
	s.mu.Unlock()

	for _, d := range flush {
		if w, err := s.resolve(d.site); err == nil && w != nil {
			_ = w.WriteMinute(d.row)
		}
	}
	if s.onHour != nil {
		for _, h := range hours {
			s.onHour(h.site, h.date, h.hour, h.uv)
		}
	}
	if s.onDay != nil {
		for _, d := range days {
			s.onDay(d.site, d.date, d.uv, d.ip)
		}
	}
}

func (s *Sharded) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			s.Flush(time.Now().Add(48 * time.Hour))
			return
		case <-tick.C:
			s.Flush(time.Now())
		}
	}
}

// TodayUVSketch 返回该站当天 UV sketch 的独立字节副本(MarshalBinary),无数据返回 nil。
func (s *Sharded) TodayUVSketch(site int64) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	sa := s.sites[site]
	if sa == nil || sa.daySketch == nil {
		return nil
	}
	b, err := sa.daySketch.MarshalBinary()
	if err != nil {
		return nil
	}
	return b
}

// TodayIPSketch 返回该站当天 IP sketch 的独立字节副本,无数据返回 nil。
func (s *Sharded) TodayIPSketch(site int64) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	sa := s.sites[site]
	if sa == nil || sa.dayIPSketch == nil {
		return nil
	}
	b, err := sa.dayIPSketch.MarshalBinary()
	if err != nil {
		return nil
	}
	return b
}
