package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"or-monitor/internal/aggregate"
)

type reportQuery struct {
	fakeQuery
	gotGran    string
	rankMetric string
}

func (q *reportQuery) Summary(site int64, _, _ int) SummaryView {
	return SummaryView{PV: 100, UV: 40, IP: 30, Requests: 120, Bytes: 9000, Spider: 5, Approximate: false}
}
func (q *reportQuery) SitesRank(metric string, _, _ int, _ string, _ int) []SiteRankItem {
	q.rankMetric = metric
	return []SiteRankItem{{ID: 7, Host: "shop.com", PV: 100}}
}
func (q *reportQuery) TrendSite(site int64, gran string, _, _ int) ([]aggregate.TrendRow, bool, error) {
	q.gotGran = gran
	return []aggregate.TrendRow{{TS: 111, PV: 3}}, gran != "day", nil
}

func doGet(t *testing.T, h http.Handler, tok, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s code=%d body=%s", path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestSummaryEndpoint(t *testing.T) {
	fq := &reportQuery{}
	tok := "T"
	s := NewSharded(Deps{Query: fq, Sites: fakeSites{}, Auth: &fakeAuthT{tok: tok}, Health: fakeHealth{}, Web: http.NotFoundHandler()})
	out := doGet(t, s.Handler(), tok, "/api/v1/stats/summary?site=all&start=20260718&end=20260718")
	if out["pv"].(float64) != 100 || out["uv"].(float64) != 40 || out["approximate"].(bool) != false {
		t.Fatalf("summary body: %+v", out)
	}
}

func TestSitesRankEndpoint(t *testing.T) {
	fq := &reportQuery{}
	tok := "T"
	s := NewSharded(Deps{Query: fq, Sites: fakeSites{}, Auth: &fakeAuthT{tok: tok}, Health: fakeHealth{}, Web: http.NotFoundHandler()})
	out := doGet(t, s.Handler(), tok, "/api/v1/sites/rank?metric=uv&start=20260718&end=20260718&order=desc")
	if fq.rankMetric != "uv" {
		t.Fatalf("metric 未透传: %q", fq.rankMetric)
	}
	sites := out["sites"].([]any)
	if len(sites) != 1 || out["approximate"].(bool) != false {
		t.Fatalf("rank body: %+v", out)
	}
}

func TestTrendGranularityAndApproximate(t *testing.T) {
	fq := &reportQuery{}
	tok := "T"
	s := NewSharded(Deps{Query: fq, Sites: fakeSites{}, Auth: &fakeAuthT{tok: tok}, Health: fakeHealth{}, Web: http.NotFoundHandler()})
	out := doGet(t, s.Handler(), tok, "/api/v1/stats/trend?site=0&granularity=hour&start=20260718&end=20260718")
	if fq.gotGran != "hour" {
		t.Fatalf("granularity 未透传: %q", fq.gotGran)
	}
	if out["approximate"].(bool) != true { // hour + all → 近似
		t.Fatalf("approximate 应为 true: %+v", out)
	}
	// 默认 granularity=minute
	out2 := doGet(t, s.Handler(), tok, "/api/v1/stats/trend?site=0&start=20260718&end=20260718")
	if fq.gotGran != "minute" {
		t.Fatalf("默认应为 minute: %q", fq.gotGran)
	}
	_ = out2
}
