package logentry

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

type Entry struct {
	TSms      int64
	Host      string
	Raddr     string
	Method    string
	URI       string
	Referer   string
	UA        string
	XFF       string
	CFIP      string
	RealIP    string
	SID       string
	Status    int
	TakeMs    int
	SentBytes int64
	RecvBytes int64
	HTTPS     bool
	Degraded  bool
}

// rawEntry 用 json.RawMessage 承接数字位，以便对 "-"/空做容错。
type rawEntry struct {
	TS      string          `json:"ts"`
	Host    string          `json:"host"`
	Raddr   string          `json:"raddr"`
	Status  json.RawMessage `json:"status"`
	Take    string          `json:"take"`
	Sent    json.RawMessage `json:"sent"`
	Recv    json.RawMessage `json:"recv"`
	Method  string          `json:"method"`
	HTTPS   string          `json:"https"`
	XFF     string          `json:"xff"`
	CFIP    string          `json:"cfip"`
	RealIP  string          `json:"realip"`
	SID     string          `json:"sid"`
	URI     string          `json:"uri"`
	Referer string          `json:"referer"`
	UA      string          `json:"ua"`
}

func Parse(payload []byte) (Entry, bool) {
	var r rawEntry
	if err := json.Unmarshal(payload, &r); err == nil {
		return fromRaw(r, false), true
	}
	// 降级：容错扫描前置关键字段
	return parseDegraded(payload)
}

func fromRaw(r rawEntry, degraded bool) Entry {
	e := Entry{
		TSms:      msecToMillis(r.TS),
		Host:      r.Host,
		Raddr:     r.Raddr,
		Method:    r.Method,
		URI:       r.URI,
		Referer:   r.Referer,
		UA:        r.UA,
		XFF:       r.XFF,
		CFIP:      r.CFIP,
		RealIP:    r.RealIP,
		SID:       r.SID,
		Status:    int(numInt(r.Status)),
		TakeMs:    int(math.Round(atof(r.Take) * 1000)),
		SentBytes: numInt(r.Sent),
		RecvBytes: numInt(r.Recv),
		HTTPS:     r.HTTPS == "on",
		Degraded:  degraded,
	}
	return e
}

// msecToMillis 把 "1721131200.500"（秒.毫秒）转 int64 毫秒。
func msecToMillis(s string) int64 {
	if s == "" || s == "-" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(f * 1000))
}

func atof(s string) float64 {
	if s == "" || s == "-" {
		return 0
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// numInt 处理 json 数字或字符串 "-"/""，容错为 0。
func numInt(raw json.RawMessage) int64 {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "-" {
		return 0
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f)
	}
	return 0
}

// parseDegraded 用轻量字段扫描提取前置关键字段。要求至少能取到 host。
func parseDegraded(payload []byte) (Entry, bool) {
	s := string(payload)
	e := Entry{Degraded: true}
	e.TSms = msecToMillis(extractString(s, "ts"))
	e.Host = extractString(s, "host")
	e.Raddr = extractString(s, "raddr")
	e.Status = int(numInt(json.RawMessage(extractNumber(s, "status"))))
	e.TakeMs = int(math.Round(atof(extractString(s, "take")) * 1000))
	e.SentBytes = numInt(json.RawMessage(extractNumber(s, "sent")))
	e.RecvBytes = numInt(json.RawMessage(extractNumber(s, "recv")))
	e.Method = extractString(s, "method")
	if e.Host == "" {
		return Entry{}, false
	}
	return e, true
}

// extractString 提取 "key":"value" 中的 value（value 内不含转义引号的简单场景）。
func extractString(s, key string) string {
	marker := `"` + key + `":"`
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	i += len(marker)
	j := strings.IndexByte(s[i:], '"')
	if j < 0 {
		return "" // 被截断，无闭合引号
	}
	return s[i : i+j]
}

// extractNumber 提取 "key":123 中的数字（到逗号或右括号）。
func extractNumber(s, key string) string {
	marker := `"` + key + `":`
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	i += len(marker)
	j := i
	for j < len(s) && s[j] != ',' && s[j] != '}' {
		j++
	}
	return strings.TrimSpace(s[i:j])
}
