package retention

import (
	"sync"
	"testing"
	"time"
)

func TestUpdateConfigRaceFree(t *testing.T) {
	m := New(t.TempDir(), RetentionCfg{DetailDays: 31, DiskMaxPercent: 80}, time.UTC)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				m.UpdateConfig(RetentionCfg{DetailDays: 30 + j%5, DiskMaxPercent: 80})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				m.DiskGuard(time.Now().Unix())
			}
		}()
	}
	wg.Wait()
}
