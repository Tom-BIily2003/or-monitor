# or-monitor P0「核心报表产品化」设计规格

> 日期:2026-07-18
> 状态:待评审
> 上游依据:`docs/feature-parity.md`(宝塔 vs or-monitor 功能对照)。本 spec 只覆盖 P0;P1(日志运维补强)、P2(蜘蛛深化)另立 spec。

## 1. 目标与范围

把 or-monitor 的报表前端从"功能骨架"升级为对齐宝塔「网站监控报表」概览/仪表盘的**产品级核心报表**,并补齐支撑它的少量后端聚合。采集内核、分库、鉴权等既有能力不变。

**P0 包含**:
- naive-ui 全局壳(菜单 + 站点下拉 + 全局时间范围)。
- 全站汇总总览(跨站累加指标 + 全站趋势 + 站点排行榜)。
- 单站仪表盘(6 指标卡+环比、趋势颗粒度切换、秒级实时区、10 分钟活跃用户、状态码、Top URI/IP/UA)。
- 支撑上述的后端接口:新增 `/stats/summary`、`/sites/rank`;扩展 `/stats/trend`(颗粒度)、`/realtime`(秒级+活跃)、`/stats/top`(method)。

**P0 明确不做**(留后续):会话列表/足迹回放、访问明细导出、地图钻取、上周同期环比、封禁 IP、运营商维度、蜘蛛×URI、SEO/大屏。地图沿用现有 `GeoMap` + `/stats/regions`,不在 P0 增强。

## 2. 架构与选型

- **不动采集**:nginx `syslog→UDP` + 现有 `monitor_json` 日志格式已含全部所需字段(见 §7)。
- **前端**:引入 **naive-ui**(宝塔同款),按需引入;ECharts 沿用。`go:embed` 打包不变。
- **信息架构**:双层——顶部站点下拉选「全部站点」→全站总览;选具体站→单站仪表盘。站点、时间范围为全局共享状态。
- **后端**:沿用 Go + 每站/每月 SQLite 分库、单写协程。跨站汇总为**只读遍历各站库累加**,UV/IP 经 HyperLogLog merge。

## 3. 页面设计

### 3.1 全局壳 `AppShell`
- `n-layout`:左侧 `n-menu`(P0 项:总览、网站列表;P1/P2 项后续加入),顶部栏含**站点下拉** `n-select`(选项:「全部站点」+ 各独立站点,数据来自 `/sites`)与**全局时间范围**(今日/昨日/近 7 天/近 30 天/自定义,`n-button-group` + `n-date-picker`)。
- 全局状态 `{ site: 'all'|id, range: {start,end} }` 用轻量 store(Vue `reactive` + provide/inject),路由/组件共享;切换即触发数据刷新。

### 3.2 全站总览 `OverviewAll`(site='all')
- **6 指标卡** `MetricCard`:PV / UV / IP / 请求 / 流量 / 蜘蛛,每卡显示当期值 + 环比(对比"前一天同区间")的差值与升降箭头。数据源 `/stats/summary?site=all`(当期)+ 再请求一次 prev 区间。
- **全站趋势** `TrendPanel`:指标单选(PV/UV/IP/流量/请求)+ 颗粒度单选(分钟/小时/天)+ 前一天对比虚线。数据源 `/stats/trend?site=all&granularity=`。
- **站点排行榜** `SiteRankTable`(`n-data-table`):列 = 域名 + 6 指标,可按任意指标列排序。数据源 `/sites/rank`。

### 3.3 单站仪表盘 `SiteDashboard`(site=id,替换现 `Site.vue`)
- **6 指标卡+环比**:同 3.2,`/stats/summary?site=id`。
- **趋势** `TrendPanel`:同 3.2,`site=id`。
- **实时区**:
  - `RealtimeMini`:QPS 与平均响应耗时秒级双图 + 上行/下行秒级双图(最近约 60 秒逐秒)。
  - 10 分钟活跃用户:mini 柱状图(逐分钟活跃会话数)+ 合计。
  - 数据源 `/realtime?site=id`(单次返回秒级序列 + 活跃)。
- **状态码** `StatusDonut`:`/stats/status`。
- **Top 榜** `TopTable`×3:Top URI / Top IP / Top UA,`/stats/top?kind=uri|ip|ua`。

## 4. 产品行为

- **环比**:仅"前一天同区间"。前端对当期与"整体前移一天"的区间各请求一次 `/stats/summary`,指标卡展示差值/百分比与升降色;趋势图叠加前一天序列为虚线。后端 `/stats/trend`、`/stats/summary` 本身不含对比逻辑。
- **实时**:秒级,最近约 60 秒逐秒;"今日"口径的报表在含当天时可由前端选择是否显示实时区(仅单站仪表盘展示实时区)。
- **10 分钟活跃用户**:后端维护最近 10 分钟、按 `sid` 去重的滚动会话集合,按分钟桶返回逐分钟活跃数与合计。
- **时间范围**:全局 `start`/`end` 为 `YYYYMMDD` 整数(沿用既有 API 日期契约);详情/明细类查询由后端 `dayBounds(loc,date)` 转 Unix 秒。"今日"= start=end=今天。

## 5. 后端 API 契约

所有接口沿用既有前缀 `/api/v1`,除登录外均需 `Authorization: Bearer <token>`。日期参数 `start`/`end` 为 `YYYYMMDD` 整数。

### 5.1 新增 `GET /stats/summary`
- 参数:`site`(`all` 或站点 id)、`start`、`end`。
- 返回:
  ```json
  { "pv": 0, "uv": 0, "ip": 0, "requests": 0, "bytes": 0, "spider": 0 }
  ```
- 口径:`site=all` 时遍历全部独立站点的同期聚合累加;`pv/requests/bytes/spider` 为整数相加,`uv/ip` 由各站 HyperLogLog sketch **merge 后取基数**(禁止直接相加)。单站时读该站聚合。
- 环比由调用方对 prev 区间(整体前移一天)再请求一次,后端不返回 prev。

### 5.2 新增 `GET /sites/rank`
- 参数:`metric`(pv|uv|ip|requests|bytes|spider)、`start`、`end`、`order`(desc|asc,默认 desc)、`limit`(默认全部)。
- 返回:
  ```json
  { "sites": [ { "id": 1, "host": "a.com", "pv":0,"uv":0,"ip":0,"requests":0,"bytes":0,"spider":0 } ] }
  ```
- 口径:各独立站点同期 summary,按 `metric` 排序。站点数超过阈值(如 50)时结果按 (metric,range) 缓存 30s。

### 5.3 扩展 `GET /stats/trend`
- 新增参数:`granularity`(`minute`|`hour`|`day`,默认 `minute`)。
- 数据源:`minute`→`minute_stats`,`hour`→`hourly_stats`,`day`→`daily_stats`。
- 返回:补零后的完整时间序列 `{ rows: [ { ts, pv, uv, requests, bytes, spider } ] }`(字段沿用现有 trend 行结构),`site` 支持 `all`(跨站按桶累加,uv 经 HLL merge)。

### 5.4 扩展 `GET /realtime`
- 参数:`site`(站点 id;`all` 为跨站累加)。
- 返回:
  ```json
  {
    "seconds": [ { "ts":0, "requests":0, "qps":0, "avg_take_ms":0, "up_bytes":0, "down_bytes":0 } ],
    "active_10m": { "minutes": [ { "ts":0, "users":0 } ], "total": 0 }
  }
  ```
- 口径:`seconds` 为最近约 60 秒逐秒(内存秒级环形缓冲);`qps`=该秒 requests;`avg_take_ms`=该秒 Σtake/Σrequests×1000;`up_bytes`=Σrecv、`down_bytes`=Σsent。`active_10m` 为最近 10 分钟按分钟桶、按 `sid` 去重的活跃会话数。

### 5.5 扩展 `GET /stats/top`
- `kind` 增加 `method`(GET/POST/… 请求方法维度)。返回沿用现有 top 结构 `{ items: [ { key, count } ] }`。

### 5.6 不变接口
`/sites`、`/sites/pending`、`/stats/uv`、`/stats/status`、`/stats/clients`、`/stats/regions`、`/spiders`、`/logs`、`/system/status`、`/config`、`/auth/*` 保持现状。

## 6. 前端组件结构(naive-ui)

- 壳:`AppShell`(n-layout/n-menu/n-select/时间范围)。
- 全局 store:`useAppState()` 暴露 `site`、`range` 及切换方法。
- 复用组件:`MetricCard`(值 + 环比箭头)、`TrendPanel`(指标 radio + 颗粒度 radio + 对比虚线,ECharts)、`RealtimeMini`(秒级双图 + 活跃柱)、`StatusDonut`、`TopTable`(基于 `n-data-table`)、`SiteRankTable`(基于 `n-data-table`)。
- 页:`OverviewAll`、`SiteDashboard`(替换 `Site.vue`);`Overview.vue`(旧多站网格)废弃或改为 `OverviewAll`。
- API 封装:`api.js` 增 `summary()`、`sitesRank()`,扩展 `trend(granularity)`、`realtime()`、`top('method')`。

## 7. 数据来源与口径

- **采集字段**(已具备,`deploy/openresty/00-monitor.conf`):`ts,host,raddr,status,take,sent,recv,method,https,xff,cfip,realip,sid,uri,referer,ua`。
- **聚合表**:`minute_stats` / `hourly_stats` / `daily_stats`(含 pv/uv(HLL)/requests/bytes/spider 等),`status`、`top_*` 明细聚合;`realtime` 秒级为内存态,不落盘。
- **恒等式**:`requests = pv + spider_count + pending_count + bot_count`(日级可自证),P0 不改。
- **UV/IP 去重**:HyperLogLog(New14),跨期/跨站 merge。

## 8. 测试策略

- **后端(TDD,表驱动)**:
  - `/stats/summary`:单站与 `all` 的累加正确性、HLL merge 基数、空数据。
  - `/sites/rank`:排序、order、limit、缓存命中。
  - `/stats/trend`:三种 granularity 各自数据源与补零、`all` 跨站累加。
  - `/realtime`:秒级聚合(qps/avg_take_ms/up/down)、10 分钟活跃滚动窗口去重、桶边界。
  - `/stats/top?kind=method`:方法维度聚合。
  - 沿用"每库单写协程 + `go test ./...` 全绿 + `go vet` 干净"后再提交。
- **前端**:P0 不引入前端测试框架;靠组件契约、`api.js` 与后端契约一致、手动冒烟。`internal/api` 的路由与鉴权继续由 Go 测试覆盖。

## 9. 验收标准

1. 选「全部站点」:6 指标卡(含前一天环比)、全站趋势(3 颗粒度可切)、站点排行榜(可排序)均有数且口径自洽(`all` 的 uv 为 HLL merge 而非相加)。
2. 选具体站:仪表盘含 6 指标卡+环比、趋势颗粒度切换、秒级实时区(QPS/耗时/上下行)、10 分钟活跃、状态码、Top URI/IP/UA。
3. 时间范围切换(今日/昨日/近 7/近 30/自定义)全局生效。
4. `go test ./...` 全绿、`go build ./...` 通过、`go vet` 干净;前端 `npm run build` 成功并被 `go:embed` 打包。
5. 现有恒等式与既有接口回归不破。

## 10. 边界与后续

- P1:会话列表/足迹、日志筛选增强与导出、采集过滤规则、保留大小上限、CSV 导出。
- P2:蜘蛛×URI、蜘蛛日志、蜘蛛深度分析。
- 明确不纳入 or-monitor:SEO 优化(收录/sitemap/死链/主动推送/百度·360 站长)、大屏、内核级封禁 IP(如需另立项)。
