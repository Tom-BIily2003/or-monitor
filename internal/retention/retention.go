package retention

import (
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"
)

type RetentionCfg struct {
	DetailDays     int
	DiskMaxPercent int
	DataMaxBytes   int64
}

type Manager struct {
	dataDir string
	mu      sync.RWMutex
	cfg     RetentionCfg
	loc     *time.Location
}

func New(dataDir string, cfg RetentionCfg, loc *time.Location) *Manager {
	return &Manager{dataDir: dataDir, cfg: cfg, loc: loc}
}

// UpdateConfig 热更新保留配置（并发安全）。
func (m *Manager) UpdateConfig(c RetentionCfg) {
	m.mu.Lock()
	m.cfg = c
	m.mu.Unlock()
}

func (m *Manager) snapshot() RetentionCfg {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

var monthDBRe = regexp.MustCompile(`^(\d{4})-(\d{2})\.db$`)

// Sweep 删除超期月库文件（库月份早于 now - DetailDays 对应的月）。
func (m *Manager) Sweep(nowUnix int64) {
	cfg := m.snapshot()
	now := time.Unix(nowUnix, 0).In(m.loc)
	cutoff := now.AddDate(0, 0, -cfg.DetailDays)
	cutoffYM := cutoff.Year()*100 + int(cutoff.Month())
	m.walkMonthDBs(func(path string, ym int) {
		if ym < cutoffYM {
			removeDB(path)
		}
	})
}

// DiskGuard 双阈值检查，超限从最老月库删起，下界为最新（活跃）月库。
// 返回 paused=true 表示只剩活跃库仍超限，应暂停明细写入。
func (m *Manager) DiskGuard(nowUnix int64) bool {
	for {
		if !m.overLimit() {
			return false
		}
		oldest, oldestYM, ok := m.oldestMonthDB()
		if !ok {
			return true
		}
		_, newestYM, _ := m.newestMonthDB()
		if oldestYM >= newestYM {
			return true // 只剩活跃库仍超限 → 暂停
		}
		removeDB(oldest)
	}
}

func removeDB(path string) {
	os.Remove(path)
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
}

func (m *Manager) overLimit() bool {
	cfg := m.snapshot()
	if cfg.DiskMaxPercent > 0 {
		var st syscall.Statfs_t
		if err := syscall.Statfs(m.dataDir, &st); err == nil {
			total := st.Blocks * uint64(st.Bsize)
			free := st.Bavail * uint64(st.Bsize)
			if total > 0 {
				usedPct := int(float64(total-free) / float64(total) * 100)
				if usedPct >= cfg.DiskMaxPercent {
					return true
				}
			}
		}
	}
	if cfg.DataMaxBytes > 0 && m.dirSize() >= cfg.DataMaxBytes {
		return true
	}
	return false
}

func (m *Manager) dirSize() int64 {
	var total int64
	filepath.Walk(m.dataDir, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			total += fi.Size()
		}
		return nil
	})
	return total
}

func (m *Manager) walkMonthDBs(fn func(path string, ym int)) {
	root := filepath.Join(m.dataDir, "sites")
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(root, e.Name()))
		for _, f := range files {
			mt := monthDBRe.FindStringSubmatch(f.Name())
			if mt == nil {
				continue
			}
			ym := atoi(mt[1])*100 + atoi(mt[2])
			fn(filepath.Join(root, e.Name(), f.Name()), ym)
		}
	}
}

func (m *Manager) oldestMonthDB() (string, int, bool) {
	best, bestYM := "", 1<<30
	m.walkMonthDBs(func(path string, ym int) {
		if ym < bestYM {
			bestYM, best = ym, path
		}
	})
	return best, bestYM, best != ""
}

func (m *Manager) newestMonthDB() (string, int, bool) {
	best, bestYM := "", 0
	m.walkMonthDBs(func(path string, ym int) {
		if ym > bestYM {
			bestYM, best = ym, path
		}
	})
	return best, bestYM, best != ""
}

func atoi(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}
