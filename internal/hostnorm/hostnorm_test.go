package hostnorm

import (
	"strings"
	"testing"
)

func TestNormalizeBasic(t *testing.T) {
	cases := map[string]string{
		"Example.COM":      "example.com",
		"example.com:8080": "example.com",
		"example.com.":     "example.com",
		"WWW.Example.Com":  "www.example.com",
	}
	for in, want := range cases {
		got, ok := Normalize(in)
		if !ok || got != want {
			t.Fatalf("Normalize(%q)=%q,%v want %q", in, got, ok, want)
		}
	}
}

func TestNormalizeIDN(t *testing.T) {
	got, ok := Normalize("中文.example.com")
	if !ok || got != "xn--fiq228c.example.com" {
		t.Fatalf("idn: %q,%v", got, ok)
	}
}

func TestNormalizeRejectsInvalid(t *testing.T) {
	bad := []string{"", "../etc", "a/b", "has space", strings.Repeat("a", 260)}
	for _, b := range bad {
		if _, ok := Normalize(b); ok {
			t.Fatalf("expected reject %q", b)
		}
	}
}
