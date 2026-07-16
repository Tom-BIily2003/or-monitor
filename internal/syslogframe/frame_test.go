package syslogframe

import "testing"

func TestStripValid(t *testing.T) {
	raw := []byte(`<190>Jul 16 12:00:00 or_access: {"host":"a.com"}`)
	p, ok := Strip(raw, "or_access")
	if !ok {
		t.Fatal("expected ok")
	}
	if string(p) != `{"host":"a.com"}` {
		t.Fatalf("got %q", p)
	}
}

func TestStripWrongTag(t *testing.T) {
	raw := []byte(`<190>Jul 16 12:00:00 other: {"host":"a.com"}`)
	if _, ok := Strip(raw, "or_access"); ok {
		t.Fatal("expected not ok for wrong tag")
	}
}

func TestStripNoPRI(t *testing.T) {
	if _, ok := Strip([]byte(`garbage`), "or_access"); ok {
		t.Fatal("expected not ok")
	}
}
