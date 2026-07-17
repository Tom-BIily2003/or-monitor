package hostnorm

import (
	"strings"

	"golang.org/x/net/idna"
)

// Normalize 规范化 host：小写、去端口、去尾点、punycode，按 RFC1123 校验。
func Normalize(host string) (string, bool) {
	h := strings.TrimSpace(host)
	if h == "" || len(h) > 253 {
		return "", false
	}
	// 去端口（仅处理常见 host:port，冒号后全为数字）
	if i := strings.LastIndexByte(h, ':'); i >= 0 && !strings.Contains(h[i+1:], ":") {
		port := h[i+1:]
		allDigit := port != ""
		for _, c := range port {
			if c < '0' || c > '9' {
				allDigit = false
				break
			}
		}
		if allDigit {
			h = h[:i]
		}
	}
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	if h == "" {
		return "", false
	}
	ascii, err := idna.Lookup.ToASCII(h)
	if err != nil {
		return "", false
	}
	if !validHostname(ascii) {
		return "", false
	}
	return ascii, true
}

// validHostname 按 RFC1123：标签 1-63 字符，[a-z0-9-]，不以 - 开头/结尾。
func validHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
