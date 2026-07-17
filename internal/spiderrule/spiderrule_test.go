package spiderrule

import (
	"path/filepath"
	"testing"
)

func TestMatchBaidu(t *testing.T) {
	s, err := Load(filepath.Join("..", "..", "assets", "spider_rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, ok := s.Match("Mozilla/5.0 (compatible; Baiduspider/2.0)")
	if !ok || r.Name != "baidu" {
		t.Fatalf("baidu match failed: %+v %v", r, ok)
	}
	if len(r.RDNSSuffix) == 0 || r.SpiderID < 1 {
		t.Fatalf("rule fields: %+v", r)
	}
}

func TestNoMatch(t *testing.T) {
	s, _ := Load(filepath.Join("..", "..", "assets", "spider_rules.json"))
	if _, ok := s.Match("Mozilla/5.0 (Windows) Chrome/120"); ok {
		t.Fatal("human UA should not match")
	}
}

func TestLoadDefaultEmbedded(t *testing.T) {
	s := LoadDefault()
	if _, ok := s.Match("Googlebot/2.1"); !ok {
		t.Fatal("embedded default should match Googlebot")
	}
}
