package aggregate

import (
	"strings"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/logentry"
)

type MinuteRow struct {
	Date, Hour, Minute int
	Requests, PV       int64
	UV, IPCount        uint64
	SentBytes          int64
	RecvBytes          int64
	AvgTakeMs          int64
	SlowCount          int64
	S2xx, S3xx, S404   int64
	S4xx, S499         int64
	S500, S502, S5xx   int64
}

type Bucket struct {
	loc      *time.Location
	slowMs   int
	requests int64
	pv       int64
	sent     int64
	recv     int64
	takeSum  int64
	slow     int64
	s2, s3   int64
	s404, s4 int64
	s499     int64
	s500     int64
	s502     int64
	s5       int64
	uv       *hyperloglog.Sketch
	ip       *hyperloglog.Sketch
}

func NewBucket(loc *time.Location, slowMs int) *Bucket {
	return &Bucket{
		loc:    loc,
		slowMs: slowMs,
		uv:     hyperloglog.New14(),
		ip:     hyperloglog.New14(),
	}
}

func (b *Bucket) Add(e logentry.Entry) {
	b.requests++
	b.sent += e.SentBytes
	b.recv += e.RecvBytes
	b.takeSum += int64(e.TakeMs)
	if e.TakeMs >= b.slowMs {
		b.slow++
	}
	switch {
	case e.Status >= 200 && e.Status < 300:
		b.s2++
	case e.Status >= 300 && e.Status < 400:
		b.s3++
	case e.Status == 404:
		b.s404++
		b.s4++
	case e.Status == 499:
		b.s499++
		b.s4++
	case e.Status >= 400 && e.Status < 500:
		b.s4++
	case e.Status == 500:
		b.s500++
	case e.Status == 502:
		b.s502++
	case e.Status >= 500 && e.Status < 600:
		b.s5++
	}
	if isHuman(e.UA) {
		b.pv++
	}
	b.uv.Insert([]byte(e.Raddr + "\x00" + e.UA))
	b.ip.Insert([]byte(e.Raddr))
}

func isHuman(ua string) bool {
	if ua == "" {
		return false
	}
	l := strings.ToLower(ua)
	if strings.Contains(l, "bot") || strings.Contains(l, "spider") {
		return false
	}
	return true
}

func (b *Bucket) Snapshot(minuteStartUnix int64) MinuteRow {
	t := time.Unix(minuteStartUnix, 0).In(b.loc)
	avg := int64(0)
	if b.requests > 0 {
		avg = b.takeSum / b.requests
	}
	return MinuteRow{
		Date:      t.Year()*10000 + int(t.Month())*100 + t.Day(),
		Hour:      t.Hour(),
		Minute:    t.Minute(),
		Requests:  b.requests,
		PV:        b.pv,
		UV:        b.uv.Estimate(),
		IPCount:   b.ip.Estimate(),
		SentBytes: b.sent,
		RecvBytes: b.recv,
		AvgTakeMs: avg,
		SlowCount: b.slow,
		S2xx:      b.s2, S3xx: b.s3, S404: b.s404, S4xx: b.s4,
		S499: b.s499, S500: b.s500, S502: b.s502, S5xx: b.s5,
	}
}
