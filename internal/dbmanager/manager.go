package dbmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"or-monitor/internal/detaildb"
	"or-monitor/internal/storage"
)

type MonthRef struct {
	SiteID    int64
	YearMonth string
	Path      string
	DB        *detaildb.DB
}

type Manager struct {
	dataDir string
	loc     *time.Location
	limits  detaildb.DictLimits

	mu      sync.Mutex
	details map[string]*MonthRef
	stats   map[int64]*storage.Store
}

func New(dataDir string, loc *time.Location, limits detaildb.DictLimits) *Manager {
	return &Manager{
		dataDir: dataDir, loc: loc, limits: limits,
		details: make(map[string]*MonthRef),
		stats:   make(map[int64]*storage.Store),
	}
}

func siteDir(dataDir string, siteID int64) string {
	return filepath.Join(dataDir, "sites", fmt.Sprintf("s_%04d", siteID))
}

func (m *Manager) Detail(siteID, tsUnix int64) (*detaildb.DB, error) {
	ym := time.Unix(tsUnix, 0).In(m.loc).Format("2006-01")
	key := fmt.Sprintf("%d|%s", siteID, ym)
	m.mu.Lock()
	defer m.mu.Unlock()
	if ref, ok := m.details[key]; ok {
		return ref.DB, nil
	}
	dir := siteDir(m.dataDir, siteID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ym+".db")
	db, err := detaildb.Open(path, m.limits)
	if err != nil {
		return nil, err
	}
	m.details[key] = &MonthRef{SiteID: siteID, YearMonth: ym, Path: path, DB: db}
	return db, nil
}

func (m *Manager) Stats(siteID int64) (*storage.Store, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.stats[siteID]; ok {
		return s, nil
	}
	dir := siteDir(m.dataDir, siteID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s, err := storage.Open(filepath.Join(dir, "stats.db"))
	if err != nil {
		return nil, err
	}
	m.stats[siteID] = s
	return s, nil
}

func (m *Manager) OpenMonthDBs() []MonthRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MonthRef, 0, len(m.details))
	for _, r := range m.details {
		out = append(out, *r)
	}
	return out
}

// RetireOldMonthDBs 关闭早于上月的明细写库（当月与上月保持打开）。
func (m *Manager) RetireOldMonthDBs(nowUnix int64) {
	now := time.Unix(nowUnix, 0).In(m.loc)
	curYM := now.Format("2006-01")
	prevYM := now.AddDate(0, -1, 0).Format("2006-01")
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, ref := range m.details {
		if ref.YearMonth != curYM && ref.YearMonth != prevYM {
			ref.DB.Close()
			delete(m.details, key)
		}
	}
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.details {
		r.DB.Close()
	}
	for _, s := range m.stats {
		s.Close()
	}
	m.details = make(map[string]*MonthRef)
	m.stats = make(map[int64]*storage.Store)
}
