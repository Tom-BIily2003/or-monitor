package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"or-monitor/internal/aggregate"
)

type siteTrend struct{ lastSite int64 }

func (s *siteTrend) QueryTrendSite(site int64, _, _ int) ([]aggregate.MinuteRow, error) {
	s.lastSite = site
	return []aggregate.MinuteRow{{Requests: 1}}, nil
}

type siteList struct{}

func (siteList) ListSites(status int) ([]SiteView, error) {
	if status == 1 {
		return []SiteView{{ID: 7, Host: "shop.com", Status: 1}}, nil
	}
	return []SiteView{{ID: 0, Host: "new.com", Status: 0}}, nil
}

func TestShardedTrendSiteParam(t *testing.T) {
	st := &siteTrend{}
	s := NewSharded(st, fakeDrops{}, siteList{})
	req := httptest.NewRequest("GET", "/api/v1/stats/trend?site=7&start=20260717&end=20260717", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastSite != 7 {
		t.Fatalf("code=%d site=%d", rec.Code, st.lastSite)
	}
}

func TestSitesEndpoints(t *testing.T) {
	s := NewSharded(&siteTrend{}, fakeDrops{}, siteList{})
	for _, path := range []string{"/api/v1/sites", "/api/v1/sites/pending"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s code=%d", path, rec.Code)
		}
	}
}
