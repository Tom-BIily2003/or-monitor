package aggregate

import (
	"strings"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/enrich"
	"or-monitor/internal/logentry"
	"or-monitor/internal/spiderverify"
	"or-monitor/internal/uaparse"
)

type MinuteRow struct {
	Date         int    `json:"date"`
	Hour         int    `json:"hour"`
	Minute       int    `json:"minute"`
	Requests     int64  `json:"requests"`
	PV           int64  `json:"pv"`
	SpiderCount  int64  `json:"spider_count"`
	PendingCount int64  `json:"pending_count"`
	BotCount     int64  `json:"bot_count"`
	UV           uint64 `json:"uv"`
	IPCount      uint64 `json:"ip_count"`
	SentBytes    int64  `json:"sent_bytes"`
	RecvBytes    int64  `json:"recv_bytes"`
	AvgTakeMs    int64  `json:"avg_take_ms"`
	SlowCount    int64  `json:"slow_count"`
	S2xx         int64  `json:"s2xx"`
	S3xx         int64  `json:"s3xx"`
	S404         int64  `json:"s404"`
	S4xx         int64  `json:"s4xx"`
	S499         int64  `json:"s499"`
	S500         int64  `json:"s500"`
	S502         int64  `json:"s502"`
	S5xx         int64  `json:"s5xx"`
}

type Bucket struct {
	loc        *time.Location
	slowMs     int
	requests   int64
	pv         int64
	spiderCnt  int64
	pendingCnt int64
	botCnt     int64
	sent       int64
	recv       int64
	takeSum    int64
	slow       int64
	s2, s3     int64
	s404, s4   int64
	s499       int64
	s500       int64
	s502       int64
	s5         int64
	uv         *hyperloglog.Sketch
	ip         *hyperloglog.Sketch
}

func NewBucket(loc *time.Location, slowMs int) *Bucket {
	return &Bucket{
		loc:    loc,
		slowMs: slowMs,
		uv:     hyperloglog.New14(),
		ip:     hyperloglog.New14(),
	}
}

func (b *Bucket) addStatus(status int) {
	switch {
	case status >= 200 && status < 300:
		b.s2++
	case status >= 300 && status < 400:
		b.s3++
	case status == 404:
		b.s404++
		b.s4++
	case status == 499:
		b.s499++
		b.s4++
	case status >= 400 && status < 500:
		b.s4++
	case status == 500:
		b.s500++
	case status == 502:
		b.s502++
	case status >= 500 && status < 600:
		b.s5++
	}
}

// Add 是 Plan 1 的按 logentry.Entry 近似聚合（pv 用 UA 判定），保留兼容。
func (b *Bucket) Add(e logentry.Entry) {
	b.requests++
	b.sent += e.SentBytes
	b.recv += e.RecvBytes
	b.takeSum += int64(e.TakeMs)
	if e.TakeMs >= b.slowMs {
		b.slow++
	}
	b.addStatus(e.Status)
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

// AddRecord 按富化后的精确口径聚合（四路互斥；HLL 仅喂 human）。
func (b *Bucket) AddRecord(r enrich.Record) {
	b.requests++
	b.sent += r.SentBytes
	b.recv += r.RecvBytes
	b.takeSum += int64(r.TakeMs)
	if r.TakeMs >= b.slowMs {
		b.slow++
	}
	b.addStatus(r.Status)
	switch {
	case r.SpiderState == spiderverify.StateReal:
		b.spiderCnt++
	case r.SpiderState == spiderverify.StatePending:
		b.pendingCnt++
	case r.Device == uaparse.DeviceBot:
		b.botCnt++
	default:
		b.pv++
		b.uv.Insert([]byte(r.VisitorKey()))
		b.ip.Insert([]byte(r.RealIP))
	}
}

// VisitorSketch 返回访客 HLL（供聚合器并入小时/天 sketch）。
func (b *Bucket) VisitorSketch() *hyperloglog.Sketch { return b.uv }

// UVSketchBytes 序列化访客 sketch。
func (b *Bucket) UVSketchBytes() []byte {
	data, err := b.uv.MarshalBinary()
	if err != nil {
		return nil
	}
	return data
}

func (b *Bucket) Snapshot(minuteStartUnix int64) MinuteRow {
	t := time.Unix(minuteStartUnix, 0).In(b.loc)
	avg := int64(0)
	if b.requests > 0 {
		avg = b.takeSum / b.requests
	}
	return MinuteRow{
		Date:         t.Year()*10000 + int(t.Month())*100 + t.Day(),
		Hour:         t.Hour(),
		Minute:       t.Minute(),
		Requests:     b.requests,
		PV:           b.pv,
		SpiderCount:  b.spiderCnt,
		PendingCount: b.pendingCnt,
		BotCount:     b.botCnt,
		UV:           b.uv.Estimate(),
		IPCount:      b.ip.Estimate(),
		SentBytes:    b.sent,
		RecvBytes:    b.recv,
		AvgTakeMs:    avg,
		SlowCount:    b.slow,
		S2xx:         b.s2, S3xx: b.s3, S404: b.s404, S4xx: b.s4,
		S499: b.s499, S500: b.s500, S502: b.s502, S5xx: b.s5,
	}
}
