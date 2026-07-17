package rdns

import (
	"context"
	"strings"
	"time"
)

type Resolver interface {
	LookupAddr(ctx context.Context, ip string) ([]string, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
}

type Verifier struct {
	r       Resolver
	timeout time.Duration
}

func New(r Resolver, timeout time.Duration) *Verifier {
	return &Verifier{r: r, timeout: timeout}
}

func (v *Verifier) Verify(ip string, suffixes []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), v.timeout)
	defer cancel()

	names, err := v.r.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return false
	}
	for _, name := range names {
		host := strings.ToLower(strings.TrimSuffix(name, "."))
		if !matchSuffix(host, suffixes) {
			continue
		}
		addrs, err := v.r.LookupHost(ctx, name)
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if strings.TrimSpace(a) == ip {
				return true
			}
		}
	}
	return false
}

func matchSuffix(host string, suffixes []string) bool {
	for _, suf := range suffixes {
		if strings.HasSuffix(host, strings.ToLower(suf)) {
			return true
		}
	}
	return false
}
