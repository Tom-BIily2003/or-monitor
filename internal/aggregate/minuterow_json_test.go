package aggregate

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMinuteRowJSONKeys(t *testing.T) {
	b, _ := json.Marshal(MinuteRow{Hour: 3, Minute: 4, S404: 1})
	for _, k := range []string{`"date"`, `"hour"`, `"minute"`, `"requests"`, `"pv"`, `"uv"`, `"ip_count"`, `"s404"`, `"s4xx"`, `"s5xx"`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("MinuteRow JSON missing key %s: %s", k, b)
		}
	}
}
