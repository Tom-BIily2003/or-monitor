package aggregate

import (
	"sync"
	"testing"
	"time"

	"or-monitor/internal/logentry"
)

type memWriter struct {
	mu   sync.Mutex
	rows []MinuteRow
}

func (m *memWriter) WriteMinute(r MinuteRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, r)
	return nil
}

func TestFlushWithLateWindow(t *testing.T) {
	w := &memWriter{}
	a := NewAggregator(time.UTC, 1000, w)

	min0 := time.Date(2024, 1, 2, 3, 4, 0, 0, time.UTC)
	a.Add(logentry.Entry{Host: "a", Raddr: "1.1.1.1", UA: "Chrome", Status: 200, TSms: min0.UnixMilli()})

	// now 在同一分钟内 → 不落盘
	a.Flush(min0.Add(30 * time.Second))
	if len(w.rows) != 0 {
		t.Fatalf("should not flush current minute: %d", len(w.rows))
	}
	// now 进入下一分钟但仍在 10s 迟到窗口内 → 不落盘
	a.Flush(min0.Add(65 * time.Second))
	if len(w.rows) != 0 {
		t.Fatalf("should hold within late window: %d", len(w.rows))
	}
	// now 超过下一分钟 +10s → 落盘 min0 桶
	a.Flush(min0.Add(71 * time.Second))
	if len(w.rows) != 1 {
		t.Fatalf("expected 1 flushed row, got %d", len(w.rows))
	}
	if w.rows[0].Requests != 1 || w.rows[0].Minute != 4 {
		t.Fatalf("bad flushed row: %+v", w.rows[0])
	}
}
