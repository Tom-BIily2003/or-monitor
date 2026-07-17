package session

import (
	"testing"
	"time"
)

func TestSameFingerprintReuses(t *testing.T) {
	tr := New(30*time.Minute, 100)
	id1, new1 := tr.Touch("fp1", 1000)
	if !new1 {
		t.Fatal("first touch should be new")
	}
	id2, new2 := tr.Touch("fp1", 1000+600)
	if new2 || id2 != id1 {
		t.Fatalf("within timeout should reuse: id1=%d id2=%d new=%v", id1, id2, new2)
	}
}

func TestTimeoutStartsNewSession(t *testing.T) {
	tr := New(30*time.Minute, 100)
	id1, _ := tr.Touch("fp1", 1000)
	id2, isNew := tr.Touch("fp1", 1000+31*60)
	if !isNew || id2 == id1 {
		t.Fatalf("after timeout should be new session: id1=%d id2=%d new=%v", id1, id2, isNew)
	}
}

func TestLRUEviction(t *testing.T) {
	tr := New(30*time.Minute, 2)
	tr.Touch("a", 1000)
	tr.Touch("b", 1001)
	tr.Touch("c", 1002) // 触发淘汰最老的 a
	_, isNew := tr.Touch("a", 1003)
	if !isNew {
		t.Fatal("evicted fingerprint should start new session")
	}
}
