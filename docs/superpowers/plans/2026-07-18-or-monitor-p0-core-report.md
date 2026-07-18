# or-monitor P0「核心报表产品化」实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (推荐) 或 superpowers:executing-plans 逐任务实现。步骤用 `- [ ]` 复选框跟踪。

**Goal:** 把 or-monitor 报表升级为对齐宝塔的产品级核心报表(全站汇总 + 单站仪表盘 + 秒级实时 + 环比),并补齐支撑的后端聚合(含 `daily_stats.ip_hll` schema 扩展)。

**Architecture:** 后端沿用 Go + 每站/每月 SQLite 分库、单写协程;新增 IP 的日级 HLL 持久化、当天内存 sketch 只读快照、per-site 秒级 realtime 重写、跨站聚合(遍历 `meta.ListSites(1)`)。前端引入 naive-ui,双层信息架构(全站总览 ↔ 单站仪表盘)。

**Tech Stack:** Go 1.25.6(module `or-monitor`)、`modernc.org/sqlite`、`github.com/axiomhq/hyperloglog`;Vue 3 + vue-router(hash) + ECharts + naive-ui;Vite,`go:embed all:dist`。

## Global Constraints

- module 名 `or-monitor`;跑测试 `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./...`;提交前 `go build ./...`、`go vet ./...` 均须干净。
- 每个 SQLite 库单写协程串行写;测试用 `Open(filepath.Join(t.TempDir(), "x.db"))`,手写 fake,不引入 testify。
- 日期参数 `start`/`end` 为 `YYYYMMDD` 整数;`dayBounds(loc, date)` 在 `cmd/monitor/main.go`,转 `[startUnix, endUnix)`。
- `bytes` 口径 = sent(下行);realtime 另拆 up(=recv)/down(=sent)。
- uv/ip 去重用 `hyperloglog.New14()`,跨期/跨站 `Merge`;merge bytes 经 `MarshalBinary`/`UnmarshalBinary`。
- method 整数码以 `enrich/record.go` 的 `methodCode` 为准:1=GET,2=POST,3=HEAD,4=PUT,5=DELETE,0=其他。
- `approximate` 标注唯一不精确口径:trend `site=all` 在 minute/hour 颗粒度。
- 前端无测试框架(不新增);前端改动靠 `npm run build` 成功 + 后端 Go 测试覆盖 API。
- 跨站遍历独立站点用 `meta.ListSites(1)`(status=1);`dbmanager.Manager` 不提供站点枚举。

---

## 文件结构(改动地图)

**后端**
- `internal/storage/stats.go` — 加 `ip_hll` migrate 接入、`QueryIPRange`、`SumMinutesForDay`、`WriteDailyCounts` 扩展、`QueryTrendGran`。
- `internal/aggregate/sharded.go` — `siteAgg.dayIPSketch`;`OnDay` 回调签名加 ipHLL;`TodayUVSketch`/`TodayIPSketch` 只读快照。
- `internal/aggregate/bucket.go` — 无需改(已有 `ip` sketch)。
- `internal/detaildb/query.go` — 新增 `TopMethod`。
- `internal/api/api.go` — `QuerySvc` 加 `Summary`/`SitesRank`;`TrendSite` 改带 granularity;新 `TrendRow`/`SummaryView`/`SiteRankItem`/`RealtimeView` DTO;`RealtimePoint` 扩展;新 handler + 路由。
- `cmd/monitor/main.go` — `queryAdapter` 加 `agg`、实现新方法、跨站遍历;`OnDay` 回调改;realtime 喂入改;`realtime.New` 改。
- `internal/realtime/realtime.go` — 重写为 per-site + 字段扩展 + 10 分钟会话。

**前端**
- `web/package.json` — 加 `naive-ui`。
- `web/src/main.js`、`web/src/store.js`(新)、`web/src/App.vue` — naive-ui 壳 + 全局 store。
- `web/src/router.js` — 路由改(总览/单站)。
- `web/src/api.js` — 加 `summary`/`sitesRank`,扩展 `trend`/`realtime`/`top`。
- `web/src/components/` — 新 `MetricCard.vue`/`TrendPanel.vue`/`RealtimeMini.vue`/`SiteRankTable.vue`;复用 `StatusDonut.vue`/`TopTable.vue`。
- `web/src/views/OverviewAll.vue`(新)、`web/src/views/SiteDashboard.vue`(替换 `Site.vue`)。

---

## Task 1: `daily_stats.ip_hll` schema 扩展 + 接入 migrate 框架

**Files:**
- Modify: `internal/storage/stats.go`(`Open` 第 54-82 行、schema 常量第 30-52 行)
- Test: `internal/storage/migrate_iphll_test.go`(Create)

**Interfaces:**
- Consumes: `internal/migrate`.`Apply(db *sql.DB, steps []migrate.Step) error`、`migrate.Step{To int; SQL string}`。
- Produces: 打开任意 `*storage.Store` 后,其 `daily_stats` 表**必含 `ip_hll` 列**;`user_version` 收敛到 2 且幂等。

**背景(务必先懂):** 现状 `stats.go` 的 `Open` 在建表后无条件 `db.Exec("PRAGMA user_version=1")`,且 `internal/migrate` 全仓无生产调用点。schema 常量的 `daily_stats` **不含** `ip_hll`。本任务改为:schema 常量保持不含 `ip_hll`,移除硬编码 `user_version=1`,由 `migrate.Apply` 用 `To=2` 的 `ALTER TABLE ... ADD COLUMN ip_hll BLOB` 统一给新库(user_version 从 0)和旧库(user_version 遗留为 1)加列,收敛到 2。这样新旧库路径一致、幂等、无 duplicate column。

- [ ] **Step 1: 写失败测试**

```go
// internal/storage/migrate_iphll_test.go
package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// 新库:Open 后 daily_stats 必须有 ip_hll 列,user_version=2。
func TestOpenAddsIPHLLColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !hasColumn(t, s.db, "daily_stats", "ip_hll") {
		t.Fatal("daily_stats 缺少 ip_hll 列")
	}
	var ver int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != 2 {
		t.Fatalf("user_version=%d, 期望 2", ver)
	}
}

// 旧库模拟:一个 user_version=1、daily_stats 无 ip_hll 的库,Open 后应被加列。
func TestOpenUpgradesLegacyDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE daily_stats(date INTEGER PRIMARY KEY, pv INTEGER, uv_hll BLOB);
	PRAGMA user_version=1;`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	s, err := Open(path) // 二次打开也必须幂等(不 duplicate column)
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	defer s.Close()
	if !hasColumn(t, s.db, "daily_stats", "ip_hll") {
		t.Fatal("旧库升级后仍缺 ip_hll 列")
	}
	// 再开一次验证幂等
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("二次 Open 应幂等: %v", err)
	}
	s2.Close()
}

func hasColumn(t *testing.T, db *sql.DB, table, col string) bool {
	t.Helper()
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if name == col {
			return true
		}
	}
	return false
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -run 'TestOpenAddsIPHLLColumn|TestOpenUpgradesLegacyDB' -v`
Expected: FAIL(新库 user_version=1 且无 ip_hll 列)。

- [ ] **Step 3: 实现——改 `Open`,接入 migrate**

在 `internal/storage/stats.go` 顶部 import 增加 `"or-monitor/internal/migrate"`。在 schema 常量后新增迁移步骤定义:

```go
// storageMigrations:基线为 user_version 隐含的 v1(建表),v2 给 daily_stats 加 ip_hll。
var storageMigrations = []migrate.Step{
	{To: 2, SQL: "ALTER TABLE daily_stats ADD COLUMN ip_hll BLOB"},
}
```

把 `Open` 里这段:
```go
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA user_version=1"); err != nil {
		return nil, err
	}
```
替换为:
```go
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if err := migrate.Apply(db, storageMigrations); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
```

说明:新库建表后 `user_version=0`,`Apply` 执行 `To=2` ALTER 加列并置 2;旧库 `user_version=1`,`Apply` 执行 `To=2` ALTER;已是 2 的库跳过。`fmt` 已在该文件 import(现有代码用了 `fmt.Errorf`)。

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -v`
Expected: PASS(新增两测 + 原有 `TestWriteAndQueryMinute`/`TestUpsertReplaces` 全绿)。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/storage/stats.go internal/storage/migrate_iphll_test.go
git commit -m "feat(storage): daily_stats.ip_hll via migrate 接入(新旧库统一加列)"
```

---

## Task 2: `WriteDailyCounts` 写 ip_hll + `QueryIPRange`

**Files:**
- Modify: `internal/storage/stats.go`(`WriteDailyCounts` 第 159 行、`QueryUVRange` 第 180 行附近参照)
- Test: `internal/storage/iprange_test.go`(Create)

**Interfaces:**
- Consumes: Task 1 的 `ip_hll` 列;`hyperloglog.New14()`(该包已 import `github.com/axiomhq/hyperloglog`)。
- Produces:
  - `func (s *Store) WriteDailyCounts(date int, c DailyCounts, uvHLL, ipHLL []byte, degraded bool) error`(**签名变更**:插入 `ipHLL` 参数,位于 `uvHLL` 之后)。
  - `func (s *Store) QueryIPRange(startDate, endDate int) (uint64, error)`。

**注意:** `WriteDailyCounts` 现有签名是 `(date int, c DailyCounts, uvHLL []byte, degraded bool)`,写入 SQL 含 `uv_hll`。改为多写 `ip_hll` 列并加 `ipHLL []byte` 参数。其唯一调用点在 `cmd/monitor/main.go` 的 `OnDay` 回调(Task 3 一并改)。

- [ ] **Step 1: 写失败测试**

```go
// internal/storage/iprange_test.go
package storage

import (
	"path/filepath"
	"testing"

	"github.com/axiomhq/hyperloglog"
)

func TestWriteAndQueryIPRange(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 第一天:3 个不同 IP
	sk1 := hyperloglog.New14()
	for _, ip := range []string{"1.1.1.1", "2.2.2.2", "3.3.3.3"} {
		sk1.Insert([]byte(ip))
	}
	b1, _ := sk1.MarshalBinary()
	if err := s.WriteDailyCounts(20240101, DailyCounts{Requests: 3}, nil, b1, false); err != nil {
		t.Fatal(err)
	}
	// 第二天:2.2.2.2 重复 + 一个新 IP
	sk2 := hyperloglog.New14()
	for _, ip := range []string{"2.2.2.2", "4.4.4.4"} {
		sk2.Insert([]byte(ip))
	}
	b2, _ := sk2.MarshalBinary()
	if err := s.WriteDailyCounts(20240102, DailyCounts{Requests: 2}, nil, b2, false); err != nil {
		t.Fatal(err)
	}

	got, err := s.QueryIPRange(20240101, 20240102)
	if err != nil {
		t.Fatal(err)
	}
	if got != 4 { // 去重后应为 4(1,2,3,4),而非 3+2=5
		t.Fatalf("QueryIPRange=%d, 期望 4", got)
	}
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -run TestWriteAndQueryIPRange -v`
Expected: FAIL(`WriteDailyCounts` 参数个数不符 / `QueryIPRange` 未定义,编译错误)。

- [ ] **Step 3: 实现**

先看现有 `WriteDailyCounts`(stats.go:159 起)——它把 `DailyCounts` 各字段 + `uv_hll`(=uvHLL) + `quality_flag`(=degraded?1:0) `INSERT OR REPLACE` 进 `daily_stats`。改法:在列清单与占位符里加 `ip_hll`,并加 `ipHLL []byte` 参数。将函数签名与 SQL 改为(保持其余列不变,仅演示 ip_hll 的插入位置——实现者需把 ip_hll 加进现有 INSERT 的列与值):

```go
func (s *Store) WriteDailyCounts(date int, c DailyCounts, uvHLL, ipHLL []byte, degraded bool) error {
	// ... 现有 INSERT OR REPLACE INTO daily_stats(date,pv,...,uv_hll,quality_flag)
	// 改为 daily_stats(date,pv,...,uv_hll,ip_hll,quality_flag),VALUES 相应加一个 ?,
	// 参数列表在 uvHLL 后插入 ipHLL。写入仍通过现有的 s.writes 单写通道(照原实现的落盘方式)。
}
```

新增 `QueryIPRange`(照抄 `QueryUVRange` 结构,改列名为 `ip_hll`):

```go
func (s *Store) QueryIPRange(startDate, endDate int) (uint64, error) {
	rows, err := s.db.Query(`SELECT ip_hll FROM daily_stats WHERE date>=? AND date<=? AND ip_hll IS NOT NULL`, startDate, endDate)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	merged := hyperloglog.New14()
	any := false
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return 0, err
		}
		if len(blob) == 0 {
			continue
		}
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(blob); err != nil {
			continue
		}
		if err := merged.Merge(sk); err != nil {
			return 0, err
		}
		any = true
	}
	if !any {
		return 0, rows.Err()
	}
	return merged.Estimate(), rows.Err()
}
```

> 实现细节:`WriteDailyCounts` 现有实现应通过 `s.writes` 通道落盘(与 `WriteMinute` 一致)。加 `ip_hll` 时保持同一落盘路径,勿绕过单写协程。

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -v`
Expected: PASS。此时全仓会因 `WriteDailyCounts` 签名变更而在 `cmd/monitor/main.go` 编译失败——**下一个 Task 3 修复调用点**;本 step 只需 `internal/storage` 包测试通过。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/storage/stats.go internal/storage/iprange_test.go
git commit -m "feat(storage): WriteDailyCounts 写 ip_hll + QueryIPRange 跨日去重"
```

---

## Task 3: 聚合器 `dayIPSketch` + `OnDay` 带 ipHLL + 落盘联动

**Files:**
- Modify: `internal/aggregate/sharded.go`(`siteAgg` 19-25、`AddRecord` 61-76、`Flush` 109-121、`OnDay` 34/47/134-138)
- Modify: `cmd/monitor/main.go`(`OnDay` 注册 296-312)
- Test: `internal/aggregate/dayip_test.go`(Create)

**Interfaces:**
- Consumes: `enrich.Record.RealIP`;Task 2 的 `WriteDailyCounts(date, c, uvHLL, ipHLL, degraded)`。
- Produces: `func (s *Sharded) OnDay(cb func(site int64, date int, uvHLL, ipHLL []byte))`(**签名变更**:回调加 `ipHLL []byte`)。`siteAgg` 新增 `dayIPSketch *hyperloglog.Sketch`。

**背景:** `AddRecord` 的 default 分支(真人访问)已 `sa.daySketch.Insert(key)`;需并行维护 `dayIPSketch.Insert([]byte(r.RealIP))`。`Flush` 跨天时 `MarshalBinary` daySketch 落盘,需同时 marshal dayIPSketch 一并回调。

- [ ] **Step 1: 写失败测试**

```go
// internal/aggregate/dayip_test.go
package aggregate

import (
	"sync"
	"testing"
	"time"

	"or-monitor/internal/enrich"
	"github.com/axiomhq/hyperloglog"
)

func TestOnDayCarriesIPSketch(t *testing.T) {
	resolve := func(int64) (MinuteWriter, error) {
		return writerFunc(func(MinuteRow) error { return nil }), nil
	}
	s := NewAggregatorSharded(time.UTC, 1000, resolve)

	var mu sync.Mutex
	var ipEstimate uint64
	s.OnDay(func(site int64, date int, uvHLL, ipHLL []byte) {
		mu.Lock()
		defer mu.Unlock()
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(ipHLL); err != nil {
			t.Errorf("ipHLL unmarshal: %v", err)
			return
		}
		ipEstimate = sk.Estimate()
	})

	base := time.Date(2026, 7, 17, 3, 4, 0, 0, time.UTC)
	// 两个真人、不同 IP(需 SpiderState=Human 且 Device!=Bot,即默认 0 值即可)
	s.AddRecord(enrich.Record{SiteID: 1, RealIP: "1.1.1.1", Fingerprint: "a", Status: 200, TSms: base.UnixMilli()})
	s.AddRecord(enrich.Record{SiteID: 1, RealIP: "2.2.2.2", Fingerprint: "b", Status: 200, TSms: base.UnixMilli()})

	s.Flush(base.Add(24*time.Hour + time.Minute)) // 跨天触发 OnDay
	mu.Lock()
	defer mu.Unlock()
	if ipEstimate != 2 {
		t.Fatalf("ip HLL estimate=%d, 期望 2", ipEstimate)
	}
}
```

> `writerFunc` 已在 `internal/aggregate/sharded_test.go` 定义(同包可直接用)。

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/aggregate/ -run TestOnDayCarriesIPSketch -v`
Expected: FAIL(`OnDay` 回调签名不符,编译错误)。

- [ ] **Step 3: 实现**

`siteAgg` 加字段(sharded.go:19-25):
```go
type siteAgg struct {
	dayDate     int
	daySketch   *hyperloglog.Sketch
	dayIPSketch *hyperloglog.Sketch
	hourDate    int
	hour        int
	hourSketch  *hyperloglog.Sketch
}
```

`OnDay` 字段与方法(sharded.go:34/47):
```go
onDay func(int64, int, []byte, []byte)

func (s *Sharded) OnDay(cb func(int64, int, []byte, []byte)) { s.onDay = cb }
```

`AddRecord` 里初始化与插入(sharded.go:61-76 附近):新建 `siteAgg` 时补 `dayIPSketch: hyperloglog.New14()`;在已有 `sa.daySketch.Insert(key)` 后加 `sa.dayIPSketch.Insert([]byte(r.RealIP))`。注意 IP 插入必须与 UV 同在"真人"分支(即现有 `sa.daySketch.Insert(key)` 所在位置),保持口径一致。

`Flush` 落盘(sharded.go:109-121)——在 marshal daySketch 处并 marshal ipSketch:
```go
	if sa.dayDate != 0 && sa.dayDate < nowDate {
		ub, _ := sa.daySketch.MarshalBinary()
		ib, _ := sa.dayIPSketch.MarshalBinary()
		days = append(days, dayEv{site: site, date: sa.dayDate, uv: ub, ip: ib})
		sa.daySketch = hyperloglog.New14()
		sa.dayIPSketch = hyperloglog.New14()
		sa.dayDate = 0
	}
```
`dayEv` 结构体(在 sharded.go 内)加 `ip []byte` 字段(原有 `bytes` 字段建议改名 `uv`;若沿用 `bytes` 则回调处相应引用)。回调触发处(sharded.go:134-138):
```go
	if s.onDay != nil {
		for _, d := range days {
			s.onDay(d.site, d.date, d.uv, d.ip)
		}
	}
```

`cmd/monitor/main.go` 的 `OnDay` 注册(296-312)改为:
```go
agg.OnDay(func(site int64, date int, uvHLL, ipHLL []byte) {
	day0, day1 := dayBounds(loc, date)
	if dd, err := mgr.Detail(site, day0); err == nil {
		if c, e := dd.DayCategoryCounts(day0, day1, cfg.SlowMs); e == nil {
			if st, e2 := mgr.Stats(site); e2 == nil {
				_ = st.WriteDailyCounts(date, c, uvHLL, ipHLL, false)
			}
		}
	}
})
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/aggregate/ ./internal/storage/ -v && go build ./...`
Expected: PASS 且全仓 `go build` 通过(main.go 调用点已修)。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/aggregate/sharded.go cmd/monitor/main.go internal/aggregate/dayip_test.go
git commit -m "feat(aggregate): 日级 IP HLL(dayIPSketch)落盘 + OnDay 携带 ipHLL"
```

---

## Task 4: `Sharded.TodayUVSketch` / `TodayIPSketch` 只读快照

**Files:**
- Modify: `internal/aggregate/sharded.go`
- Test: `internal/aggregate/snapshot_test.go`(Create)

**Interfaces:**
- Produces:
  - `func (s *Sharded) TodayUVSketch(site int64) []byte`
  - `func (s *Sharded) TodayIPSketch(site int64) []byte`
  返回当天内存 sketch 的 `MarshalBinary` 副本(克隆,不共享指针);该 site 无当天数据返回 `nil`。供 summary 当天回退 merge。

**背景:** summary 查"今日"时 `daily_stats` 尚无当天行,需读聚合器内存的 `daySketch`/`dayIPSketch`。`MarshalBinary` 天然产出独立字节副本,不与写协程共享内存;但读 `s.sites[site]` map 必须持 `s.mu` 锁(与 `AddRecord`/`Flush` 同锁)。

- [ ] **Step 1: 写失败测试**

```go
// internal/aggregate/snapshot_test.go
package aggregate

import (
	"testing"
	"time"

	"or-monitor/internal/enrich"
	"github.com/axiomhq/hyperloglog"
)

func TestTodaySketchSnapshot(t *testing.T) {
	resolve := func(int64) (MinuteWriter, error) {
		return writerFunc(func(MinuteRow) error { return nil }), nil
	}
	s := NewAggregatorSharded(time.UTC, 1000, resolve)
	base := time.Date(2026, 7, 18, 10, 0, 0, 0, time.UTC)
	s.AddRecord(enrich.Record{SiteID: 7, RealIP: "9.9.9.9", Fingerprint: "u1", Status: 200, TSms: base.UnixMilli()})
	s.AddRecord(enrich.Record{SiteID: 7, RealIP: "8.8.8.8", Fingerprint: "u2", Status: 200, TSms: base.UnixMilli()})

	uvB := s.TodayUVSketch(7)
	ipB := s.TodayIPSketch(7)
	if uvB == nil || ipB == nil {
		t.Fatal("快照为空")
	}
	uv := hyperloglog.New14()
	_ = uv.UnmarshalBinary(uvB)
	ip := hyperloglog.New14()
	_ = ip.UnmarshalBinary(ipB)
	if uv.Estimate() != 2 || ip.Estimate() != 2 {
		t.Fatalf("uv=%d ip=%d, 期望 2/2", uv.Estimate(), ip.Estimate())
	}
	// 无数据站点返回 nil
	if s.TodayUVSketch(999) != nil {
		t.Fatal("无数据站点应返回 nil")
	}
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/aggregate/ -run TestTodaySketchSnapshot -v`
Expected: FAIL(方法未定义)。

- [ ] **Step 3: 实现(sharded.go 追加)**

```go
// TodayUVSketch 返回该站当天 UV sketch 的独立字节副本(MarshalBinary),无数据返回 nil。
func (s *Sharded) TodayUVSketch(site int64) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	sa := s.sites[site]
	if sa == nil || sa.daySketch == nil {
		return nil
	}
	b, err := sa.daySketch.MarshalBinary()
	if err != nil {
		return nil
	}
	return b
}

// TodayIPSketch 返回该站当天 IP sketch 的独立字节副本,无数据返回 nil。
func (s *Sharded) TodayIPSketch(site int64) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	sa := s.sites[site]
	if sa == nil || sa.dayIPSketch == nil {
		return nil
	}
	b, err := sa.dayIPSketch.MarshalBinary()
	if err != nil {
		return nil
	}
	return b
}
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/aggregate/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/aggregate/sharded.go internal/aggregate/snapshot_test.go
git commit -m "feat(aggregate): TodayUVSketch/TodayIPSketch 当天只读快照"
```

---

## Task 5: `SumMinutesForDay`(整数指标当天回退)

**Files:**
- Modify: `internal/storage/stats.go`(参照 `SumMinutesForHour` 227-238)
- Test: `internal/storage/summinutesday_test.go`(Create)

**Interfaces:**
- Produces: `func (s *Store) SumMinutesForDay(date int) (DailyCounts, error)` —— 累加某天全部 `minute_stats`(不含 uv/ip)。

- [ ] **Step 1: 写失败测试**

```go
// internal/storage/summinutesday_test.go
package storage

import (
	"path/filepath"
	"testing"

	"or-monitor/internal/aggregate"
)

func TestSumMinutesForDay(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.WriteMinute(aggregate.MinuteRow{Date: 20240103, Hour: 1, Minute: 1, Requests: 5, PV: 4, SentBytes: 100, SpiderCount: 1})
	s.WriteMinute(aggregate.MinuteRow{Date: 20240103, Hour: 2, Minute: 2, Requests: 7, PV: 6, SentBytes: 200, SpiderCount: 2})
	c, err := s.SumMinutesForDay(20240103)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requests != 12 || c.PV != 10 || c.SentBytes != 300 || c.SpiderCount != 3 {
		t.Fatalf("bad sum: %+v", c)
	}
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -run TestSumMinutesForDay -v`
Expected: FAIL(未定义)。

- [ ] **Step 3: 实现(照 `SumMinutesForHour`,去掉 hour 过滤)**

```go
func (s *Store) SumMinutesForDay(date int) (DailyCounts, error) {
	var c DailyCounts
	err := s.db.QueryRow(`SELECT
	 COALESCE(sum(requests),0),COALESCE(sum(pv),0),COALESCE(sum(spider_count),0),COALESCE(sum(pending_count),0),
	 COALESCE(sum(bot_count),0),COALESCE(sum(sent_bytes),0),COALESCE(sum(recv_bytes),0),COALESCE(sum(slow_count),0),
	 COALESCE(sum(s2xx),0),COALESCE(sum(s3xx),0),COALESCE(sum(s404),0),COALESCE(sum(s4xx),0),
	 COALESCE(sum(s499),0),COALESCE(sum(s500),0),COALESCE(sum(s502),0),COALESCE(sum(s5xx),0)
	 FROM minute_stats WHERE date=?`, date).Scan(
		&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount, &c.SentBytes, &c.RecvBytes, &c.SlowCount,
		&c.S2xx, &c.S3xx, &c.S404, &c.S4xx, &c.S499, &c.S500, &c.S502, &c.S5xx)
	return c, err
}
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/storage/stats.go internal/storage/summinutesday_test.go
git commit -m "feat(storage): SumMinutesForDay 当天整数指标回退"
```

---

## Task 6: `TrendRow` 类型 + storage 三颗粒度查询

**Files:**
- Create: `internal/aggregate/trendrow.go`
- Modify: `internal/storage/stats.go`
- Test: `internal/storage/trendgran_test.go`(Create)

**Interfaces:**
- Produces:
  - `aggregate.TrendRow{ TS int64; PV, UV, Requests, Bytes, Spider int64 }`(json:`ts/pv/uv/requests/bytes/spider`)。
  - `func (s *Store) QueryHourlyRange(startDate, endDate int) ([]aggregate.MinuteRow, error)`(从 `hourly_stats`,`Minute` 置 0)。
  - `func (s *Store) QueryDailyRange(startDate, endDate int) ([]aggregate.MinuteRow, error)`(从 `daily_stats`,`Hour`/`Minute` 置 0,`UV` 取整数 `uv` 列)。
- Consumes: 现有 `QueryTrend`(minute 颗粒度,已存在)。

> 说明:三种颗粒度统一用 `aggregate.MinuteRow` 作为原始行载体(未用字段留 0);Task 9 的 `queryAdapter` 再把 `MinuteRow`(带 `Date/Hour/Minute`)经 `loc` 换算成 `TrendRow.TS`。补零由前端 ECharts 的 `time` 轴处理,storage 不补零。

- [ ] **Step 1: 建类型文件**

```go
// internal/aggregate/trendrow.go
package aggregate

// TrendRow 是跨颗粒度(分钟/小时/天)统一的趋势行,TS 为桶起始 Unix 秒。
type TrendRow struct {
	TS       int64 `json:"ts"`
	PV       int64 `json:"pv"`
	UV       int64 `json:"uv"`
	Requests int64 `json:"requests"`
	Bytes    int64 `json:"bytes"`
	Spider   int64 `json:"spider"`
}
```

- [ ] **Step 2: 写失败测试**

```go
// internal/storage/trendgran_test.go
package storage

import (
	"path/filepath"
	"testing"

	"or-monitor/internal/aggregate"
)

func TestQueryHourlyAndDailyRange(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// hourly:WriteHourly(date,hour,counts,uv)
	s.WriteHourly(20240104, 5, DailyCounts{Requests: 9, PV: 7, SentBytes: 500, SpiderCount: 2}, 6)
	hr, err := s.QueryHourlyRange(20240104, 20240104)
	if err != nil {
		t.Fatal(err)
	}
	if len(hr) != 1 || hr[0].Hour != 5 || hr[0].Requests != 9 || hr[0].UV != 6 || hr[0].SentBytes != 500 {
		t.Fatalf("hourly bad: %+v", hr)
	}

	// daily:WriteDailyCounts(date,counts,uvHLL,ipHLL,degraded)——uv 整数由 counts 无法带,需 daily_stats 的 uv 列
	// daily_stats 的整数 uv 列由 WriteDailyCounts 写入(现有实现把 counts + uv 估计写入);此处校验 requests/sent。
	s.WriteDailyCounts(20240104, DailyCounts{Requests: 20, PV: 15, SentBytes: 900, SpiderCount: 3}, nil, nil, false)
	dr, err := s.QueryDailyRange(20240104, 20240104)
	if err != nil {
		t.Fatal(err)
	}
	if len(dr) != 1 || dr[0].Requests != 20 || dr[0].SentBytes != 900 || dr[0].SpiderCount != 3 {
		t.Fatalf("daily bad: %+v", dr)
	}
}
```

> 注:若现有 `WriteDailyCounts` 不写整数 `uv` 列(只写 `uv_hll`),`QueryDailyRange` 的 `UV` 允许为 0——本测试不断言 daily 的 UV 整数值,只断言整数计数列。日级 UV 精确值由 `QueryUVRange`(HLL)提供,trend-day 的 UV 走 §5.6 精确口径,前端 day 颗粒度 UV 由 summary/uv 接口取,不依赖此行的 UV 字段。

- [ ] **Step 2b: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -run TestQueryHourlyAndDailyRange -v`
Expected: FAIL(方法未定义)。

- [ ] **Step 3: 实现**

```go
func (s *Store) QueryHourlyRange(startDate, endDate int) ([]aggregate.MinuteRow, error) {
	rows, err := s.db.Query(`SELECT date,hour,pv,uv,requests,spider_count,sent_bytes,recv_bytes,avg_take_ms,slow_count
	  FROM hourly_stats WHERE date>=? AND date<=? ORDER BY date,hour`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []aggregate.MinuteRow
	for rows.Next() {
		var r aggregate.MinuteRow
		if err := rows.Scan(&r.Date, &r.Hour, &r.PV, &r.UV, &r.Requests, &r.SpiderCount,
			&r.SentBytes, &r.RecvBytes, &r.AvgTakeMs, &r.SlowCount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) QueryDailyRange(startDate, endDate int) ([]aggregate.MinuteRow, error) {
	rows, err := s.db.Query(`SELECT date,pv,uv,requests,spider_count,sent_bytes,recv_bytes,avg_take_ms,slow_count
	  FROM daily_stats WHERE date>=? AND date<=? ORDER BY date`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []aggregate.MinuteRow
	for rows.Next() {
		var r aggregate.MinuteRow
		if err := rows.Scan(&r.Date, &r.PV, &r.UV, &r.Requests, &r.SpiderCount,
			&r.SentBytes, &r.RecvBytes, &r.AvgTakeMs, &r.SlowCount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
```

> 若现有 `daily_stats` 的整数 `uv` 列在 `WriteDailyCounts` 中确有写入,则 `QueryDailyRange` 的 `r.UV` 自然带出;否则为 0(不影响 P0,day 颗粒度 UV 走 HLL 接口)。列名以 §1.1 建表 SQL 为准(`hourly_stats`/`daily_stats` 均含 `pv,uv,requests,spider_count,sent_bytes,recv_bytes,avg_take_ms,slow_count`)。

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ ./internal/aggregate/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/aggregate/trendrow.go internal/storage/stats.go internal/storage/trendgran_test.go
git commit -m "feat: TrendRow 类型 + storage 小时/天颗粒度查询"
```

---

## Task 7: storage summary 支持(`DailyCountsRange` + `MergeUVInto` + `MergeIPInto`)

**Files:**
- Modify: `internal/storage/stats.go`
- Test: `internal/storage/summary_support_test.go`(Create)

**Interfaces:**
- Produces:
  - `func (s *Store) DailyCountsRange(startDate, endDate int) (DailyCounts, error)`(`daily_stats` 整数列区间求和)。
  - `func (s *Store) MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error`(把区间内 `uv_hll` 逐个 merge 进 `dst`)。
  - `func (s *Store) MergeIPInto(startDate, endDate int, dst *hyperloglog.Sketch) error`(同上,`ip_hll`)。
- Consumes: `github.com/axiomhq/hyperloglog`(已 import)。

> 这三者是跨站 summary 的地基:整数走 `DailyCountsRange`(历史日)+ 当天 `SumMinutesForDay`;去重走 `MergeUVInto`/`MergeIPInto`(历史日)+ 当天 `Today*Sketch`。跨站时对同一个 `dst` sketch 累积所有站点。

- [ ] **Step 1: 写失败测试**

```go
// internal/storage/summary_support_test.go
package storage

import (
	"path/filepath"
	"testing"

	"github.com/axiomhq/hyperloglog"
)

func TestSummarySupport(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	uvA := hyperloglog.New14()
	uvA.Insert([]byte("u1"))
	uvA.Insert([]byte("u2"))
	ba, _ := uvA.MarshalBinary()
	ipA := hyperloglog.New14()
	ipA.Insert([]byte("1.1.1.1"))
	ia, _ := ipA.MarshalBinary()
	s.WriteDailyCounts(20240201, DailyCounts{Requests: 10, PV: 8, SentBytes: 111, SpiderCount: 2}, ba, ia, false)
	s.WriteDailyCounts(20240202, DailyCounts{Requests: 5, PV: 4, SentBytes: 222, SpiderCount: 1}, nil, nil, false)

	c, err := s.DailyCountsRange(20240201, 20240202)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requests != 15 || c.PV != 12 || c.SentBytes != 333 || c.SpiderCount != 3 {
		t.Fatalf("range sum bad: %+v", c)
	}

	dstUV := hyperloglog.New14()
	if err := s.MergeUVInto(20240201, 20240202, dstUV); err != nil {
		t.Fatal(err)
	}
	if dstUV.Estimate() != 2 {
		t.Fatalf("uv merge=%d, 期望 2", dstUV.Estimate())
	}
	dstIP := hyperloglog.New14()
	if err := s.MergeIPInto(20240201, 20240202, dstIP); err != nil {
		t.Fatal(err)
	}
	if dstIP.Estimate() != 1 {
		t.Fatalf("ip merge=%d, 期望 1", dstIP.Estimate())
	}
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -run TestSummarySupport -v`
Expected: FAIL(未定义)。

- [ ] **Step 3: 实现**

```go
func (s *Store) DailyCountsRange(startDate, endDate int) (DailyCounts, error) {
	var c DailyCounts
	err := s.db.QueryRow(`SELECT
	 COALESCE(sum(requests),0),COALESCE(sum(pv),0),COALESCE(sum(spider_count),0),COALESCE(sum(pending_count),0),
	 COALESCE(sum(bot_count),0),COALESCE(sum(sent_bytes),0),COALESCE(sum(recv_bytes),0),COALESCE(sum(slow_count),0),
	 COALESCE(sum(s2xx),0),COALESCE(sum(s3xx),0),COALESCE(sum(s404),0),COALESCE(sum(s4xx),0),
	 COALESCE(sum(s499),0),COALESCE(sum(s500),0),COALESCE(sum(s502),0),COALESCE(sum(s5xx),0)
	 FROM daily_stats WHERE date>=? AND date<=?`, startDate, endDate).Scan(
		&c.Requests, &c.PV, &c.SpiderCount, &c.PendingCount, &c.BotCount, &c.SentBytes, &c.RecvBytes, &c.SlowCount,
		&c.S2xx, &c.S3xx, &c.S404, &c.S4xx, &c.S499, &c.S500, &c.S502, &c.S5xx)
	return c, err
}

func (s *Store) mergeHLLInto(col string, startDate, endDate int, dst *hyperloglog.Sketch) error {
	rows, err := s.db.Query(`SELECT `+col+` FROM daily_stats WHERE date>=? AND date<=? AND `+col+` IS NOT NULL`, startDate, endDate)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return err
		}
		if len(blob) == 0 {
			continue
		}
		sk := hyperloglog.New14()
		if err := sk.UnmarshalBinary(blob); err != nil {
			continue
		}
		if err := dst.Merge(sk); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error {
	return s.mergeHLLInto("uv_hll", startDate, endDate, dst)
}

func (s *Store) MergeIPInto(startDate, endDate int, dst *hyperloglog.Sketch) error {
	return s.mergeHLLInto("ip_hll", startDate, endDate, dst)
}
```

> `col` 为受控常量(`uv_hll`/`ip_hll`),无注入风险。

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/storage/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/storage/stats.go internal/storage/summary_support_test.go
git commit -m "feat(storage): DailyCountsRange + MergeUVInto/MergeIPInto(summary 地基)"
```

---

## Task 8: `detaildb.TopMethod`(method 维度 + int→verb 解码)

**Files:**
- Modify: `internal/detaildb/query.go`
- Test: `internal/detaildb/topmethod_test.go`(Create)

**Interfaces:**
- Produces: `func (d *DB) TopMethod(day0, day1 int64, limit int) ([]TopItem, error)` —— `GROUP BY method` 聚合,method 整数码解码为 verb,码 0 归 `"OTHER"`。
- Consumes: `access_log.method`(INTEGER,§1.1 确认存在)。

> 不能复用 `TopN` 的 dict-join(method 无 dict 表);单独写 `GROUP BY method`。解码表以 `enrich/record.go` 的 `methodCode` 为准:1=GET,2=POST,3=HEAD,4=PUT,5=DELETE,其余→OTHER。

- [ ] **Step 1: 写失败测试**

```go
// internal/detaildb/topmethod_test.go
package detaildb

import (
	"path/filepath"
	"testing"
)

func TestTopMethod(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "m.db"), DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// 直接插 access_log:3 条 GET(1)、1 条 POST(2)、1 条未知(9→OTHER)
	ins := func(ts int64, method int) {
		if _, e := d.conn().Exec(`INSERT INTO access_log(ts,method,status) VALUES(?,?,200)`, ts, method); e != nil {
			t.Fatal(e)
		}
	}
	ins(100, 1)
	ins(101, 1)
	ins(102, 1)
	ins(103, 2)
	ins(104, 9)
	items, err := d.TopMethod(0, 1000, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Value != "GET" || items[0].Count != 3 {
		t.Fatalf("bad top: %+v", items)
	}
	// 校验 OTHER 存在
	var hasOther bool
	for _, it := range items {
		if it.Value == "OTHER" && it.Count == 1 {
			hasOther = true
		}
	}
	if !hasOther {
		t.Fatalf("缺少 OTHER: %+v", items)
	}
}
```

> `d.conn()` 是 `detaildb` 包内私有方法(返回 `*sql.DB`),同包测试可用。

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/detaildb/ -run TestTopMethod -v`
Expected: FAIL(未定义)。

- [ ] **Step 3: 实现(query.go 追加)**

```go
var methodVerb = map[int]string{1: "GET", 2: "POST", 3: "HEAD", 4: "PUT", 5: "DELETE"}

func (d *DB) TopMethod(day0, day1 int64, limit int) ([]TopItem, error) {
	rows, err := d.db.Query(`SELECT method, count(*) c FROM access_log
	 WHERE ts>=? AND ts<? GROUP BY method ORDER BY c DESC LIMIT ?`, day0, day1, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopItem
	for rows.Next() {
		var code int
		var cnt int64
		if err := rows.Scan(&code, &cnt); err != nil {
			return nil, err
		}
		verb, ok := methodVerb[code]
		if !ok {
			verb = "OTHER"
		}
		out = append(out, TopItem{Value: verb, Count: cnt})
	}
	return out, rows.Err()
}
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/detaildb/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/detaildb/query.go internal/detaildb/topmethod_test.go
git commit -m "feat(detaildb): TopMethod(GROUP BY method + int→verb 解码)"
```

---

## Task 9: `internal/summaryquery` 新包 —— 单站/跨站汇总(当天回退 + HLL merge)

**Files:**
- Create: `internal/summaryquery/summaryquery.go`
- Test: `internal/summaryquery/summaryquery_test.go`(Create)

**Interfaces:**
- Consumes: Task 5 `SumMinutesForDay`、Task 7 `DailyCountsRange`/`MergeUVInto`/`MergeIPInto`(均在 `*storage.Store`);Task 4 `TodayUVSketch`/`TodayIPSketch`(在 `*aggregate.Sharded`);`github.com/axiomhq/hyperloglog`;`or-monitor/internal/storage`。
- Produces:
  - `summaryquery.Result{ PV, UV, IP, Requests, Bytes, Spider int64 }`
  - `summaryquery.StatStore` 接口(`*storage.Store` 满足)、`summaryquery.Snapshot` 接口(`*aggregate.Sharded` 满足)、`summaryquery.SiteStore{ ID int64; Store StatStore }`
  - `func Accumulate(site int64, st StatStore, snap Snapshot, start, end, today int, dstUV, dstIP *hyperloglog.Sketch) (pv, requests, bytes, spider int64, err error)`
  - `func SiteSummary(site int64, st StatStore, snap Snapshot, start, end, today int) (Result, error)`
  - `func CrossSummary(sites []SiteStore, snap Snapshot, start, end, today int) (Result, error)`

**背景(务必先懂):** 这是本仓已有 `internal/detailquery`(跨明细库 merge)的姊妹包,专做**聚合层跨站/当天回退**。取数分两段(§5.0):历史完整日读 `daily_stats`(整数走 `DailyCountsRange`、去重走 `MergeUVInto`/`MergeIPInto`);当天(`today ∈ [start,end]`)读 `SumMinutesForDay(today)` 的整数 + 内存 sketch 快照(`Today*Sketch`)。**关键不变量**:进程运行期内,`today` 这一天的 `daily_stats` 行尚未落盘(`OnDay` 仅在 `nowDate > D` 时写 D),故 `DailyCountsRange(start,end)`/`MergeUVInto(start,end)` 天然不含当天,加当天贡献不会重复计数(午夜翻转的极短窗口按 §5.0 容忍)。跨站对**同一对** `dstUV`/`dstIP` sketch 累积所有站点后再取基数(禁止整数相加 uv/ip)。

- [ ] **Step 1: 写失败测试**

```go
// internal/summaryquery/summaryquery_test.go
package summaryquery

import (
	"testing"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/storage"
)

// fakeStore 实现 StatStore:历史日给固定整数 + 两个 uv/ip sketch;当天整数单独给。
type fakeStore struct {
	hist          storage.DailyCounts // DailyCountsRange 返回
	today         storage.DailyCounts // SumMinutesForDay 返回
	histUV, histIP [][]byte           // 历史 daily sketch 序列
}

func (f *fakeStore) DailyCountsRange(_, _ int) (storage.DailyCounts, error) { return f.hist, nil }
func (f *fakeStore) SumMinutesForDay(_ int) (storage.DailyCounts, error)    { return f.today, nil }
func (f *fakeStore) MergeUVInto(_, _ int, dst *hyperloglog.Sketch) error    { return mergeAll(f.histUV, dst) }
func (f *fakeStore) MergeIPInto(_, _ int, dst *hyperloglog.Sketch) error    { return mergeAll(f.histIP, dst) }

func mergeAll(blobs [][]byte, dst *hyperloglog.Sketch) error {
	for _, b := range blobs {
		sk := hyperloglog.New14()
		if sk.UnmarshalBinary(b) == nil {
			_ = dst.Merge(sk)
		}
	}
	return nil
}

// fakeSnap 实现 Snapshot:当天 uv/ip 内存快照。
type fakeSnap struct{ uv, ip []byte }

func (f fakeSnap) TodayUVSketch(int64) []byte { return f.uv }
func (f fakeSnap) TodayIPSketch(int64) []byte { return f.ip }

func mkSketch(items ...string) []byte {
	sk := hyperloglog.New14()
	for _, s := range items {
		sk.Insert([]byte(s))
	}
	b, _ := sk.MarshalBinary()
	return b
}

func TestSiteSummaryTodayFallback(t *testing.T) {
	st := &fakeStore{
		hist:   storage.DailyCounts{PV: 100, Requests: 120, SentBytes: 1000, SpiderCount: 10},
		today:  storage.DailyCounts{PV: 5, Requests: 6, SentBytes: 50, SpiderCount: 1},
		histUV: [][]byte{mkSketch("u1", "u2", "u3")},
		histIP: [][]byte{mkSketch("1.1.1.1", "2.2.2.2")},
	}
	snap := fakeSnap{uv: mkSketch("u3", "u4"), ip: mkSketch("2.2.2.2", "3.3.3.3")}
	// today=20240110 落在 [20240101,20240110] 内 → 叠加当天
	r, err := SiteSummary(1, st, snap, 20240101, 20240110, 20240110)
	if err != nil {
		t.Fatal(err)
	}
	if r.PV != 105 || r.Requests != 126 || r.Bytes != 1050 || r.Spider != 11 {
		t.Fatalf("整数回退错: %+v", r)
	}
	if r.UV != 4 { // u1..u4 去重
		t.Fatalf("uv=%d 期望 4", r.UV)
	}
	if r.IP != 3 { // 1,2,3 去重
		t.Fatalf("ip=%d 期望 3", r.IP)
	}
}

func TestSiteSummaryNoTodayWhenOutOfRange(t *testing.T) {
	st := &fakeStore{
		hist:   storage.DailyCounts{PV: 100},
		today:  storage.DailyCounts{PV: 999}, // 不应被计入
		histUV: [][]byte{mkSketch("u1")},
	}
	// today=20240201 不在 [20240101,20240105] 内
	r, err := SiteSummary(1, st, fakeSnap{uv: mkSketch("zzz")}, 20240101, 20240105, 20240201)
	if err != nil {
		t.Fatal(err)
	}
	if r.PV != 100 || r.UV != 1 {
		t.Fatalf("越界不应叠加当天: %+v", r)
	}
}

func TestCrossSummaryMergesUV(t *testing.T) {
	a := &fakeStore{hist: storage.DailyCounts{PV: 10, Requests: 10}, histUV: [][]byte{mkSketch("x", "y")}, histIP: [][]byte{mkSketch("1.1.1.1")}}
	b := &fakeStore{hist: storage.DailyCounts{PV: 20, Requests: 20}, histUV: [][]byte{mkSketch("y", "z")}, histIP: [][]byte{mkSketch("2.2.2.2")}}
	snap := fakeSnap{} // 无当天
	r, err := CrossSummary([]SiteStore{{ID: 1, Store: a}, {ID: 2, Store: b}}, snap, 20240101, 20240105, 20231231)
	if err != nil {
		t.Fatal(err)
	}
	if r.PV != 30 || r.Requests != 30 {
		t.Fatalf("整数相加错: %+v", r)
	}
	if r.UV != 3 { // x,y,z merge 去重
		t.Fatalf("uv=%d 期望 3(禁止整数相加=4)", r.UV)
	}
	if r.IP != 2 {
		t.Fatalf("ip=%d 期望 2", r.IP)
	}
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/summaryquery/ -v`
Expected: FAIL(包/函数未定义,编译错误)。

- [ ] **Step 3: 实现**

```go
// internal/summaryquery/summaryquery.go
package summaryquery

import (
	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/storage"
)

// Result 是一站或跨站在某区间的汇总(整数指标 + 去重估计)。
type Result struct {
	PV, UV, IP, Requests, Bytes, Spider int64
}

// StatStore 是 summaryquery 需要的 storage.Store 子集(*storage.Store 满足)。
type StatStore interface {
	DailyCountsRange(startDate, endDate int) (storage.DailyCounts, error)
	SumMinutesForDay(date int) (storage.DailyCounts, error)
	MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error
	MergeIPInto(startDate, endDate int, dst *hyperloglog.Sketch) error
}

// Snapshot 提供当天内存 sketch 的只读副本(*aggregate.Sharded 满足)。
type Snapshot interface {
	TodayUVSketch(site int64) []byte
	TodayIPSketch(site int64) []byte
}

// SiteStore 绑定一个独立站点与其统计库。
type SiteStore struct {
	ID    int64
	Store StatStore
}

// Accumulate 把某站 [start,end] 的整数计数返回,并把 uv/ip 累积进 dstUV/dstIP。
// 当天(today ∈ [start,end])整数走 SumMinutesForDay、去重走内存快照(daily 尚未落盘)。
func Accumulate(site int64, st StatStore, snap Snapshot, start, end, today int,
	dstUV, dstIP *hyperloglog.Sketch) (pv, requests, bytes, spider int64, err error) {
	hist, err := st.DailyCountsRange(start, end)
	if err != nil {
		return
	}
	pv, requests, bytes, spider = hist.PV, hist.Requests, hist.SentBytes, hist.SpiderCount
	if err = st.MergeUVInto(start, end, dstUV); err != nil {
		return
	}
	if err = st.MergeIPInto(start, end, dstIP); err != nil {
		return
	}
	if today >= start && today <= end {
		var t storage.DailyCounts
		if t, err = st.SumMinutesForDay(today); err != nil {
			return
		}
		pv += t.PV
		requests += t.Requests
		bytes += t.SentBytes
		spider += t.SpiderCount
		if b := snap.TodayUVSketch(site); len(b) > 0 {
			sk := hyperloglog.New14()
			if sk.UnmarshalBinary(b) == nil {
				_ = dstUV.Merge(sk)
			}
		}
		if b := snap.TodayIPSketch(site); len(b) > 0 {
			sk := hyperloglog.New14()
			if sk.UnmarshalBinary(b) == nil {
				_ = dstIP.Merge(sk)
			}
		}
	}
	return
}

// SiteSummary 单站汇总。
func SiteSummary(site int64, st StatStore, snap Snapshot, start, end, today int) (Result, error) {
	dstUV, dstIP := hyperloglog.New14(), hyperloglog.New14()
	pv, req, by, sp, err := Accumulate(site, st, snap, start, end, today, dstUV, dstIP)
	if err != nil {
		return Result{}, err
	}
	return Result{PV: pv, UV: int64(dstUV.Estimate()), IP: int64(dstIP.Estimate()),
		Requests: req, Bytes: by, Spider: sp}, nil
}

// CrossSummary 跨站汇总:整数各站相加,uv/ip 对同一 sketch merge 后取基数。
func CrossSummary(sites []SiteStore, snap Snapshot, start, end, today int) (Result, error) {
	dstUV, dstIP := hyperloglog.New14(), hyperloglog.New14()
	var pv, req, by, sp int64
	for _, s := range sites {
		p, r, b, spd, err := Accumulate(s.ID, s.Store, snap, start, end, today, dstUV, dstIP)
		if err != nil {
			return Result{}, err
		}
		pv += p
		req += r
		by += b
		sp += spd
	}
	return Result{PV: pv, UV: int64(dstUV.Estimate()), IP: int64(dstIP.Estimate()),
		Requests: req, Bytes: by, Spider: sp}, nil
}
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/summaryquery/ -v && go build ./...`
Expected: PASS 且 `go build ./...` 干净(本包为新增,不破坏全仓)。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/summaryquery/summaryquery.go internal/summaryquery/summaryquery_test.go
git commit -m "feat(summaryquery): 单站/跨站汇总(当天回退 + HLL merge)"
```

---

## Task 10: `summaryquery.Rank`(站点排行 —— metric/order/limit)

**Files:**
- Modify: `internal/summaryquery/summaryquery.go`
- Test: `internal/summaryquery/rank_test.go`(Create)

**Interfaces:**
- Consumes: Task 9 的 `SiteSummary`、`SiteStore`、`Snapshot`、`Result`。
- Produces:
  - `summaryquery.RankItem{ ID int64; Result }`(内嵌 `Result`)
  - `func Rank(sites []SiteStore, snap Snapshot, metric string, start, end, today int, order string, limit int) ([]RankItem, error)`
  - metric ∈ `pv|uv|ip|requests|bytes|spider`(未知→`pv`);order ∈ `desc|asc`(未知→`desc`);`limit<=0` 表示全部。

- [ ] **Step 1: 写失败测试**

```go
// internal/summaryquery/rank_test.go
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
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/summaryquery/ -run TestRank -v`
Expected: FAIL(`Rank`/`RankItem` 未定义)。

- [ ] **Step 3: 实现(summaryquery.go 追加,顶部 import 增加 `"sort"`)**

```go
// RankItem 是排行榜一行(内嵌 Result)。
type RankItem struct {
	ID int64
	Result
}

// Rank 对各站 SiteSummary 后按 metric 排序,返回前 limit 项(limit<=0 全部)。
func Rank(sites []SiteStore, snap Snapshot, metric string, start, end, today int, order string, limit int) ([]RankItem, error) {
	items := make([]RankItem, 0, len(sites))
	for _, s := range sites {
		r, err := SiteSummary(s.ID, s.Store, snap, start, end, today)
		if err != nil {
			return nil, err
		}
		items = append(items, RankItem{ID: s.ID, Result: r})
	}
	val := func(r Result) int64 {
		switch metric {
		case "uv":
			return r.UV
		case "ip":
			return r.IP
		case "requests":
			return r.Requests
		case "bytes":
			return r.Bytes
		case "spider":
			return r.Spider
		default:
			return r.PV
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := val(items[i].Result), val(items[j].Result)
		if order == "asc" {
			return a < b
		}
		return a > b
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/summaryquery/ -v`
Expected: PASS(Task 9 + Task 10 全绿)。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/summaryquery/summaryquery.go internal/summaryquery/rank_test.go
git commit -m "feat(summaryquery): Rank(metric/order/limit 站点排行)"
```

---

## Task 11: `summaryquery.TrendSeries`(三颗粒度趋势 + 跨站桶累加 + day 精确 UV)

**Files:**
- Modify: `internal/summaryquery/summaryquery.go`(顶部 import 增加 `"time"`、`"or-monitor/internal/aggregate"`)
- Test: `internal/summaryquery/trend_test.go`(Create)

**Interfaces:**
- Consumes: Task 6 `aggregate.TrendRow`、`*storage.Store` 的 `QueryTrend`/`QueryHourlyRange`/`QueryDailyRange`、Task 7 `MergeUVInto`;`hyperloglog`。
- Produces:
  - `summaryquery.TrendSource` 接口(`*storage.Store` 满足)、`summaryquery.TrendSite{ ID int64; Src TrendSource }`
  - `func TrendSeries(loc *time.Location, sites []TrendSite, granularity string, start, end int) ([]aggregate.TrendRow, bool, error)`
  - granularity ∈ `minute|hour|day`(未知→`minute`);返回 `(rows, approximate, err)`,`rows` 按 `TS` 升序,**不补零**(前端 ECharts time 轴补)。
  - `approximate`:`len(sites)>1 && granularity!="day"`(跨站 minute/hour 的 uv 只能整数相加);其余 `false`。

**背景:** §5.3/§5.6。数据源:minute→`QueryTrend`、hour→`QueryHourlyRange`、day→`QueryDailyRange`(均返回 `[]aggregate.MinuteRow`)。跨站按 `TS` 桶累加整数;**跨站 + day** 的 UV 覆盖为逐日 `MergeUVInto(date,date)` across sites 的精确基数(§9.1 验收要求 all/trend-day 精确)。单站任意颗粒度 uv 用行内整数估计。

- [ ] **Step 1: 写失败测试**

```go
// internal/summaryquery/trend_test.go
package summaryquery

import (
	"testing"
	"time"

	"github.com/axiomhq/hyperloglog"
	"or-monitor/internal/aggregate"
)

// fakeTrendSrc 按 granularity 分别返回预置行;day 的 uv 精确 merge 用 dailyUV(按 date)。
type fakeTrendSrc struct {
	minute, hourly, daily []aggregate.MinuteRow
	dailyUV               map[int][][]byte // date → sketch 序列
}

func (f *fakeTrendSrc) QueryTrend(_, _ int) ([]aggregate.MinuteRow, error)       { return f.minute, nil }
func (f *fakeTrendSrc) QueryHourlyRange(_, _ int) ([]aggregate.MinuteRow, error) { return f.hourly, nil }
func (f *fakeTrendSrc) QueryDailyRange(_, _ int) ([]aggregate.MinuteRow, error)  { return f.daily, nil }
func (f *fakeTrendSrc) MergeUVInto(start, _ int, dst *hyperloglog.Sketch) error {
	for _, b := range f.dailyUV[start] { // 测试里 start==end==date
		sk := hyperloglog.New14()
		if sk.UnmarshalBinary(b) == nil {
			_ = dst.Merge(sk)
		}
	}
	return nil
}

func TestTrendSingleSiteMinuteTS(t *testing.T) {
	src := &fakeTrendSrc{minute: []aggregate.MinuteRow{
		{Date: 20240103, Hour: 1, Minute: 5, PV: 3, Requests: 4, SentBytes: 40, UV: 2},
		{Date: 20240103, Hour: 1, Minute: 6, PV: 1, Requests: 1, SentBytes: 10, UV: 1},
	}}
	rows, approx, err := TrendSeries(time.UTC, []TrendSite{{ID: 1, Src: src}}, "minute", 20240103, 20240103)
	if err != nil {
		t.Fatal(err)
	}
	if approx {
		t.Fatal("单站不应 approximate")
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	wantTS := time.Date(2024, 1, 3, 1, 5, 0, 0, time.UTC).Unix()
	if rows[0].TS != wantTS || rows[0].PV != 3 || rows[0].Bytes != 40 || rows[0].UV != 2 {
		t.Fatalf("第一桶错: %+v", rows[0])
	}
}

func TestTrendCrossSiteMinuteApproximate(t *testing.T) {
	a := &fakeTrendSrc{minute: []aggregate.MinuteRow{{Date: 20240103, Hour: 1, Minute: 5, PV: 3, UV: 2}}}
	b := &fakeTrendSrc{minute: []aggregate.MinuteRow{{Date: 20240103, Hour: 1, Minute: 5, PV: 4, UV: 3}}}
	rows, approx, err := TrendSeries(time.UTC, []TrendSite{{ID: 1, Src: a}, {ID: 2, Src: b}}, "minute", 20240103, 20240103)
	if err != nil {
		t.Fatal(err)
	}
	if !approx {
		t.Fatal("跨站 minute 应 approximate=true")
	}
	if len(rows) != 1 || rows[0].PV != 7 || rows[0].UV != 5 { // uv 整数相加=5(近似)
		t.Fatalf("跨站桶累加错: %+v", rows)
	}
}

func TestTrendCrossSiteDayPreciseUV(t *testing.T) {
	date := 20240103
	a := &fakeTrendSrc{
		daily:   []aggregate.MinuteRow{{Date: date, PV: 10, UV: 2}},
		dailyUV: map[int][][]byte{date: {mkSketch("x", "y")}},
	}
	b := &fakeTrendSrc{
		daily:   []aggregate.MinuteRow{{Date: date, PV: 20, UV: 2}},
		dailyUV: map[int][][]byte{date: {mkSketch("y", "z")}},
	}
	rows, approx, err := TrendSeries(time.UTC, []TrendSite{{ID: 1, Src: a}, {ID: 2, Src: b}}, "day", date, date)
	if err != nil {
		t.Fatal(err)
	}
	if approx {
		t.Fatal("day 颗粒度不应 approximate")
	}
	if len(rows) != 1 || rows[0].PV != 30 {
		t.Fatalf("day 整数累加错: %+v", rows)
	}
	if rows[0].UV != 3 { // x,y,z merge 去重(而非 2+2=4)
		t.Fatalf("day all-uv 应精确=3, got %d", rows[0].UV)
	}
	wantTS := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC).Unix()
	if rows[0].TS != wantTS {
		t.Fatalf("day TS 错: %d 期望 %d", rows[0].TS, wantTS)
	}
}
```

> `mkSketch` 已在 `summaryquery_test.go`(同包)定义,可直接用。

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/summaryquery/ -run TestTrend -v`
Expected: FAIL(`TrendSeries`/`TrendSource`/`TrendSite` 未定义)。

- [ ] **Step 3: 实现(summaryquery.go 追加)**

```go
// TrendSource 是 trend 需要的 storage.Store 子集(*storage.Store 满足)。
type TrendSource interface {
	QueryTrend(startDate, endDate int) ([]aggregate.MinuteRow, error)       // minute
	QueryHourlyRange(startDate, endDate int) ([]aggregate.MinuteRow, error) // hour
	QueryDailyRange(startDate, endDate int) ([]aggregate.MinuteRow, error)  // day
	MergeUVInto(startDate, endDate int, dst *hyperloglog.Sketch) error      // day all-uv 精确
}

// TrendSite 绑定一个站点与其趋势数据源。
type TrendSite struct {
	ID  int64
	Src TrendSource
}

func rowTS(loc *time.Location, r aggregate.MinuteRow, gran string) int64 {
	y, m, d := r.Date/10000, (r.Date/100)%100, r.Date%100
	hh, mm := 0, 0
	switch gran {
	case "minute":
		hh, mm = r.Hour, r.Minute
	case "hour":
		hh = r.Hour
	}
	return time.Date(y, time.Month(m), d, hh, mm, 0, 0, loc).Unix()
}

func srcRows(src TrendSource, gran string, start, end int) ([]aggregate.MinuteRow, error) {
	switch gran {
	case "hour":
		return src.QueryHourlyRange(start, end)
	case "day":
		return src.QueryDailyRange(start, end)
	default:
		return src.QueryTrend(start, end)
	}
}

// TrendSeries 生成跨颗粒度趋势序列。len(sites)==1 为单站;>1 为跨站桶累加。
func TrendSeries(loc *time.Location, sites []TrendSite, gran string, start, end int) ([]aggregate.TrendRow, bool, error) {
	if gran != "hour" && gran != "day" {
		gran = "minute"
	}
	byTS := map[int64]*aggregate.TrendRow{}
	var order []int64
	for _, s := range sites {
		rows, err := srcRows(s.Src, gran, start, end)
		if err != nil {
			return nil, false, err
		}
		for _, r := range rows {
			ts := rowTS(loc, r, gran)
			tr := byTS[ts]
			if tr == nil {
				tr = &aggregate.TrendRow{TS: ts}
				byTS[ts] = tr
				order = append(order, ts)
			}
			tr.PV += int64(r.PV)
			tr.Requests += int64(r.Requests)
			tr.Bytes += int64(r.SentBytes)
			tr.Spider += int64(r.SpiderCount)
			tr.UV += int64(r.UV) // 单站精确;跨站 minute/hour 为整数相加(近似)
		}
	}
	approximate := len(sites) > 1 && gran != "day"
	if len(sites) > 1 && gran == "day" { // 跨站 day:UV 改为逐日 HLL merge(精确)
		for ts, tr := range byTS {
			t := time.Unix(ts, 0).In(loc)
			date := t.Year()*10000 + int(t.Month())*100 + t.Day()
			dst := hyperloglog.New14()
			for _, s := range sites {
				_ = s.Src.MergeUVInto(date, date, dst)
			}
			tr.UV = int64(dst.Estimate())
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]aggregate.TrendRow, 0, len(order))
	for _, ts := range order {
		out = append(out, *byTS[ts])
	}
	return out, approximate, nil
}
```

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/summaryquery/ -v && go build ./...`
Expected: PASS 且全仓 `go build` 干净。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/summaryquery/summaryquery.go internal/summaryquery/trend_test.go
git commit -m "feat(summaryquery): TrendSeries(三颗粒度桶累加 + day 精确 UV)"
```

---

## Task 12: realtime 重写 —— per-site 秒环 + 10 分钟活跃会话 + LRU

**Files:**
- Modify: `internal/realtime/realtime.go`(**新增** `Manager` 及相关类型/方法,**保留**现有 `Ring`/`Point`/`New`/`Add`/`Snapshot` 不动,以免破坏 `main.go` 编译;`Ring` 在 Task 14 删除)
- Test: `internal/realtime/manager_test.go`(Create)

**Interfaces:**
- Produces:
  - `realtime.SecPoint{ TS,Requests,QPS,AvgTakeMs,UpBytes,DownBytes int64 }`(json `ts/requests/qps/avg_take_ms/up_bytes/down_bytes`)
  - `realtime.MinutePoint{ TS,Users int64 }`(json `ts/users`)
  - `realtime.Active10m{ Minutes []MinutePoint; Total int64 }`(json `minutes/total`)
  - `realtime.View{ Seconds []SecPoint; Active10m Active10m }`(json `seconds/active_10m`)
  - `func NewManager(maxSites int) *Manager`(`maxSites<=0` 取 256)
  - `func (m *Manager) Add(site, tsUnix int64, takeMs int, upBytes, downBytes int64, sessionKey string)`
  - `func (m *Manager) Snapshot(site, nowUnix int64) View`(`site>0` 单站;`site<=0` 跨站合并)
- Consumes: 标准库 `container/list`、`sync`。**不 import `enrich`**(保持解耦,喂入用原始参数)。

**背景:** §5.4。现有 `Ring` 为单一全局环(忽略 site)。新 `Manager`:每站一个 60×1s 秒桶环(桶内累加 `requests/sumTake/up/down`)+ 10×1min 桶(各持 `map[string]struct{}` 会话集)。分桶以记录 `ts`(秒)为准,非 `time.Now()`。LRU 上限 `maxSites`,超出淘汰最久未写。`all` 合并:秒级 requests/up/down 相加、`avg_take_ms` 用 `Σsumtake/Σrequests` **重算**、活跃会话取并集。`sessionKey` 由 caller 传 `enrich.Record.Fingerprint`(§4「按 sid 精确去重」,Fingerprint 已含 sid/ip+ua+日期)。

- [ ] **Step 1: 写失败测试**

```go
// internal/realtime/manager_test.go
package realtime

import "testing"

func TestManagerPerSiteSeconds(t *testing.T) {
	m := NewManager(8)
	now := int64(1_700_000_000)
	// 同一秒 site=1 两条:take 10/30 → avg 20;up 5+7;down 100+200
	m.Add(1, now, 10, 5, 100, "s1")
	m.Add(1, now, 30, 7, 200, "s2")
	m.Add(2, now, 50, 0, 9, "sx") // 另一站,不应串
	v := m.Snapshot(1, now)
	if len(v.Seconds) != 60 {
		t.Fatalf("秒桶数=%d 期望 60", len(v.Seconds))
	}
	last := v.Seconds[len(v.Seconds)-1] // 最新一秒 = now
	if last.TS != now || last.Requests != 2 || last.QPS != 2 {
		t.Fatalf("最新秒错: %+v", last)
	}
	if last.AvgTakeMs != 20 || last.UpBytes != 12 || last.DownBytes != 300 {
		t.Fatalf("秒级聚合错: %+v", last)
	}
}

func TestManagerActive10mDedup(t *testing.T) {
	m := NewManager(8)
	now := int64(1_700_000_000)
	// 同一会话 s1 在两个不同分钟出现 → 并集只算 1;s2 出现 1 次
	m.Add(1, now-120, 5, 0, 0, "s1") // 2 分钟前
	m.Add(1, now, 5, 0, 0, "s1")     // 现在
	m.Add(1, now, 5, 0, 0, "s2")
	v := m.Snapshot(1, now)
	if len(v.Active10m.Minutes) != 10 {
		t.Fatalf("分钟桶数=%d 期望 10", len(v.Active10m.Minutes))
	}
	if v.Active10m.Total != 2 { // s1,s2 并集去重
		t.Fatalf("活跃合计=%d 期望 2", v.Active10m.Total)
	}
}

func TestManagerAllMergeRecomputesAvg(t *testing.T) {
	m := NewManager(8)
	now := int64(1_700_000_000)
	m.Add(1, now, 10, 1, 10, "a") // site1:1 req,take10
	m.Add(2, now, 30, 2, 20, "b") // site2:1 req,take30
	v := m.Snapshot(0, now)       // all
	last := v.Seconds[len(v.Seconds)-1]
	if last.Requests != 2 || last.UpBytes != 3 || last.DownBytes != 30 {
		t.Fatalf("all 秒级相加错: %+v", last)
	}
	if last.AvgTakeMs != 20 { // (10+30)/2,不是 (10+30)/1 也不是均值的均值
		t.Fatalf("all avg 应重算=20, got %d", last.AvgTakeMs)
	}
	if v.Active10m.Total != 2 {
		t.Fatalf("all 活跃并集=%d 期望 2", v.Active10m.Total)
	}
}

func TestManagerLRUEvicts(t *testing.T) {
	m := NewManager(2)
	now := int64(1_700_000_000)
	m.Add(1, now, 1, 0, 0, "a")
	m.Add(2, now, 1, 0, 0, "b")
	m.Add(3, now, 1, 0, 0, "c") // 触发淘汰最久未写的 site1
	if v := m.Snapshot(1, now); v.Seconds[len(v.Seconds)-1].Requests != 0 {
		t.Fatal("site1 应已被淘汰(空)")
	}
	if v := m.Snapshot(3, now); v.Seconds[len(v.Seconds)-1].Requests != 1 {
		t.Fatal("site3 应在")
	}
}
```

- [ ] **Step 2: 运行,确认失败**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/realtime/ -run TestManager -v`
Expected: FAIL(`NewManager`/`Manager`/`View` 未定义)。

- [ ] **Step 3: 实现(realtime.go 追加;顶部 import 改为 `import ("container/list"; "sync")`)**

```go
const (
	secBuckets = 60 // 60×1s
	minBuckets = 10 // 10×1min
)

type SecPoint struct {
	TS        int64 `json:"ts"`
	Requests  int64 `json:"requests"`
	QPS       int64 `json:"qps"`
	AvgTakeMs int64 `json:"avg_take_ms"`
	UpBytes   int64 `json:"up_bytes"`
	DownBytes int64 `json:"down_bytes"`
}
type MinutePoint struct {
	TS    int64 `json:"ts"`
	Users int64 `json:"users"`
}
type Active10m struct {
	Minutes []MinutePoint `json:"minutes"`
	Total   int64         `json:"total"`
}
type View struct {
	Seconds   []SecPoint `json:"seconds"`
	Active10m Active10m  `json:"active_10m"`
}

type secBucket struct {
	slot                        int64
	requests, sumTake, up, down int64
}
type minBucket struct {
	slot  int64
	users map[string]struct{}
}
type siteRing struct {
	secs [secBuckets]secBucket
	mins [minBuckets]minBucket
}

func newSiteRing() *siteRing {
	sr := &siteRing{}
	for i := range sr.mins {
		sr.mins[i].users = map[string]struct{}{}
	}
	return sr
}

func (sr *siteRing) add(tsUnix int64, takeMs int, up, down int64, sess string) {
	sb := &sr.secs[int(((tsUnix%secBuckets)+secBuckets)%secBuckets)]
	if sb.slot != tsUnix {
		*sb = secBucket{slot: tsUnix}
	}
	sb.requests++
	sb.sumTake += int64(takeMs)
	sb.up += up
	sb.down += down

	mslot := tsUnix / 60
	mb := &sr.mins[int(((mslot%minBuckets)+minBuckets)%minBuckets)]
	if mb.slot != mslot {
		mb.slot = mslot
		mb.users = map[string]struct{}{}
	}
	if sess != "" {
		mb.users[sess] = struct{}{}
	}
}

type entry struct {
	site int64
	ring *siteRing
}

type Manager struct {
	mu       sync.Mutex
	maxSites int
	sites    map[int64]*list.Element // Value=*entry
	lru      *list.List
}

func NewManager(maxSites int) *Manager {
	if maxSites <= 0 {
		maxSites = 256
	}
	return &Manager{maxSites: maxSites, sites: map[int64]*list.Element{}, lru: list.New()}
}

func (m *Manager) Add(site, tsUnix int64, takeMs int, up, down int64, sess string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	el := m.sites[site]
	if el == nil {
		if m.lru.Len() >= m.maxSites {
			if old := m.lru.Back(); old != nil {
				m.lru.Remove(old)
				delete(m.sites, old.Value.(*entry).site)
			}
		}
		el = m.lru.PushFront(&entry{site: site, ring: newSiteRing()})
		m.sites[site] = el
	} else {
		m.lru.MoveToFront(el)
	}
	el.Value.(*entry).ring.add(tsUnix, takeMs, up, down, sess)
}

func (m *Manager) Snapshot(site, nowUnix int64) View {
	m.mu.Lock()
	defer m.mu.Unlock()
	if site > 0 {
		el := m.sites[site]
		if el == nil {
			return emptyView(nowUnix)
		}
		return m.mergeRings(nowUnix, []*siteRing{el.Value.(*entry).ring})
	}
	rings := make([]*siteRing, 0, len(m.sites))
	for _, el := range m.sites {
		rings = append(rings, el.Value.(*entry).ring)
	}
	return m.mergeRings(nowUnix, rings)
}

// mergeRings 合并任意条 ring(单站即长度 1);avg_take_ms 用 Σsumtake/Σreq 重算。
func (m *Manager) mergeRings(nowUnix int64, rings []*siteRing) View {
	type acc struct{ req, sumTake, up, down int64 }
	secAcc := make([]acc, secBuckets)
	minUsers := make([]map[string]struct{}, minBuckets)
	for i := range minUsers {
		minUsers[i] = map[string]struct{}{}
	}
	union := map[string]struct{}{}
	nowMin := nowUnix / 60
	for _, sr := range rings {
		for i := 0; i < secBuckets; i++ {
			slot := nowUnix - int64(secBuckets-1-i)
			b := sr.secs[int(((slot%secBuckets)+secBuckets)%secBuckets)]
			if b.slot == slot {
				secAcc[i].req += b.requests
				secAcc[i].sumTake += b.sumTake
				secAcc[i].up += b.up
				secAcc[i].down += b.down
			}
		}
		for i := 0; i < minBuckets; i++ {
			slot := nowMin - int64(minBuckets-1-i)
			b := sr.mins[int(((slot%minBuckets)+minBuckets)%minBuckets)]
			if b.slot == slot {
				for k := range b.users {
					minUsers[i][k] = struct{}{}
					union[k] = struct{}{}
				}
			}
		}
	}
	secs := make([]SecPoint, secBuckets)
	for i := 0; i < secBuckets; i++ {
		slot := nowUnix - int64(secBuckets-1-i)
		p := SecPoint{TS: slot, Requests: secAcc[i].req, QPS: secAcc[i].req, UpBytes: secAcc[i].up, DownBytes: secAcc[i].down}
		if secAcc[i].req > 0 {
			p.AvgTakeMs = secAcc[i].sumTake / secAcc[i].req
		}
		secs[i] = p
	}
	mins := make([]MinutePoint, minBuckets)
	for i := 0; i < minBuckets; i++ {
		slot := nowMin - int64(minBuckets-1-i)
		mins[i] = MinutePoint{TS: slot * 60, Users: int64(len(minUsers[i]))}
	}
	return View{Seconds: secs, Active10m: Active10m{Minutes: mins, Total: int64(len(union))}}
}

func emptyView(nowUnix int64) View {
	secs := make([]SecPoint, secBuckets)
	for i := 0; i < secBuckets; i++ {
		secs[i] = SecPoint{TS: nowUnix - int64(secBuckets-1-i)}
	}
	nowMin := nowUnix / 60
	mins := make([]MinutePoint, minBuckets)
	for i := 0; i < minBuckets; i++ {
		mins[i] = MinutePoint{TS: (nowMin - int64(minBuckets-1-i)) * 60}
	}
	return View{Seconds: secs, Active10m: Active10m{Minutes: mins}}
}
```

> 注:现有 `Ring` 用 `import "sync"`。追加 `container/list` 后,原 `Ring` 代码不变仍可编译。`secBucket`/`minBucket` 等新名与 `Ring` 的 `bucket` 不冲突。

- [ ] **Step 4: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/realtime/ -v && go build ./...`
Expected: PASS(新 `TestManager*` + 原 `TestRing*` 全绿)且全仓 `go build` 干净(`Manager` 为新增,`main.go` 仍用旧 `Ring`)。

- [ ] **Step 5: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/realtime/realtime.go internal/realtime/manager_test.go
git commit -m "feat(realtime): per-site Manager(秒环 + 10 分钟活跃 + LRU),暂与 Ring 并存"
```

---

## Task 13: api 契约层 —— DTO + QuerySvc 扩展 + handler + 路由 + 更新既有 fakes

**Files:**
- Modify: `internal/api/api.go`
- Modify: `internal/api/api_site_test.go`(既有 `fakeQuery` 必须跟随接口变更)
- Test: `internal/api/api_report_test.go`(Create)

**Interfaces:**
- Consumes: Task 6 `aggregate.TrendRow`。
- Produces(全部在 `package api`):
  - 删除旧 `RealtimePoint`;新增 `RealtimeSecond`/`RealtimeMinute`/`RealtimeActive`/`RealtimeView`、`SummaryView`、`SiteRankItem`。
  - `QuerySvc` 接口变更:`Realtime(site int64) RealtimeView`(返回类型变);`TrendSite(site int64, granularity string, startDate, endDate int) ([]aggregate.TrendRow, bool, error)`(签名变);**新增** `Summary(site int64, startDate, endDate int) SummaryView`、`SitesRank(metric string, startDate, endDate int, order string, limit int) []SiteRankItem`。
  - 新 handler:`handleSummary`、`handleSitesRank`;改 `handleTrend`(带 `granularity` + `approximate`)、`handleRealtime`(返回 `RealtimeView`)。
  - 新路由:`/api/v1/stats/summary`、`/api/v1/sites/rank`。

**注意:** `site` 约定 —— 独立站 id≥1;`site=all` 经 `qI64` 解析为 0,`<=0` 即"全部站点"(与现有 `Realtime(0)`=全局一致)。此改动令 `cmd/monitor/main.go` 的 `queryAdapter` 不再满足 `QuerySvc` → **全仓 `go build` 会红,Task 14 修复**;本 Task 只需 `go test ./internal/api/` 绿(含更新后的既有测试)。

- [ ] **Step 1: 改 `QuerySvc` 接口 + DTO(api.go)**

删除旧 `RealtimePoint` 定义(第 101-105 行):
```go
type RealtimePoint struct {
	TS       int64 `json:"ts"`
	Requests int64 `json:"requests"`
	Bytes    int64 `json:"bytes"`
}
```
在其位置替换为新 DTO:
```go
type RealtimeSecond struct {
	TS        int64 `json:"ts"`
	Requests  int64 `json:"requests"`
	QPS       int64 `json:"qps"`
	AvgTakeMs int64 `json:"avg_take_ms"`
	UpBytes   int64 `json:"up_bytes"`
	DownBytes int64 `json:"down_bytes"`
}
type RealtimeMinute struct {
	TS    int64 `json:"ts"`
	Users int64 `json:"users"`
}
type RealtimeActive struct {
	Minutes []RealtimeMinute `json:"minutes"`
	Total   int64            `json:"total"`
}
type RealtimeView struct {
	Seconds   []RealtimeSecond `json:"seconds"`
	Active10m RealtimeActive   `json:"active_10m"`
}
type SummaryView struct {
	PV          int64 `json:"pv"`
	UV          int64 `json:"uv"`
	IP          int64 `json:"ip"`
	Requests    int64 `json:"requests"`
	Bytes       int64 `json:"bytes"`
	Spider      int64 `json:"spider"`
	Approximate bool  `json:"approximate"`
}
type SiteRankItem struct {
	ID       int64  `json:"id"`
	Host     string `json:"host"`
	PV       int64  `json:"pv"`
	UV       int64  `json:"uv"`
	IP       int64  `json:"ip"`
	Requests int64  `json:"requests"`
	Bytes    int64  `json:"bytes"`
	Spider   int64  `json:"spider"`
}
```

把 `QuerySvc` 接口(第 119-129 行)整体替换为:
```go
type QuerySvc interface {
	Top(site int64, kind string, startDate, endDate, limit int) ([]TopItem, bool)
	Logs(site int64, f LogQuery) []LogItem
	Clients(site int64, startDate, endDate int) ClientDist
	Regions(site int64, startDate, endDate, limit int) ([]RegionItem, bool)
	Spiders(site int64, startDate, endDate int) ([]SpiderItem, bool)
	Status(site int64, startDate, endDate int) (map[string]int64, bool)
	Realtime(site int64) RealtimeView
	TrendSite(site int64, granularity string, startDate, endDate int) ([]aggregate.TrendRow, bool, error)
	UVRange(site int64, startDate, endDate int) uint64
	Summary(site int64, startDate, endDate int) SummaryView
	SitesRank(metric string, startDate, endDate int, order string, limit int) []SiteRankItem
}
```

- [ ] **Step 2: 改/加 handler + 路由(api.go)**

在 `Handler()` 的 `api.HandleFunc` 段(第 178 行 `stats/trend` 附近)加两行路由:
```go
	api.HandleFunc("/api/v1/stats/summary", s.handleSummary)
	api.HandleFunc("/api/v1/sites/rank", s.handleSitesRank)
```
> 放在 `api.HandleFunc("/api/v1/sites/", s.handleSiteAction)` 之前或之后均可:`/sites/rank` 为精确匹配,优先于子树 `/sites/`。

把 `handleRealtime`(第 224-226 行)替换为:
```go
func (s *ShardedServer) handleRealtime(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.d.Query.Realtime(qI64(r, "site")))
}
```

把 `handleTrend`(第 228-235 行)替换为:
```go
func (s *ShardedServer) handleTrend(w http.ResponseWriter, r *http.Request) {
	gran := r.URL.Query().Get("granularity")
	if gran == "" {
		gran = "minute"
	}
	rows, approx, err := s.d.Query.TrendSite(qI64(r, "site"), gran, qInt(r, "start"), qInt(r, "end"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"rows": rows, "approximate": approx})
}
```

在 `handleTrend` 后新增两个 handler:
```go
func (s *ShardedServer) handleSummary(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.d.Query.Summary(qI64(r, "site"), qInt(r, "start"), qInt(r, "end")))
}

func (s *ShardedServer) handleSitesRank(w http.ResponseWriter, r *http.Request) {
	metric := r.URL.Query().Get("metric")
	if metric == "" {
		metric = "pv"
	}
	order := r.URL.Query().Get("order")
	if order == "" {
		order = "desc"
	}
	items := s.d.Query.SitesRank(metric, qInt(r, "start"), qInt(r, "end"), order, qInt(r, "limit"))
	writeJSON(w, map[string]any{"sites": items, "approximate": false})
}
```

- [ ] **Step 3: 更新既有 fakes(api_site_test.go)**

把 `fakeQuery` 的 `Realtime`/`TrendSite` 两方法(第 20-24 行)替换,并补 `Summary`/`SitesRank`:
```go
func (f *fakeQuery) Realtime(int64) RealtimeView { return RealtimeView{} }
func (f *fakeQuery) TrendSite(site int64, _ string, _, _ int) ([]aggregate.TrendRow, bool, error) {
	f.lastSite = site
	return []aggregate.TrendRow{{Requests: 1}}, false, nil
}
func (f *fakeQuery) Summary(int64, int, int) SummaryView { return SummaryView{} }
func (f *fakeQuery) SitesRank(string, int, int, string, int) []SiteRankItem { return nil }
```
> `TestTrendSiteParamAndSites`(第 78 行起)断言的是 `fq.lastSite==7` 与 code 200,签名变更后仍成立(handler 现多传一个 `granularity`,fake 忽略)。无需改该测试体。

- [ ] **Step 4: 写新 handler 测试**

```go
// internal/api/api_report_test.go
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
	gotGran   string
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
	s, tok := newShardedTest(&fq.fakeQuery)
	s = NewSharded(Deps{Query: fq, Sites: fakeSites{}, Auth: &fakeAuthT{tok: tok}, Health: fakeHealth{}, Web: http.NotFoundHandler()})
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
```

> `reportQuery` 内嵌 `fakeQuery` 复用其余方法(Top/Logs/…),仅覆写 Summary/SitesRank/TrendSite。`newShardedTest` 已在 `api_site_test.go` 定义。

- [ ] **Step 5: 运行,确认通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go test ./internal/api/ -v`
Expected: PASS(原 `api_test.go`/`api_site_test.go` + 新 `api_report_test.go` 全绿)。全仓 `go build ./...` 此时**预期红**(main.go 的 `queryAdapter` 未实现新接口)——Task 14 修。

- [ ] **Step 6: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add internal/api/api.go internal/api/api_site_test.go internal/api/api_report_test.go
git commit -m "feat(api): summary/rank 端点 + trend granularity + realtime view 契约"
```

---

## Task 14: main 合拢 —— queryAdapter 实现新 QuerySvc + realtime 切换 + agg 注入 + 删除旧 Ring

**Files:**
- Modify: `cmd/monitor/main.go`(`queryAdapter` 结构与方法、`main()` 装配、worker 喂入)
- Modify: `internal/realtime/realtime.go`(删除旧 `Ring`/`Point`/`New`/`Add`/`Snapshot`)
- Modify: `internal/realtime/realtime_test.go`(删除旧 `TestRing*`,该文件可整体删除)

**Interfaces:**
- Consumes: Task 9-11 `summaryquery.*`;Task 12 `realtime.Manager`/`NewManager`/`View`;Task 4 `agg.TodayUVSketch/TodayIPSketch`;Task 13 的 `api.QuerySvc`(新签名)。
- Produces: 全仓 `go build ./...`、`go vet ./...` 干净,`go test ./...` 全绿。这是把 Task 9-13 接进运行时的**合拢任务**。

**背景:** Task 13 后 `queryAdapter` 不满足 `QuerySvc`;本任务实现 `Summary`/`SitesRank`(经 `summaryquery`)、改 `TrendSite`(带 granularity,经 `summaryquery.TrendSeries`)、改 `Realtime`(映射 `realtime.View`→`api.RealtimeView`),给 `queryAdapter` 加 `agg *aggregate.Sharded` 字段(供当天 sketch 快照);`realtime.New(5,60)`→`realtime.NewManager(256)`、worker 里 `rt.Add` 改为全字段喂入(以 `rec.TSms/1000` 分桶、`rec.Fingerprint` 作会话键);最后删除旧 `Ring`。`site<=0`=全部站点,跨站遍历 `meta.ListSites(1)`。

- [ ] **Step 1: 改 `queryAdapter` 结构 + import(main.go)**

`import` 块(第 15-38 行)增加一行:
```go
	"or-monitor/internal/summaryquery"
```

`queryAdapter` 结构(第 69-75 行)改为(`rt` 换类型、新增 `agg`):
```go
type queryAdapter struct {
	mgr  *dbmanager.Manager
	meta *metadb.DB
	rules *spiderrule.Set
	rt   *realtime.Manager
	agg  *aggregate.Sharded
	loc  *time.Location
}
```

在 `dayBounds`(第 61-65 行)后新增当天整数换算助手:
```go
// todayInt 返回配置时区下的今天(YYYYMMDD),口径与 aggregate.dateOf 一致。
func (q queryAdapter) todayInt() int {
	d := time.Now().In(q.loc)
	return d.Year()*10000 + int(d.Month())*100 + d.Day()
}

// indepSites 枚举独立站点(status=1)及其统计库,并返回 id→host。
func (q queryAdapter) indepSites() ([]summaryquery.SiteStore, map[int64]string) {
	list, err := q.meta.ListSites(1)
	if err != nil {
		log.Printf("indepSites: %v", err)
		return nil, nil
	}
	stores := make([]summaryquery.SiteStore, 0, len(list))
	hosts := make(map[int64]string, len(list))
	for _, s := range list {
		st, err := q.mgr.Stats(s.ID)
		if err != nil {
			continue
		}
		stores = append(stores, summaryquery.SiteStore{ID: s.ID, Store: st})
		hosts[s.ID] = s.Host
	}
	return stores, hosts
}
```

- [ ] **Step 2: 改 `Realtime` + `TrendSite`,新增 `Summary`/`SitesRank`(main.go)**

把 `Realtime`(第 147-154 行)替换为:
```go
func (q queryAdapter) Realtime(site int64) api.RealtimeView {
	v := q.rt.Snapshot(site, time.Now().Unix())
	secs := make([]api.RealtimeSecond, len(v.Seconds))
	for i, p := range v.Seconds {
		secs[i] = api.RealtimeSecond{TS: p.TS, Requests: p.Requests, QPS: p.QPS,
			AvgTakeMs: p.AvgTakeMs, UpBytes: p.UpBytes, DownBytes: p.DownBytes}
	}
	mins := make([]api.RealtimeMinute, len(v.Active10m.Minutes))
	for i, m := range v.Active10m.Minutes {
		mins[i] = api.RealtimeMinute{TS: m.TS, Users: m.Users}
	}
	return api.RealtimeView{Seconds: secs, Active10m: api.RealtimeActive{Minutes: mins, Total: v.Active10m.Total}}
}
```

把 `TrendSite`(第 156-162 行)替换为(带 granularity,经 summaryquery):
```go
func (q queryAdapter) TrendSite(site int64, granularity string, start, end int) ([]aggregate.TrendRow, bool, error) {
	var sites []summaryquery.TrendSite
	if site > 0 {
		st, err := q.mgr.Stats(site)
		if err != nil {
			return nil, false, err
		}
		sites = []summaryquery.TrendSite{{ID: site, Src: st}}
	} else {
		list, err := q.meta.ListSites(1)
		if err != nil {
			return nil, false, err
		}
		for _, s := range list {
			if st, e := q.mgr.Stats(s.ID); e == nil {
				sites = append(sites, summaryquery.TrendSite{ID: s.ID, Src: st})
			}
		}
	}
	return summaryquery.TrendSeries(q.loc, sites, granularity, start, end)
}
```

在 `UVRange`(第 164-176 行)后新增 `Summary`/`SitesRank`:
```go
func (q queryAdapter) Summary(site int64, start, end int) api.SummaryView {
	today := q.todayInt()
	var r summaryquery.Result
	var err error
	if site > 0 {
		st, e := q.mgr.Stats(site)
		if e != nil {
			log.Printf("summary stats: %v", e)
			return api.SummaryView{}
		}
		r, err = summaryquery.SiteSummary(site, st, q.agg, start, end, today)
	} else {
		stores, _ := q.indepSites()
		r, err = summaryquery.CrossSummary(stores, q.agg, start, end, today)
	}
	if err != nil {
		log.Printf("summary: %v", err)
		return api.SummaryView{}
	}
	return api.SummaryView{PV: r.PV, UV: r.UV, IP: r.IP, Requests: r.Requests,
		Bytes: r.Bytes, Spider: r.Spider, Approximate: false}
}

func (q queryAdapter) SitesRank(metric string, start, end int, order string, limit int) []api.SiteRankItem {
	today := q.todayInt()
	stores, hosts := q.indepSites()
	items, err := summaryquery.Rank(stores, q.agg, metric, start, end, today, order, limit)
	if err != nil {
		log.Printf("rank: %v", err)
		return nil
	}
	out := make([]api.SiteRankItem, 0, len(items))
	for _, it := range items {
		out = append(out, api.SiteRankItem{ID: it.ID, Host: hosts[it.ID],
			PV: it.PV, UV: it.UV, IP: it.IP, Requests: it.Requests, Bytes: it.Bytes, Spider: it.Spider})
	}
	return out
}
```

> `*storage.Store` 满足 `summaryquery.StatStore`/`TrendSource`;`*aggregate.Sharded` 满足 `summaryquery.Snapshot`。类型不符会在 `go build` 报错,即验证接口契合。

- [ ] **Step 3: 改 main() 装配 + worker 喂入(main.go)**

把 `rt := realtime.New(5, 60)`(第 319 行)替换为:
```go
	rt := realtime.NewManager(256)
```

把 worker 循环里 `rt.Add(time.Now().Unix(), rec.SentBytes)`(第 360 行)替换为:
```go
							rt.Add(rec.SiteID, rec.TSms/1000, rec.TakeMs, rec.RecvBytes, rec.SentBytes, rec.Fingerprint)
```

把 `api.NewSharded` 的 `Query:` 装配(第 376 行)替换为(注入 `agg`):
```go
		Query:  queryAdapter{mgr: mgr, meta: meta, rules: rules, rt: rt, agg: agg, loc: loc},
```

- [ ] **Step 4: 删除旧 `Ring`(realtime.go + 测试)**

删除 `internal/realtime/realtime.go` 中的旧类型与方法:`Point`(第 5-9 行)、`bucket`(第 11-15 行)、`Ring`(第 17-22 行)、`New`(第 24-26 行)、`(r *Ring) Add`(第 28-41 行)、`(r *Ring) Snapshot`(第 43-63 行)。保留 Task 12 新增的 `Manager` 及其类型。删除后文件顶部 `import` 仅需 `container/list` 与 `sync`(仍都在用)。

删除旧测试文件:
```bash
rm internal/realtime/realtime_test.go
```
> 该文件仅测 `Ring`;`Manager` 由 `manager_test.go`(Task 12)覆盖。

- [ ] **Step 5: 运行,确认全仓通过**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor && go build ./... && go vet ./... && go test ./...`
Expected: 全部通过。`go build`/`go vet` 无输出即干净;`go test ./...` 全绿(含 storage/aggregate/summaryquery/realtime/api)。

- [ ] **Step 6: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add cmd/monitor/main.go internal/realtime/realtime.go
git rm internal/realtime/realtime_test.go
git commit -m "feat: 接入 summaryquery + per-site realtime,queryAdapter 实现新 QuerySvc"
```

---

## Task 15: 前端骨架 —— naive-ui 依赖 + 全局 store + AppShell + router + api.js

**Files:**
- Modify: `web/package.json`(加 `naive-ui` 依赖)
- Create: `web/src/store.js`
- Modify: `web/src/main.js`、`web/src/App.vue`、`web/src/router.js`、`web/src/api.js`

**Interfaces:**
- Produces:
  - `store.js`:`useAppState()` 返回 `reactive({ site, start, end })`;`setSite(s)`、`setRange(s,e)`、`dayInt(offset)`。
  - `api.js`:新增 `summary(site,s,e)`、`sitesRank(metric,s,e,order,limit)`;`trend` 扩展第 4 参 `gran`。
  - `App.vue`:naive-ui 外壳(`n-config-provider` 暗色 + `n-layout` + 站点下拉 + 时间范围),`provide('showError')`。
  - `router.js`:`/`→`OverviewAll`,`/site/:id`→`SiteDashboard`(旧 `Overview`/`Site` 由 Task 16 建立并在此路由)。
- Consumes: 后端 Task 13 的 `/stats/summary`、`/sites/rank`、`/stats/trend?granularity=`。

**前端无测试框架:** 本任务与 Task 16 的验证 = `cd web && npm run build` 成功 + 手测。

- [ ] **Step 1: 装 naive-ui**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor/web
npm install naive-ui
```
确认 `package.json` 的 `dependencies` 出现 `"naive-ui"`(版本以 npm 解析为准,示例 `"^2.38.0"`)。若离线,手动加入后 `npm install`:
```json
  "dependencies": { "vue": "^3.4.0", "vue-router": "^4.3.0", "echarts": "^5.5.0", "naive-ui": "^2.38.0" },
```

- [ ] **Step 2: 建全局 store(store.js)**

```js
// web/src/store.js
import { reactive } from 'vue'

export function dayInt(offset = 0) {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()
}

// site: 'all' | 数字 id;start/end: YYYYMMDD 整数。默认今日、全部站点。
const state = reactive({ site: 'all', start: dayInt(0), end: dayInt(0) })

export function useAppState() { return state }
export function setSite(s) { state.site = s }
export function setRange(s, e) { state.start = s; state.end = e }
```

- [ ] **Step 3: 扩展 api.js**

在 `export const api = { ... }` 内,把现有 `trend` 一行替换为带 `gran`:
```js
  trend: (site, s, e, gran) => req(`/stats/trend?site=${site}&start=${s}&end=${e}&granularity=${gran || 'minute'}`),
```
并在 `trend` 附近新增两行:
```js
  summary: (site, s, e) => req(`/stats/summary?site=${site}&start=${s}&end=${e}`),
  sitesRank: (metric, s, e, order, limit) => req(`/sites/rank?metric=${metric}&start=${s}&end=${e}&order=${order || 'desc'}&limit=${limit || 0}`),
```
> `realtime(site)`、`top(site,kind,…)`、`status`/`clients` 等保持不变;`top(site,'method',…)` 直接可用(kind 已是参数)。

- [ ] **Step 4: 改 main.js 挂 naive-ui**

```js
// web/src/main.js
import { createApp } from 'vue'
import naive from 'naive-ui'
import App from './App.vue'
import router from './router.js'
createApp(App).use(router).use(naive).mount('#app')
```

- [ ] **Step 5: 改 router.js(总览/单站换新页)**

```js
// web/src/router.js
import { createRouter, createWebHashHistory } from 'vue-router'
import { getToken } from './api.js'

const routes = [
  { path: '/login', component: () => import('./views/Login.vue') },
  { path: '/', component: () => import('./views/OverviewAll.vue') },
  { path: '/site/:id', component: () => import('./views/SiteDashboard.vue') },
  { path: '/site/:id/logs', component: () => import('./views/Logs.vue') },
  { path: '/site/:id/errors', component: () => import('./views/Errors.vue') },
  { path: '/site/:id/spiders', component: () => import('./views/Spiders.vue') },
  { path: '/site/:id/visitors', component: () => import('./views/Visitors.vue') },
  { path: '/settings', component: () => import('./views/Settings.vue') },
]

const router = createRouter({ history: createWebHashHistory(), routes })
router.beforeEach((to) => {
  if (to.path !== '/login' && !getToken()) return '/login'
})
export default router
```
> `OverviewAll.vue`/`SiteDashboard.vue` 在 Task 16 创建;本任务先建其余(store/api/shell)。**Task 16 之前 `npm run build` 会因缺这两个文件失败**——故本任务的 build 校验放在 Step 7,先建两个占位组件让 build 通过。

- [ ] **Step 6: 建 AppShell(App.vue)**

```vue
<!-- web/src/App.vue -->
<template>
  <n-config-provider :theme="darkTheme">
    <n-message-provider>
      <n-layout has-sider style="min-height:100vh">
        <n-layout-sider bordered :width="200" content-style="padding:16px">
          <div style="font-weight:600;font-size:18px;margin-bottom:12px">or-monitor</div>
          <n-select v-model:value="siteSel" :options="siteOptions" size="small" @update:value="onSite" />
          <n-menu style="margin-top:12px" :value="menuKey" :options="menuOptions" @update:value="onMenu" />
        </n-layout-sider>
        <n-layout>
          <n-layout-header bordered style="padding:12px 24px;display:flex;gap:12px;align-items:center">
            <span style="color:#9aa4b2">时间范围</span>
            <n-select v-model:value="rangeSel" :options="rangeOptions" size="small" style="width:140px" @update:value="onRange" />
            <n-date-picker v-if="rangeSel === 'custom'" v-model:value="customRange" type="daterange" size="small" clearable @update:value="onCustom" />
          </n-layout-header>
          <n-layout-content content-style="padding:24px">
            <n-alert v-if="err" type="error" closable style="margin-bottom:16px" @close="err = ''">{{ err }}</n-alert>
            <router-view />
          </n-layout-content>
        </n-layout>
      </n-layout>
    </n-message-provider>
  </n-config-provider>
</template>

<script setup>
import { ref, onMounted, provide, watch } from 'vue'
import { darkTheme } from 'naive-ui'
import { useRoute, useRouter } from 'vue-router'
import { api } from './api.js'
import { useAppState, setSite, setRange, dayInt } from './store.js'

const state = useAppState()
const router = useRouter()
const route = useRoute()
const err = ref('')
provide('showError', (m) => { err.value = m })

const siteSel = ref('all')
const siteOptions = ref([{ label: '全部站点', value: 'all' }])
const menuKey = ref('overview')
const menuOptions = [
  { label: '总览', key: 'overview' },
  { label: '设置', key: 'settings' },
]
const rangeSel = ref('today')
const rangeOptions = [
  { label: '今日', value: 'today' },
  { label: '昨日', value: 'yesterday' },
  { label: '近 7 天', value: '7d' },
  { label: '近 30 天', value: '30d' },
  { label: '自定义', value: 'custom' },
]
const customRange = ref(null)

function onSite(v) {
  setSite(v)
  router.push(v === 'all' ? '/' : `/site/${v}`)
}
function onMenu(k) {
  menuKey.value = k
  if (k === 'overview') { siteSel.value = 'all'; setSite('all'); router.push('/') }
  if (k === 'settings') router.push('/settings')
}
function onRange(v) {
  if (v === 'today') setRange(dayInt(0), dayInt(0))
  else if (v === 'yesterday') setRange(dayInt(-1), dayInt(-1))
  else if (v === '7d') setRange(dayInt(-6), dayInt(0))
  else if (v === '30d') setRange(dayInt(-29), dayInt(0))
}
function onCustom(ts) {
  if (!ts) return
  const toInt = (ms) => { const d = new Date(ms); return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate() }
  setRange(toInt(ts[0]), toInt(ts[1]))
}

// 路由 → 下拉/菜单同步(浏览器前进后退、直接进 /site/:id)
watch(() => route.path, (p) => {
  if (p.startsWith('/site/')) { siteSel.value = route.params.id; menuKey.value = '' }
  else if (p === '/settings') menuKey.value = 'settings'
  else if (p === '/') { siteSel.value = 'all'; menuKey.value = 'overview' }
}, { immediate: true })

onMounted(async () => {
  try {
    const r = await api.sites()
    siteOptions.value = [{ label: '全部站点', value: 'all' },
      ...(r.sites || []).map((s) => ({ label: s.host, value: String(s.id) }))]
  } catch (e) { /* 未登录时 sites 会 401,由路由守卫处理 */ }
})
</script>
```
> 旧 App.vue 的全局 `<style>`(暗色 table/card 等)被 naive-ui 组件取代;Task 16 的两个新页用 naive-ui 组件,不依赖旧全局样式。旧样式移除不影响仍在用的 Logs/Errors/Spiders/Visitors/Settings(它们各自 scoped 或用极简内联)——如构建后这些页样式明显丢失,可在本文件保留原 `<style>` 的 `table/.card/.empty` 段(不与 naive-ui 冲突)。

- [ ] **Step 7: 建占位页让 build 通过(Task 16 会填充真正内容)**

```vue
<!-- web/src/views/OverviewAll.vue -->
<template><div>总览(Task 16 填充)</div></template>
<script setup></script>
```
```vue
<!-- web/src/views/SiteDashboard.vue -->
<template><div>单站(Task 16 填充)</div></template>
<script setup></script>
```

- [ ] **Step 8: 构建校验**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor/web && npm run build`
Expected: 构建成功(生成 `dist/`);naive-ui 被打包,无解析错误。

- [ ] **Step 9: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add web/package.json web/package-lock.json web/src/store.js web/src/main.js web/src/App.vue web/src/router.js web/src/api.js web/src/views/OverviewAll.vue web/src/views/SiteDashboard.vue
git commit -m "feat(web): naive-ui 外壳 + 全局 store + 站点/时间范围 + api 扩展"
```

---

## Task 16: 前端页与组件 —— MetricCard/TrendPanel/RealtimeMini/SiteRankTable + 两页 + 验收

**Files:**
- Modify: `web/src/store.js`(加 `shiftDateInt`)
- Create: `web/src/components/MetricCard.vue`、`TrendPanel.vue`、`RealtimeMini.vue`、`SiteRankTable.vue`
- Modify: `web/src/views/OverviewAll.vue`、`web/src/views/SiteDashboard.vue`(替换 Task 15 占位)
- 复用:`web/src/components/StatusDonut.vue`、`TopTable.vue`(不改)
- 删除:`web/src/views/Overview.vue`、`web/src/views/Site.vue`(已被替换,路由不再指向)

**Interfaces:**
- Consumes: Task 15 `store.js`(`useAppState`/`shiftDateInt`)、`api.js`(`summary`/`sitesRank`/`trend(gran)`/`realtime`/`top`);naive-ui 组件。
- Produces: `OverviewAll`(§3.2)、`SiteDashboard`(§3.3)满足验收 §9。

**环比口径(§4):** 前端对"当期"与"整体前移一天"各请求一次 `summary`;`prev = summary(shiftDateInt(start,-1), shiftDateInt(end,-1))`。趋势叠加前一天序列为虚线。

- [ ] **Step 1: store.js 加 `shiftDateInt`**

在 `web/src/store.js` 的 `dayInt` 后追加:
```js
// shiftDateInt 把 YYYYMMDD 整数按天数偏移(处理跨月/跨年)。
export function shiftDateInt(dateInt, days) {
  const y = Math.floor(dateInt / 10000)
  const m = Math.floor(dateInt / 100) % 100
  const d = dateInt % 100
  const dt = new Date(y, m - 1, d)
  dt.setDate(dt.getDate() + days)
  return dt.getFullYear() * 10000 + (dt.getMonth() + 1) * 100 + dt.getDate()
}
```

- [ ] **Step 2: MetricCard.vue**

```vue
<!-- web/src/components/MetricCard.vue -->
<template>
  <n-card size="small">
    <div style="color:#9aa4b2;font-size:13px">{{ label }}</div>
    <div style="font-size:24px;font-weight:600">{{ fmt(value) }}</div>
    <div v-if="prev !== null && prev !== undefined" :style="{ color: delta >= 0 ? '#48bb78' : '#f56565', fontSize: '12px' }">
      {{ delta >= 0 ? '▲' : '▼' }} {{ pct }}
    </div>
  </n-card>
</template>
<script setup>
import { computed } from 'vue'
const props = defineProps({ label: String, value: { type: Number, default: 0 }, prev: { type: Number, default: null } })
const delta = computed(() => (props.value || 0) - (props.prev || 0))
const pct = computed(() => {
  if (!props.prev) return props.value ? '—' : '0%'
  return ((delta.value / props.prev) * 100).toFixed(1) + '%'
})
function fmt(n) {
  n = n || 0
  if (n >= 1e9) return (n / 1e9).toFixed(1) + 'B'
  if (n >= 1e6) return (n / 1e6).toFixed(1) + 'M'
  if (n >= 1e3) return (n / 1e3).toFixed(1) + 'K'
  return String(n)
}
</script>
```

- [ ] **Step 3: TrendPanel.vue(指标 + 颗粒度 + 前一天虚线 + approximate 角标)**

```vue
<!-- web/src/components/TrendPanel.vue -->
<template>
  <n-card size="small">
    <div style="display:flex;gap:16px;align-items:center;margin-bottom:8px;flex-wrap:wrap">
      <n-radio-group v-model:value="metric" size="small" @update:value="load">
        <n-radio-button value="requests">请求</n-radio-button>
        <n-radio-button value="pv">PV</n-radio-button>
        <n-radio-button value="uv">UV</n-radio-button>
        <n-radio-button value="bytes">流量</n-radio-button>
        <n-radio-button value="spider">蜘蛛</n-radio-button>
      </n-radio-group>
      <n-radio-group v-model:value="gran" size="small" @update:value="load">
        <n-radio-button value="minute">分</n-radio-button>
        <n-radio-button value="hour">时</n-radio-button>
        <n-radio-button value="day">天</n-radio-button>
      </n-radio-group>
      <n-tag v-if="approximate" type="warning" size="small">UV 近似</n-tag>
    </div>
    <div ref="el" style="height:300px"></div>
  </n-card>
</template>
<script setup>
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import * as echarts from 'echarts'
import { api } from '../api.js'
import { useAppState, shiftDateInt } from '../store.js'
const props = defineProps({ site: { type: [String, Number], default: 'all' } })
const state = useAppState()
const metric = ref('requests'); const gran = ref('minute'); const approximate = ref(false)
const el = ref(null); let chart = null
async function load() {
  if (!chart) return
  try {
    const cur = await api.trend(props.site, state.start, state.end, gran.value)
    const prev = await api.trend(props.site, shiftDateInt(state.start, -1), shiftDateInt(state.end, -1), gran.value)
    approximate.value = !!cur.approximate && metric.value === 'uv'
    const rows = cur.rows || []; const prows = prev.rows || []
    const x = rows.map(r => new Date(r.ts * 1000).toLocaleString())
    chart.setOption({
      tooltip: { trigger: 'axis' },
      legend: { data: ['当期', '前一天'], textStyle: { color: '#ccc' } },
      grid: { left: 56, right: 16, top: 32, bottom: 32 },
      xAxis: { type: 'category', data: x },
      yAxis: { type: 'value' },
      series: [
        { name: '当期', type: 'line', smooth: true, showSymbol: false, data: rows.map(r => r[metric.value] || 0), lineStyle: { color: '#4299e1' }, itemStyle: { color: '#4299e1' }, areaStyle: { opacity: 0.12 } },
        { name: '前一天', type: 'line', smooth: true, showSymbol: false, data: prows.map(r => r[metric.value] || 0), lineStyle: { color: '#a0aec0', type: 'dashed' }, itemStyle: { color: '#a0aec0' } },
      ],
    }, true)
  } catch (e) { /* ignore */ }
}
function resize() { chart && chart.resize() }
onMounted(() => { chart = echarts.init(el.value, 'dark'); load(); window.addEventListener('resize', resize) })
onBeforeUnmount(() => { window.removeEventListener('resize', resize); chart && chart.dispose() })
watch(() => [state.start, state.end, props.site], load)
</script>
```

- [ ] **Step 4: RealtimeMini.vue(秒级 QPS/耗时 + 上下行 + 10 分钟活跃)**

```vue
<!-- web/src/components/RealtimeMini.vue -->
<template>
  <n-card size="small" title="实时（秒级）">
    <div style="display:flex;gap:16px;flex-wrap:wrap">
      <div style="flex:1;min-width:300px"><div ref="qEl" style="height:200px"></div></div>
      <div style="flex:1;min-width:300px"><div ref="bEl" style="height:200px"></div></div>
    </div>
    <div style="display:flex;gap:24px;margin-top:8px;align-items:flex-end">
      <n-statistic label="10 分钟活跃用户" :value="activeTotal" />
      <div ref="aEl" style="height:80px;flex:1"></div>
    </div>
  </n-card>
</template>
<script setup>
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import * as echarts from 'echarts'
import { api } from '../api.js'
const props = defineProps({ site: { type: [String, Number], required: true } })
const qEl = ref(null), bEl = ref(null), aEl = ref(null)
let qc = null, bc = null, ac = null, timer = null
const activeTotal = ref(0)
async function load() {
  try {
    const r = await api.realtime(props.site)
    const secs = r.seconds || []
    const x = secs.map(p => new Date(p.ts * 1000).toLocaleTimeString())
    qc && qc.setOption({
      tooltip: { trigger: 'axis' }, grid: { left: 44, right: 44, top: 28, bottom: 24 },
      legend: { data: ['QPS', '平均耗时ms'], textStyle: { color: '#ccc' } },
      xAxis: { type: 'category', data: x }, yAxis: [{ type: 'value' }, { type: 'value' }],
      series: [
        { name: 'QPS', type: 'line', smooth: true, showSymbol: false, data: secs.map(p => p.qps), lineStyle: { color: '#48bb78' }, itemStyle: { color: '#48bb78' } },
        { name: '平均耗时ms', type: 'line', yAxisIndex: 1, smooth: true, showSymbol: false, data: secs.map(p => p.avg_take_ms), lineStyle: { color: '#ed8936' }, itemStyle: { color: '#ed8936' } },
      ],
    }, true)
    bc && bc.setOption({
      tooltip: { trigger: 'axis' }, grid: { left: 56, right: 16, top: 28, bottom: 24 },
      legend: { data: ['上行', '下行'], textStyle: { color: '#ccc' } },
      xAxis: { type: 'category', data: x }, yAxis: { type: 'value' },
      series: [
        { name: '上行', type: 'line', smooth: true, showSymbol: false, data: secs.map(p => p.up_bytes), lineStyle: { color: '#4299e1' }, itemStyle: { color: '#4299e1' } },
        { name: '下行', type: 'line', smooth: true, showSymbol: false, data: secs.map(p => p.down_bytes), lineStyle: { color: '#9f7aea' }, itemStyle: { color: '#9f7aea' } },
      ],
    }, true)
    const mins = (r.active_10m && r.active_10m.minutes) || []
    activeTotal.value = (r.active_10m && r.active_10m.total) || 0
    ac && ac.setOption({
      grid: { left: 24, right: 8, top: 8, bottom: 20 },
      xAxis: { type: 'category', data: mins.map(m => new Date(m.ts * 1000).toLocaleTimeString().slice(0, 5)), axisLabel: { fontSize: 9 } },
      yAxis: { type: 'value', show: false },
      series: [{ type: 'bar', data: mins.map(m => m.users), itemStyle: { color: '#4299e1' } }],
    }, true)
  } catch (e) { /* ignore realtime errors */ }
}
onMounted(() => {
  qc = echarts.init(qEl.value, 'dark'); bc = echarts.init(bEl.value, 'dark'); ac = echarts.init(aEl.value, 'dark')
  load(); timer = setInterval(load, 2000)
})
onBeforeUnmount(() => { clearInterval(timer);[qc, bc, ac].forEach(c => c && c.dispose()) })
watch(() => props.site, load)
</script>
```

- [ ] **Step 5: SiteRankTable.vue(n-data-table 可排序 + 行点击进单站)**

```vue
<!-- web/src/components/SiteRankTable.vue -->
<template>
  <n-card size="small" title="站点排行榜">
    <n-data-table :columns="columns" :data="rows" :row-props="rowProps" size="small" />
  </n-card>
</template>
<script setup>
import { ref, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'
import { useAppState } from '../store.js'
const state = useAppState(); const router = useRouter()
const rows = ref([])
const numCol = (title, key) => ({ title, key, sorter: (a, b) => a[key] - b[key] })
const columns = [
  { title: '域名', key: 'host' },
  numCol('PV', 'pv'), numCol('UV', 'uv'), numCol('IP', 'ip'),
  numCol('请求', 'requests'), numCol('流量', 'bytes'), numCol('蜘蛛', 'spider'),
]
function rowProps(row) {
  return { style: 'cursor:pointer', onClick: () => router.push(`/site/${row.id}`) }
}
async function load() {
  try {
    const r = await api.sitesRank('pv', state.start, state.end, 'desc', 0)
    rows.value = r.sites || []
  } catch (e) { /* ignore */ }
}
onMounted(load)
watch(() => [state.start, state.end], load)
</script>
```

- [ ] **Step 6: OverviewAll.vue(替换占位)**

```vue
<!-- web/src/views/OverviewAll.vue -->
<template>
  <div>
    <n-grid :cols="6" :x-gap="12" responsive="screen" style="margin-bottom:16px">
      <n-gi><MetricCard label="PV" :value="cur.pv" :prev="prev.pv" /></n-gi>
      <n-gi><MetricCard label="UV" :value="cur.uv" :prev="prev.uv" /></n-gi>
      <n-gi><MetricCard label="IP" :value="cur.ip" :prev="prev.ip" /></n-gi>
      <n-gi><MetricCard label="请求" :value="cur.requests" :prev="prev.requests" /></n-gi>
      <n-gi><MetricCard label="流量" :value="cur.bytes" :prev="prev.bytes" /></n-gi>
      <n-gi><MetricCard label="蜘蛛" :value="cur.spider" :prev="prev.spider" /></n-gi>
    </n-grid>
    <div style="margin-bottom:16px"><TrendPanel site="all" /></div>
    <SiteRankTable />
  </div>
</template>
<script setup>
import { ref, onMounted, watch, inject } from 'vue'
import MetricCard from '../components/MetricCard.vue'
import TrendPanel from '../components/TrendPanel.vue'
import SiteRankTable from '../components/SiteRankTable.vue'
import { api } from '../api.js'
import { useAppState, shiftDateInt } from '../store.js'
const state = useAppState()
const cur = ref({}); const prev = ref({})
const showError = inject('showError')
async function load() {
  try {
    cur.value = await api.summary('all', state.start, state.end)
    prev.value = await api.summary('all', shiftDateInt(state.start, -1), shiftDateInt(state.end, -1))
  } catch (e) { showError && showError('加载失败：' + e.message) }
}
onMounted(load)
watch(() => [state.start, state.end], load)
</script>
```

- [ ] **Step 7: SiteDashboard.vue(替换占位)**

```vue
<!-- web/src/views/SiteDashboard.vue -->
<template>
  <div>
    <n-grid :cols="6" :x-gap="12" responsive="screen" style="margin-bottom:16px">
      <n-gi><MetricCard label="PV" :value="cur.pv" :prev="prev.pv" /></n-gi>
      <n-gi><MetricCard label="UV" :value="cur.uv" :prev="prev.uv" /></n-gi>
      <n-gi><MetricCard label="IP" :value="cur.ip" :prev="prev.ip" /></n-gi>
      <n-gi><MetricCard label="请求" :value="cur.requests" :prev="prev.requests" /></n-gi>
      <n-gi><MetricCard label="流量" :value="cur.bytes" :prev="prev.bytes" /></n-gi>
      <n-gi><MetricCard label="蜘蛛" :value="cur.spider" :prev="prev.spider" /></n-gi>
    </n-grid>
    <div style="margin-bottom:16px"><RealtimeMini :site="id" /></div>
    <div style="margin-bottom:16px"><TrendPanel :site="id" /></div>
    <n-grid :cols="2" :x-gap="12" responsive="screen" style="margin-bottom:16px">
      <n-gi><n-card size="small" title="状态码"><StatusDonut :status="status" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top URI"><TopTable :items="topUri" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top IP"><TopTable :items="topIp" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top UA"><TopTable :items="topUa" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top Method"><TopTable :items="topMethod" /></n-card></n-gi>
    </n-grid>
    <nav class="tabs">
      <router-link :to="`/site/${id}/logs`">访问明细</router-link>
      <router-link :to="`/site/${id}/errors`">错误与慢请求</router-link>
      <router-link :to="`/site/${id}/spiders`">蜘蛛分析</router-link>
      <router-link :to="`/site/${id}/visitors`">访客分析</router-link>
    </nav>
  </div>
</template>
<script setup>
import { ref, watch, onMounted, inject } from 'vue'
import { useRoute } from 'vue-router'
import MetricCard from '../components/MetricCard.vue'
import TrendPanel from '../components/TrendPanel.vue'
import RealtimeMini from '../components/RealtimeMini.vue'
import StatusDonut from '../components/StatusDonut.vue'
import TopTable from '../components/TopTable.vue'
import { api } from '../api.js'
import { useAppState, shiftDateInt } from '../store.js'
const route = useRoute()
const state = useAppState()
const id = ref(route.params.id)
const cur = ref({}); const prev = ref({}); const status = ref({})
const topUri = ref([]); const topIp = ref([]); const topUa = ref([]); const topMethod = ref([])
const showError = inject('showError')
async function load() {
  id.value = route.params.id
  try {
    cur.value = await api.summary(id.value, state.start, state.end)
    prev.value = await api.summary(id.value, shiftDateInt(state.start, -1), shiftDateInt(state.end, -1))
    status.value = await api.status(id.value, state.start, state.end)
    topUri.value = (await api.top(id.value, 'uri', state.start, state.end, 10)).items || []
    topIp.value = (await api.top(id.value, 'ip', state.start, state.end, 10)).items || []
    topUa.value = (await api.top(id.value, 'ua', state.start, state.end, 10)).items || []
    topMethod.value = (await api.top(id.value, 'method', state.start, state.end, 10)).items || []
  } catch (e) { showError && showError('加载失败：' + e.message) }
}
onMounted(load)
watch(() => [route.params.id, state.start, state.end], load)
</script>
<style scoped>.tabs{display:flex;gap:12px;margin-top:8px}.tabs a{color:#4299e1}</style>
```

- [ ] **Step 8: 删除被替换的旧页**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor/web
rm src/views/Overview.vue src/views/Site.vue
```
> `RealtimeChart.vue`/`TrendChart.vue` 现已无引用(原仅 `Site.vue` 用),Vite 会自动 tree-shake,可留可删;如删,先 `grep -rl "TrendChart\|RealtimeChart" src/` 确认无其他引用再 `rm`。

- [ ] **Step 9: 构建校验**

Run: `cd /Users/weimingxu/Downloads/monitor/or-monitor/web && npm run build`
Expected: 构建成功,生成 `dist/`;无 "failed to resolve import" 等错误。

- [ ] **Step 10: 全栈验收(对照 §9)**

Run:
```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
go build ./... && go vet ./... && go test ./...
cd web && npm run build
```
Expected 且手测确认:
1. 「全部站点」:6 指标卡(带前一天环比箭头)、全站趋势(分/时/天可切)、站点排行榜(点列头可排序、点行进单站);trend `minute`/`hour` 且 site=all 时 UV 显示"UV 近似"角标,`day` 无角标。
2. 选具体站:6 指标卡+环比、趋势颗粒度切换、秒级实时(QPS/耗时/上下行 + 10 分钟活跃)、状态码、Top URI/IP/UA/Method。
3. 今日(start=end=今天):指标卡/趋势非零且不重复计数(当天回退生效)。
4. 顶部时间范围切换全局生效;环比对前移一天正确。
5. `go test ./...` 全绿、`go build`/`go vet` 干净;`dist/` 由 `go:embed` 打包(`internal/api/web.go` 现有 embed 指令不变)。

- [ ] **Step 11: 提交**

```bash
cd /Users/weimingxu/Downloads/monitor/or-monitor
git add web/src/store.js web/src/components/MetricCard.vue web/src/components/TrendPanel.vue web/src/components/RealtimeMini.vue web/src/components/SiteRankTable.vue web/src/views/OverviewAll.vue web/src/views/SiteDashboard.vue
git rm web/src/views/Overview.vue web/src/views/Site.vue
git add -A web/dist
git commit -m "feat(web): 全站总览 + 单站仪表盘(指标卡/趋势/实时/排行/Top)"
```

---

## 自检(对照 spec §1-§9)

- **§5.1 summary**:Task 9(SiteSummary/CrossSummary)+ Task 14(queryAdapter.Summary)+ Task 13(端点/DTO)。当天回退、跨站 HLL merge、bytes=sent 均覆盖。
- **§5.2 rank**:Task 10(Rank)+ Task 14(SitesRank)+ Task 13(端点)。与 summary 共用 `SiteSummary`,一致性达成。(§5.2 的 30s 缓存为性能优化,P0 未实现——**已知裁剪**,不影响正确性;站点数少时无感,后续可在 queryAdapter 加时间记忆化。)
- **§5.3 trend granularity**:Task 6(storage 三查询)+ Task 11(TrendSeries)+ Task 13/14。ts 换算、跨站桶累加、不补零(前端 time 轴补)。
- **§5.4 realtime 重写**:Task 12(Manager)+ Task 14(喂入 + 映射)。per-site 秒环、10 分钟会话去重、LRU、all 合并 avg 重算。
- **§5.5 top method**:Task 8(TopMethod)已在前批;前端 Task 16 消费 `kind=method`。
- **§5.6 approximate**:Task 11(minute/hour+all→true,day→false)+ 前端角标(Task 16)。summary/rank 恒 false(Task 14)。
- **§7.2 schema**:Task 1-4(ip_hll migrate + 落盘 + 快照)已在前批。
- **§3/§6 前端**:Task 15(壳/store/router/api)+ Task 16(组件/页)。双层信息架构、环比、颗粒度、实时、排行齐备。
- **§9 验收**:Task 16 Step 10 逐条对照。
- **裁剪声明**:①§5.2 rank 30s 缓存未实现(见上);②§5.4 realtime `all` 已实现(非留桩,超出 spec 下限);③前端无测试框架(spec §8 明示)。

## 执行交接

计划已补全并保存到 `docs/superpowers/plans/2026-07-18-or-monitor-p0-core-report.md`(Task 1-16 完整)。两种执行方式:

1. **Subagent-Driven(推荐)** —— 每个 Task 派一个全新 subagent 实现,任务间我来审查,迭代快。REQUIRED SUB-SKILL:`superpowers:subagent-driven-development`。
2. **Inline 执行** —— 在当前会话按 Task 顺序批量实现,带 checkpoint 审查。REQUIRED SUB-SKILL:`superpowers:executing-plans`。

选哪种?

