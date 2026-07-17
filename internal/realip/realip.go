package realip

import (
	"bufio"
	"net/netip"
	"os"
	"strings"

	"or-monitor/internal/logentry"
)

const xffTruncatedLen = 96

type Result struct {
	IP       string
	Verified bool
}

type Resolver struct {
	isCDN   bool
	cf      []netip.Prefix
	other   []netip.Prefix
	private []netip.Prefix
}

func parsePrefixes(cidrs []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		if p, err := netip.ParsePrefix(c); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func New(isCDN bool, extraRangesPath string) (*Resolver, error) {
	r := &Resolver{
		isCDN:   isCDN,
		cf:      parsePrefixes(cloudflareRanges),
		other:   parsePrefixes(otherCDNRanges),
		private: parsePrefixes(privateRanges),
	}
	if extraRangesPath != "" {
		if extra, err := loadExtra(extraRangesPath); err == nil {
			r.other = append(r.other, extra...)
		}
	}
	return r, nil
}

// loadExtra 读取覆盖文件，每行一个 CIDR（# 注释）；追加到 other 段。
func loadExtra(path string) ([]netip.Prefix, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []netip.Prefix
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if p, err := netip.ParsePrefix(line); err == nil {
			out = append(out, p)
		}
	}
	return out, sc.Err()
}

func contains(prefixes []netip.Prefix, s string) bool {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// nonCDNPublic 返回一个判定函数：地址既非私网也非任何 CDN 段（即"真实客户端公网 IP"）。
func (r *Resolver) nonCDNPublic(s string) bool {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, group := range [][]netip.Prefix{r.private, r.cf, r.other} {
		for _, p := range group {
			if p.Contains(a) {
				return false
			}
		}
	}
	return true
}

func (r *Resolver) Resolve(e logentry.Entry) Result {
	if !r.isCDN {
		return Result{IP: e.Raddr, Verified: true}
	}
	switch {
	case contains(r.cf, e.Raddr):
		if e.CFIP != "" {
			return Result{IP: e.CFIP, Verified: true}
		}
		return Result{IP: e.Raddr, Verified: false}
	case contains(r.other, e.Raddr):
		if len(e.XFF) >= xffTruncatedLen {
			return Result{IP: e.Raddr, Verified: false} // XFF 打满可疑
		}
		parts := strings.Split(e.XFF, ",")
		for i := len(parts) - 1; i >= 0; i-- { // 右起取第一个非 CDN 非私网
			ip := strings.TrimSpace(parts[i])
			if ip != "" && r.nonCDNPublic(ip) {
				return Result{IP: ip, Verified: true}
			}
		}
		if strings.TrimSpace(e.XFF) == "" && e.RealIP != "" {
			return Result{IP: e.RealIP, Verified: false}
		}
		return Result{IP: e.Raddr, Verified: false}
	default:
		return Result{IP: e.Raddr, Verified: true} // 直连
	}
}
