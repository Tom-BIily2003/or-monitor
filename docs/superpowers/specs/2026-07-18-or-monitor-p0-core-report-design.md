# or-monitor P0「核心报表产品化」设计规格

> 日期:2026-07-18(v2,吸收架构师评审)
> 状态:待评审
> 上游依据:`docs/feature-parity.md`。本 spec 只覆盖 P0;P1、P2 另立 spec。

## 1. 目标与范围

把 or-monitor 报表前端从"功能骨架"升级为对齐宝塔的产品级核心报表,并补齐支撑它的后端聚合(含少量 schema 扩展)。采集内核、分库、鉴权不变。

**P0 包含**:naive-ui 全局壳;全站汇总总览(跨站指标 + 全站趋势 + 站点排行榜);单站仪表盘(6 指标卡+环比、趋势颗粒度切换、秒级实时区、10 分钟活跃用户、状态码、Top URI/IP/UA/method);支撑接口 `/stats/summary`、`/sites/rank`、扩展 `/stats/trend`·`/realtime`·`/stats/top`;为 IP 去重新增的 `daily_stats.ip_hll` schema 扩展。

**P0 明确不做**:会话列表/足迹、明细导出、地图钻取、上周同期环比、封禁 IP、运营商维度、蜘蛛×URI、SEO/大屏。地图沿用现有 `GeoMap`+`/stats/regions`。

## 2. 架构与选型

- **不动采集**:`monitor_json` 日志格式已含全部字段(§7.1)。
- **前端**:引入 naive-ui(按需),ECharts 沿用,`go:embed` 打包不变。
- **信息架构**:双层——顶部站点下拉「全部站点」→全站总览,选具体站→单站仪表盘。站点 + 时间范围为全局共享状态。
- **后端**:Go + 每站/每月 SQLite 分库、单写协程。跨站汇总为只读遍历各独立站点库累加,uv/ip 经 HyperLogLog merge(仅在有 sketch 的颗粒度精确,见 §5)。

## 3. 页面设计

### 3.1 全局壳 `AppShell`
`n-layout` + 左侧 `n-menu`(P0:总览、网站列表)+ 顶部站点下拉 `n-select`(「全部站点」+各独立站,来自 `/sites`)+ 全局时间范围(今日/昨日/近 7/近 30/自定义)。全局状态 `{ site:'all'|id, range:{start,end} }` 用 `reactive` store + provide/inject。

### 3.2 全站总览 `OverviewAll`(site='all')
- 6 指标卡 `MetricCard`:PV/UV/IP/请求/流量/蜘蛛 + 前一天环比。数据源 `/stats/summary?site=all` ×2(当期 + prev)。
- 全站趋势 `TrendPanel`:指标单选 + 颗粒度单选(分/时/天)+ 前一天对比虚线。`/stats/trend?site=all`。
- 站点排行榜 `SiteRankTable`(`n-data-table`):域名 + 6 指标,可按任意指标排序。`/sites/rank`。
- **注**:全站总览**不含秒级实时区**(避免跨站秒级聚合开销);实时区仅单站仪表盘。

### 3.3 单站仪表盘 `SiteDashboard`(site=id,替换 `Site.vue`)
- 6 指标卡+环比:`/stats/summary?site=id` ×2。
- 趋势 `TrendPanel`:`/stats/trend?site=id`。
- 实时区(`/realtime?site=id`):`RealtimeMini` = QPS/平均耗时秒级双图 + 上行/下行秒级双图(最近 60 秒逐秒);10 分钟活跃用户 mini 柱(逐分钟活跃会话数)+ 合计。
- 状态码 `StatusDonut`:`/stats/status`。
- Top 榜 `TopTable`×4:Top URI/IP/UA/method,`/stats/top?kind=uri|ip|ua|method`。

## 4. 产品行为

- **环比**:仅"前一天同区间"。前端对当期与"整体前移一天"区间各请求一次 `/stats/summary`,指标卡展示差值/百分比与升降色;趋势叠加前一天序列为虚线。后端接口不含对比逻辑。
- **实时**:秒级,最近约 60 秒逐秒,仅单站仪表盘展示。
- **10 分钟活跃用户**:后端维护每站最近 10 分钟、按 `sid` 精确去重的滚动会话集合,按分钟桶返回逐分钟活跃数与合计。
- **时间范围**:全局 `start`/`end` 为 `YYYYMMDD` 整数;详情查询由后端 `dayBounds(loc,date)` 转 Unix 秒。"今日"=start=end=今天。

## 5. 后端 API 契约

前缀 `/api/v1`,除登录外均需 Bearer token。`start`/`end` 为 `YYYYMMDD`。

### 5.0 统一取数策略(summary / trend / rank 共用)

聚合数据分三级:`minute_stats`(整数 pv/uv/ip_count/requests/bytes/spider,**无 HLL blob**)、`hourly_stats`(整数,**无 HLL**)、`daily_stats`(整数 + `uv_hll` sketch,**P0 新增 `ip_hll`**,见 §7.2)。当天数据尚未写入 `daily_stats`,只活在聚合器内存(`siteAgg.daySketch` UV、新增 `siteAgg.dayIPSketch` IP)。

**取数规则**:
- **整数指标**(pv/requests/bytes/spider):历史完整日读 `daily_stats`;当天读 `SumMinutes*`(累加当天 `minute_stats`)。注:现有仅 `SumMinutesForHour(date,hour)`,日级需补一个 `SumMinutesForDay(date)`。
- **去重指标**(uv/ip):历史完整日 merge 各日 `daily_stats.uv_hll`/`ip_hll`;当天 merge 聚合器内存 `daySketch`/`dayIPSketch` 的**只读快照**(为此给 `Sharded` 增 `TodayUVSketch(site)`、`TodayIPSketch(site)` 返回副本)。跨日边界:当天快照与同日 `daily_stats` 行若并存,以内存快照为准;午夜 `OnDay` 翻转后"昨日已落盘、今日新 sketch 尚空"的短窗口按空处理(不影响昨日及更早的精确性)。
- **跨站 all**:整数指标各站相加;uv/ip 各站 sketch merge 后取基数(见下"近似标记")。

### 5.1 新增 `GET /stats/summary`
- 参数:`site`(`all`|id)、`start`、`end`。
- 返回:`{ "pv":0,"uv":0,"ip":0,"requests":0,"bytes":0,"spider":0, "approximate":false }`
  - `bytes` = sent(下行/对外流量,与指标卡"流量"口径一致)。
  - `approximate`:见 §5.6。
- 口径:按 §5.0 取数。`site=all` 遍历各独立站点;uv/ip 由 sketch merge(禁止整数相加)。环比由调用方对 prev 区间再请求,后端不返回 prev。

### 5.2 新增 `GET /sites/rank`
- 参数:`metric`(pv|uv|ip|requests|bytes|spider)、`start`、`end`、`order`(desc|asc,默认 desc)、`limit`(默认全部)。
- 返回:`{ "sites":[{"id":1,"host":"a.com","pv":0,"uv":0,"ip":0,"requests":0,"bytes":0,"spider":0}], "approximate":false }`
- 实现:**与 summary 共用同一"逐站 summary + HLL merge"内部函数**;结果按 `(range)` 缓存 30s(站点数 >50 时),summary?site=all 与 rank 命中同一缓存层。

### 5.3 扩展 `GET /stats/trend`
- 新增参数:`granularity`(`minute`|`hour`|`day`,默认 `minute`)。
- 数据源:`minute`→`minute_stats`,`hour`→`hourly_stats`,`day`→`daily_stats`。
- **新返回结构 `TrendRow`**(替代 `MinuteRow`,跨颗粒度统一):
  ```json
  { "rows": [ { "ts":0, "pv":0, "uv":0, "requests":0, "bytes":0, "spider":0 } ], "approximate": false }
  ```
  - `ts` = 桶起始 Unix 秒:minute→该分钟 00 秒;hour→该小时 00:00;day→该日 00:00:00(按配置时区)。
  - `bytes` = sent。序列补零到完整时间轴。
- `site=all`:各站按 ts 桶累加整数指标;uv 见 §5.6。

### 5.4 重写 `GET /realtime`(realtime 子系统重写,非小改)
现有 `realtime.Ring` 为单一全局环(5s×60、仅 requests+sent、忽略 site),P0 **重写为 per-site**:
- 每站一个 60×1s 秒桶环,桶内累加 `{requests, sumTakeMs, upBytes(=Σrecv), downBytes(=Σsent)}`;喂入源为 `enrich.Record`(含 `SiteID/RecvBytes/TakeMs/SessionID`)。
- 每站 10 个 1 分钟桶,各桶维护 `sid` 精确集合(`map[string]struct{}`);滚动丢弃超 10 分钟桶。活跃用户 = 10 桶并集去重数。
- **内存上限与淘汰**:仅对有流量的 site 维护;LRU 上限 256 站,超出淘汰最久无流量者。分桶以记录 `ts` 为准(非 `time.Now()`),迟到记录落对应秒桶。
- 参数:`site`(id;`all` 为跨站合并)。
- 返回:
  ```json
  {
    "seconds":[{"ts":0,"requests":0,"qps":0,"avg_take_ms":0,"up_bytes":0,"down_bytes":0}],
    "active_10m":{"minutes":[{"ts":0,"users":0}],"total":0}
  }
  ```
- 口径:`qps`=该秒 requests;`avg_take_ms`=该秒 `sumTakeMs/requests`。**`all` 合并**:requests/up/down 各站相加;`avg_take_ms` 必须 `Σsumtake/Σrequests` 重算(不可对各站均值再平均);`active_10m` 各站 `sid` 集合并集去重。(注:P0 前端无 `all` 实时消费方——§3.2 全站总览不含实时区;`all` 分支仅为契约完整性/后续预留,可先只实现单站路径、`all` 留桩。)

### 5.5 扩展 `GET /stats/top`
- `kind` 增 `method`。
- **独立查询路径**:`access_log.method` 是整数码(1=GET,2=POST,3=HEAD,4=PUT,5=DELETE,0=其他;**解码表以 `enrich/record.go` 的 `methodCode` 为准,勿臆造顺序**),不走 `detaildb.TopN` 的 dict-join,而是 `GROUP BY method` 后由后端 int→verb 解码;码 0 归并为 `"OTHER"`。
- 返回沿用现有 `api.TopItem` 结构:`{ "items":[{ "value":"GET", "count":0 }] }`(注意字段名是 **`value`** 不是 `key`)。

### 5.6 近似标记 `approximate`
uv/ip 的跨站/跨期 merge 只在有 sketch 的颗粒度精确:
- **精确**(`approximate:false`):summary/rank 任意区间的 uv/ip(daily sketch + 当天内存快照 merge);trend `day` 颗粒度的 uv。
- **近似**(`approximate:true`):trend `minute`/`hour` 颗粒度的 `site=all` uv——因 `minute_stats`/`hourly_stats` 无 HLL blob,跨站只能整数相加(会重复计数),故置位提示前端"该序列 UV 为近似值"。单站 minute/hour uv 为每桶整数估计,不置位。
- 复用现有 `top/status/regions` 已有的 `approximate` 先例语义。

### 5.7 不变接口
`/sites`、`/sites/pending`、`/stats/uv`、`/stats/status`、`/stats/clients`、`/stats/regions`、`/spiders`、`/logs`、`/system/status`、`/config`、`/auth/*` 保持现状。

## 6. 前端组件结构(naive-ui)

- 壳 `AppShell`(n-layout/n-menu/n-select/时间范围);全局 store `useAppState()` 暴露 `site`、`range`。
- 复用组件:`MetricCard`(值+环比箭头)、`TrendPanel`(指标 radio + 颗粒度 radio + 对比虚线 + `approximate` 角标)、`RealtimeMini`(秒级双图+活跃柱)、`StatusDonut`、`TopTable`(`n-data-table`)、`SiteRankTable`(`n-data-table`)。
- 页:`OverviewAll`、`SiteDashboard`(替换 `Site.vue`);旧 `Overview.vue` 多站网格废弃。
- `api.js` 增 `summary()`、`sitesRank()`,扩展 `trend(granularity)`、`realtime()`、`top('method')`;`TopItem` 字段用 `value`。

## 7. 数据来源与口径

### 7.1 采集字段(已具备,`deploy/openresty/00-monitor.conf`)
`ts,host,raddr,status,take,sent,recv,method,https,xff,cfip,realip,sid,uri,referer,ua`。`method` 采集端为字符串,入库后为整数码。

### 7.2 聚合表与本次 schema 变更
- 现状:`minute_stats`(整数 pv/uv/ip_count/requests/sent_bytes/recv_bytes/spider,无 HLL)、`hourly_stats`(整数,无 HLL)、`daily_stats`(整数 + `uv_hll`,**无 ip sketch**)。realtime 为内存态。
- **P0 变更**:
  1. `daily_stats` 增列 `ip_hll BLOB`。**落地需三步协同**(现状核实:`migrate.Apply` 全仓仅测试引用、无生产调用点;`storage.Open` 在 `stats.go` 硬编码 `PRAGMA user_version=1`;新库建表走 `CREATE TABLE` 常量,不含 `ip_hll`):
     - ① 在 `storage.Open`/`dbmanager` 建库/开库路径接入 `migrate.Apply(db, steps)`;
     - ② 新增 `To=2` 迁移步骤 `ALTER TABLE daily_stats ADD COLUMN ip_hll BLOB`;
     - ③ 把 `ip_hll` 同步补进新库 `schema` 建表常量,并协调现有硬编码的 `user_version=1`(否则新库停在 v1、migrate 判定已最新而不建列)。
     - 结果:既有库经 ALTER 加列(旧行 `ip_hll` 为空 → 历史日 IP 显示为 0/空,新数据起生效),新库直接含列。
  2. 聚合器 `siteAgg` 增 `dayIPSketch`(日级 IP HyperLogLog,复用 `bucket.go` 已有的 `ip *hyperloglog.Sketch` 结构,照搬 `sharded.go` 中 `daySketch` 的维护模式),日终 `OnDay` 与 `uv_hll` 一并落盘。
  3. `Sharded` 增只读方法 `TodayUVSketch(site)`、`TodayIPSketch(site)` 返回当天内存 sketch 副本,供 summary 当天回退。副本须经 `MarshalBinary`→`UnmarshalBinary` 克隆(而非共享指针),避免与聚合写协程并发竞争。
- **明确**:除 `daily_stats.uv_hll` / 新增 `ip_hll` 外,minute/hour 级**无任何 HLL 持久化**;跨站 uv/ip 精确 merge 仅日级可行(§5.6)。

### 7.3 口径
- 流量指标(指标卡/summary/trend 的 `bytes`)= sent;realtime 另拆 up(recv)/down(sent)。
- 恒等式 `requests = pv + spider_count + pending_count + bot_count` 仅在明细/日级校验;summary 不暴露 pending/bot(不影响 requests 总数正确)。
- uv/ip 去重:HyperLogLog(New14),跨期/跨站 merge。

## 8. 测试策略

**后端(TDD,表驱动)**:
- `summary`:单站/all 累加、uv/ip HLL merge 基数、**当天回退**(整数走 SumMinutes、uv/ip 走内存快照)、跨"昨天+今天"混合区间。
- `daily_stats.ip_hll`:聚合器日终落盘、`QueryIPRange` merge、migrate 加列后旧库兼容(空 sketch)。
- `rank`:排序/order/limit/缓存命中、与 summary 共用实现一致性。
- `trend`:三 granularity 数据源与补零、`TrendRow.ts` 换算、`all` 的 minute/hour 置 `approximate:true`、day 精确。
- `realtime`:per-site 秒级聚合(qps/avg_take_ms/up/down)、`all` 的 avg_take 重算与 sid 并集、10 分钟滚动窗口去重、LRU 淘汰、迟到记录按 ts 分桶。
- `top?kind=method`:GROUP BY + int→verb 解码、码 0 归 OTHER、字段名 `value`。
- 沿用"单写协程 + `go test ./...` 全绿 + `go vet` 干净"再提交。

**前端**:P0 不引入前端测试框架;靠组件契约 + `api.js` 契约一致 + 手测;`internal/api` 路由/鉴权继续由 Go 测试覆盖。

## 9. 验收标准

1. 选「全部站点」:6 指标卡(含前一天环比)、全站趋势(3 颗粒度)、站点排行榜(可排序)有数;`all` 的 uv/ip 在 summary/rank 与 trend-day 为精确 HLL merge,trend-minute/hour 的 all-uv 正确置 `approximate:true`。
2. 选具体站:仪表盘含 6 指标卡+环比、趋势颗粒度切换、秒级实时区(QPS/耗时/上下行)、10 分钟活跃、状态码、Top URI/IP/UA/method。
3. **今日场景**:start=end=今天时,summary/趋势正确走当天回退(整数 SumMinutes + 内存 sketch 快照),IP/UV 非零且不重复计数。
4. 时间范围切换全局生效;环比对比正确。
5. `daily_stats.ip_hll` migrate 在既有线上库(已有数据)上平滑加列,不破坏旧数据读取;**新建库与既有库都含 `ip_hll` 列**(新库经 schema 常量、旧库经 ALTER)。
6. `go test ./...` 全绿、`go build ./...` 通过、`go vet` 干净;前端 `npm run build` 成功并被 `go:embed` 打包。
7. 既有恒等式与不变接口回归不破。

## 10. 边界与后续

- P1:会话列表/足迹、日志筛选增强与导出、采集过滤规则、保留大小上限、CSV 导出。
- P2:蜘蛛×URI、蜘蛛日志、蜘蛛深度分析。
- 明确不纳入:SEO 优化、大屏、内核级封禁 IP(如需另立项)。
