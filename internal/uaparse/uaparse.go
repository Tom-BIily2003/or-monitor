package uaparse

import (
	"regexp"
	"strings"
)

const (
	DevicePC     = 0
	DeviceMobile = 1
	DeviceTablet = 2
	DeviceBot    = 3
)

type UA struct {
	Browser    string
	BrowserVer string
	OS         string
	Device     int
	IsBot      bool
}

var botHints = []string{"bot", "spider", "crawl", "slurp", "mediapartners", "facebookexternalhit", "python-requests", "curl", "wget", "go-http-client"}

var browserRe = regexp.MustCompile(`(Edg|Chrome|Firefox|Safari|MSIE|Trident)[/ ]?([0-9.]*)`)

func Parse(ua string) UA {
	if ua == "" {
		return UA{Device: DeviceBot, IsBot: true}
	}
	l := strings.ToLower(ua)
	for _, h := range botHints {
		if strings.Contains(l, h) {
			return UA{Device: DeviceBot, IsBot: true, OS: detectOS(l), Browser: "bot"}
		}
	}
	u := UA{OS: detectOS(l)}
	switch {
	case strings.Contains(l, "ipad") || (strings.Contains(l, "tablet") && !strings.Contains(l, "mobile")):
		u.Device = DeviceTablet
	case strings.Contains(l, "mobile") || strings.Contains(l, "iphone") ||
		(strings.Contains(l, "android") && strings.Contains(l, "mobile")):
		u.Device = DeviceMobile
	default:
		u.Device = DevicePC
	}
	if m := browserRe.FindStringSubmatch(ua); m != nil {
		name := m[1]
		if name == "Edg" {
			name = "Edge"
		}
		if name == "Trident" || name == "MSIE" {
			name = "IE"
		}
		u.Browser = name
		u.BrowserVer = m[2]
	}
	return u
}

func detectOS(l string) string {
	switch {
	case strings.Contains(l, "windows"):
		return "Windows"
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad") || strings.Contains(l, "ios"):
		return "iOS"
	case strings.Contains(l, "mac os"):
		return "macOS"
	case strings.Contains(l, "android"):
		return "Android"
	case strings.Contains(l, "linux"):
		return "Linux"
	}
	return ""
}
