package summaryquery

import (
	"testing"

	"or-monitor/internal/storage"
)

func TestRankByPVDescAndLimit(t *testing.T) {
	a := &fakeStore{hist: storage.DailyCounts{PV: 10}}
	b := &fakeStore{hist: storage.DailyCounts{PV: 30}}
	c := &fakeStore{hist: storage.DailyCounts{PV: 20}}
	sites := []SiteStore{{ID: 1, Store: a}, {ID: 2, Store: b}, {ID: 3, Store: c}}
	items, err := Rank(sites, fakeSnap{}, "pv", 20240101, 20240105, 20231231, "desc", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != 2 || items[1].ID != 3 {
		t.Fatalf("desc+limit 错: %+v", items)
	}
}

func TestRankAscUnknownMetricFallsBackToPV(t *testing.T) {
	a := &fakeStore{hist: storage.DailyCounts{PV: 10}}
	b := &fakeStore{hist: storage.DailyCounts{PV: 30}}
	items, err := Rank([]SiteStore{{ID: 1, Store: a}, {ID: 2, Store: b}}, fakeSnap{}, "banana", 20240101, 20240105, 20231231, "asc", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != 1 { // asc:PV 小的在前
		t.Fatalf("asc/未知 metric 错: %+v", items)
	}
}
