package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"or-monitor/internal/aggregate"
)

type fakeQuery struct{ lastSite int64 }

func (f *fakeQuery) Top(int64, string, int, int, int) ([]TopItem, bool) { return nil, false }
func (f *fakeQuery) Logs(int64, LogQuery) []LogItem                     { return nil }
func (f *fakeQuery) Clients(int64, int, int) ClientDist                 { return ClientDist{} }
func (f *fakeQuery) Regions(int64, int, int, int) ([]RegionItem, bool)  { return nil, false }
func (f *fakeQuery) Spiders(int64, int, int) ([]SpiderItem, bool)       { return nil, false }
func (f *fakeQuery) Status(int64, int, int) (map[string]int64, bool) {
	return map[string]int64{"s2xx": 1}, false
}
func (f *fakeQuery) Realtime(int64) RealtimeView { return RealtimeView{} }
func (f *fakeQuery) TrendSite(site int64, _ string, _, _ int) ([]aggregate.TrendRow, bool, error) {
	f.lastSite = site
	return []aggregate.TrendRow{{Requests: 1}}, false, nil
}
func (f *fakeQuery) UVRange(int64, int, int) uint64                         { return 0 }
func (f *fakeQuery) Summary(int64, int, int) SummaryView                    { return SummaryView{} }
func (f *fakeQuery) SitesRank(string, int, int, string, int) []SiteRankItem { return nil }

type fakeSites struct{}

func (fakeSites) List(status int) []SiteView {
	if status == 1 {
		return []SiteView{{ID: 7, Host: "shop.com", Status: 1}}
	}
	return []SiteView{{ID: 0, Host: "new.com", Status: 0}}
}
func (fakeSites) Promote(int64) error      { return nil }
func (fakeSites) Ignore(int64) error       { return nil }
func (fakeSites) Merge(int64, int64) error { return nil }

type fakeAuthT struct{ tok string }

func (f *fakeAuthT) Login(pw string) (string, bool)  { return f.tok, pw == "ok" }
func (f *fakeAuthT) ChangePassword(_, _ string) bool { return true }
func (f *fakeAuthT) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.tok {
			http.Error(w, "unauthorized", 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type fakeHealth struct{}

func (fakeHealth) Dropped() int64 { return 3 }
func (fakeHealth) NoIngest() bool { return false }

func newShardedTest(fq *fakeQuery) (*ShardedServer, string) {
	fa := &fakeAuthT{tok: "T"}
	return NewSharded(Deps{Query: fq, Sites: fakeSites{}, Auth: fa, Health: fakeHealth{}, Web: http.NotFoundHandler()}), "T"
}

func TestLoginBypassesAuthAndProtectsRest(t *testing.T) {
	s, _ := newShardedTest(&fakeQuery{})
	h := s.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"password":"ok"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("login: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest("GET", "/api/v1/system/status", nil))
	if rec2.Code != 401 {
		t.Fatalf("protected without token want 401 got %d", rec2.Code)
	}
}

func TestTrendSiteParamAndSites(t *testing.T) {
	fq := &fakeQuery{}
	s, tok := newShardedTest(fq)
	h := s.Handler()
	req := httptest.NewRequest("GET", "/api/v1/stats/trend?site=7&start=20260717&end=20260717", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || fq.lastSite != 7 {
		t.Fatalf("trend site: code=%d site=%d", rec.Code, fq.lastSite)
	}
	for _, p := range []string{"/api/v1/sites", "/api/v1/sites/pending", "/api/v1/system/status"} {
		r := httptest.NewRequest("GET", p, nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s code=%d", p, w.Code)
		}
	}
}
