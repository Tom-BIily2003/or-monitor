package detaildb

import (
	"path/filepath"
	"testing"
)

func TestDistributions(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "2026-07.db"), DictLimits{URI: 1000, UA: 1000, Referer: 1000, IP: 1000})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	base := int64(1752710400)
	d.Write([]Row{
		{TS: base + 1, IP: "1", URI: "/", UA: "ChromeUA", Browser: "Chrome", OS: "Windows", Device: 0, Status: 200, SpiderState: 0},
		{TS: base + 2, IP: "2", URI: "/", UA: "ChromeUA", Browser: "Chrome", OS: "Windows", Device: 0, Status: 200, SpiderState: 0},
		{TS: base + 3, IP: "3", URI: "/", UA: "SafariUA", Browser: "Safari", OS: "iOS", Device: 1, Status: 404, SpiderState: 0},
		{TS: base + 4, IP: "4", URI: "/", UA: "GB", Browser: "bot", OS: "", Device: 3, Status: 200, SpiderState: 1, SpiderID: 2, RegionID: 111},
	})
	cd, err := d.ClientDist(base, base+86400)
	if err != nil {
		t.Fatal(err)
	}
	if cd.Devices[0] != 2 || cd.Devices[1] != 1 || cd.Devices[3] != 1 {
		t.Fatalf("devices: %+v", cd.Devices)
	}
	if len(cd.Browsers) == 0 || cd.Browsers[0].Value != "Chrome" || cd.Browsers[0].Count != 2 {
		t.Fatalf("browsers: %+v", cd.Browsers)
	}
	st, _ := d.StatusDist(base, base+86400)
	if st[2] != 3 || st[4] != 1 {
		t.Fatalf("status dist: %+v", st)
	}
	sp, _ := d.SpiderDist(base, base+86400)
	if len(sp) != 1 || sp[0].SpiderID != 2 || sp[0].Count != 1 {
		t.Fatalf("spider dist: %+v", sp)
	}
	rg, _ := d.RegionDist(base, base+86400, 10)
	if len(rg) != 1 || rg[0].RegionID != 111 {
		t.Fatalf("region dist: %+v", rg)
	}
}
