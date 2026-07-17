package uaparse

import "testing"

func TestParseDesktopChrome(t *testing.T) {
	u := Parse("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	if u.Device != DevicePC || u.IsBot {
		t.Fatalf("device=%d bot=%v", u.Device, u.IsBot)
	}
	if u.Browser != "Chrome" || u.OS != "Windows" {
		t.Fatalf("browser=%s os=%s", u.Browser, u.OS)
	}
}

func TestParseMobile(t *testing.T) {
	u := Parse("Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605 Mobile/15E148")
	if u.Device != DeviceMobile {
		t.Fatalf("device=%d", u.Device)
	}
	if u.OS != "iOS" {
		t.Fatalf("os=%s", u.OS)
	}
}

func TestParseTablet(t *testing.T) {
	u := Parse("Mozilla/5.0 (iPad; CPU OS 16_0 like Mac OS X) AppleWebKit/605 Safari/604")
	if u.Device != DeviceTablet {
		t.Fatalf("device=%d", u.Device)
	}
}

func TestParseBot(t *testing.T) {
	for _, ua := range []string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
		"Mozilla/5.0 (compatible; bingbot/2.0)",
		"some-crawler/1.0",
		"",
	} {
		u := Parse(ua)
		if u.Device != DeviceBot || !u.IsBot {
			t.Fatalf("ua %q: device=%d bot=%v want bot", ua, u.Device, u.IsBot)
		}
	}
}
