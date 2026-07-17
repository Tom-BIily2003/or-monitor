package rdns

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeResolver struct {
	ptr  map[string][]string
	host map[string][]string
}

func (f fakeResolver) LookupAddr(_ context.Context, ip string) ([]string, error) {
	if v, ok := f.ptr[ip]; ok {
		return v, nil
	}
	return nil, errors.New("no ptr")
}
func (f fakeResolver) LookupHost(_ context.Context, h string) ([]string, error) {
	if v, ok := f.host[h]; ok {
		return v, nil
	}
	return nil, errors.New("nxdomain")
}

func TestVerifyLegit(t *testing.T) {
	f := fakeResolver{
		ptr:  map[string][]string{"66.249.66.1": {"crawl-66-249-66-1.googlebot.com."}},
		host: map[string][]string{"crawl-66-249-66-1.googlebot.com.": {"66.249.66.1"}},
	}
	v := New(f, time.Second)
	if !v.Verify("66.249.66.1", []string{".googlebot.com"}) {
		t.Fatal("should verify legit googlebot")
	}
}

func TestVerifyForwardMismatch(t *testing.T) {
	f := fakeResolver{
		ptr:  map[string][]string{"1.2.3.4": {"fake.googlebot.com."}},
		host: map[string][]string{"fake.googlebot.com.": {"9.9.9.9"}},
	}
	v := New(f, time.Second)
	if v.Verify("1.2.3.4", []string{".googlebot.com"}) {
		t.Fatal("forward mismatch must fail")
	}
}

func TestVerifySuffixMismatch(t *testing.T) {
	f := fakeResolver{ptr: map[string][]string{"1.2.3.4": {"host.evil.com."}}}
	v := New(f, time.Second)
	if v.Verify("1.2.3.4", []string{".googlebot.com"}) {
		t.Fatal("suffix mismatch must fail")
	}
}

func TestVerifyNoPTR(t *testing.T) {
	v := New(fakeResolver{}, time.Second)
	if v.Verify("1.2.3.4", []string{".googlebot.com"}) {
		t.Fatal("no ptr must fail")
	}
}
