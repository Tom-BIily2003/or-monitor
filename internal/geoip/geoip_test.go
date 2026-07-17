package geoip

import "testing"

func TestMissingFileDegrades(t *testing.T) {
	d := Open("/nonexistent/GeoLite2-City.mmdb")
	if d.Available() {
		t.Fatal("should be unavailable")
	}
	if _, ok := d.Lookup("8.8.8.8"); ok {
		t.Fatal("degraded lookup must return false")
	}
}

func TestRegionIDStable(t *testing.T) {
	a := regionID("China", "Beijing", "Beijing")
	b := regionID("China", "Beijing", "Beijing")
	c := regionID("China", "Shanghai", "Shanghai")
	if a != b {
		t.Fatal("same region must yield same id")
	}
	if a == c {
		t.Fatal("different region must differ")
	}
}
