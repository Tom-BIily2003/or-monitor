package realip

import (
	"testing"

	"or-monitor/internal/logentry"
)

func newTestResolver(t *testing.T) *Resolver {
	r, err := New(true, "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDirectConnection(t *testing.T) {
	r := newTestResolver(t)
	got := r.Resolve(logentry.Entry{Raddr: "8.8.8.8", XFF: "1.1.1.1"})
	if got.IP != "8.8.8.8" || !got.Verified {
		t.Fatalf("direct: %+v", got)
	}
}

func TestCloudflareWithCFIP(t *testing.T) {
	r := newTestResolver(t)
	got := r.Resolve(logentry.Entry{Raddr: "173.245.48.1", CFIP: "203.0.113.7", XFF: "9.9.9.9"})
	if got.IP != "203.0.113.7" || !got.Verified {
		t.Fatalf("cf: %+v", got)
	}
}

func TestCloudflareMissingCFIPFallsBack(t *testing.T) {
	r := newTestResolver(t)
	got := r.Resolve(logentry.Entry{Raddr: "173.245.48.1", CFIP: ""})
	if got.IP != "173.245.48.1" || got.Verified {
		t.Fatalf("cf-missing: %+v want raddr unverified", got)
	}
}

func TestOtherCDNXFFRightMost(t *testing.T) {
	r := newTestResolver(t)
	// 151.101.0.1 属 Fastly；右端 203.0.113.9 为 CDN 追加的真实客户端，左端 6.6.6.6 伪造
	got := r.Resolve(logentry.Entry{Raddr: "151.101.0.1", XFF: "6.6.6.6, 203.0.113.9"})
	if got.IP != "203.0.113.9" || !got.Verified {
		t.Fatalf("cdn-xff: %+v", got)
	}
}

func TestXFFTruncatedSuspicious(t *testing.T) {
	r := newTestResolver(t)
	long := ""
	for len(long) < xffTruncatedLen {
		long += "1.2.3.4,"
	}
	long = long[:xffTruncatedLen]
	got := r.Resolve(logentry.Entry{Raddr: "151.101.0.1", XFF: long})
	if got.IP != "151.101.0.1" || got.Verified {
		t.Fatalf("truncated xff should fall back to raddr unverified: %+v", got)
	}
}

func TestIsCDNDisabled(t *testing.T) {
	r, _ := New(false, "")
	got := r.Resolve(logentry.Entry{Raddr: "173.245.48.1", CFIP: "203.0.113.7"})
	if got.IP != "173.245.48.1" || !got.Verified {
		t.Fatalf("is_cdn=false must take raddr: %+v", got)
	}
}
