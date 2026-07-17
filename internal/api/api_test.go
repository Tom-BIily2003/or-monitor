package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"or-monitor/internal/aggregate"
)

type fakeTrend struct{ rows []aggregate.MinuteRow }

func (f fakeTrend) QueryTrend(s, e int) ([]aggregate.MinuteRow, error) { return f.rows, nil }

type fakeDrops struct{ n int64 }

func (f fakeDrops) Dropped() int64 { return f.n }

func TestStatusEndpoint(t *testing.T) {
	s := New(fakeTrend{}, fakeDrops{n: 7})
	req := httptest.NewRequest("GET", "/api/v1/system/status", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	var body map[string]int64
	json.Unmarshal(rec.Body.Bytes(), &body)
	if body["dropped"] != 7 {
		t.Fatalf("dropped=%d", body["dropped"])
	}
}

func TestTrendEndpoint(t *testing.T) {
	s := New(fakeTrend{rows: []aggregate.MinuteRow{{Date: 20240102, Requests: 5}}}, fakeDrops{})
	req := httptest.NewRequest("GET", "/api/v1/stats/trend?start=20240102&end=20240102", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	var body struct {
		Rows []aggregate.MinuteRow `json:"rows"`
	}
	json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Rows) != 1 || body.Rows[0].Requests != 5 {
		t.Fatalf("bad rows: %+v", body.Rows)
	}
}
