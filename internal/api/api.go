package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"or-monitor/internal/aggregate"
)

type TrendSource interface {
	QueryTrend(startDate, endDate int) ([]aggregate.MinuteRow, error)
}

type DropSource interface {
	Dropped() int64
}

type Server struct {
	trend TrendSource
	drops DropSource
	http  *http.Server
}

func New(trend TrendSource, drops DropSource) *Server {
	return &Server{trend: trend, drops: drops}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/system/status", s.handleStatus)
	mux.HandleFunc("/api/v1/stats/trend", s.handleTrend)
	return mux
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]int64{"dropped": s.drops.Dropped()})
}

func (s *Server) handleTrend(w http.ResponseWriter, r *http.Request) {
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	end, _ := strconv.Atoi(r.URL.Query().Get("end"))
	rows, err := s.trend.QueryTrend(start, end)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"rows": rows})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) ListenAndServe(addr string) error {
	s.http = &http.Server{Addr: addr, Handler: s.Handler()}
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown() {
	if s.http != nil {
		s.http.Shutdown(context.Background())
	}
}
