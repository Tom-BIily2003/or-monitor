# 宝塔「网站监控报表 4.4.0」 vs or-monitor(Go 版) 功能点对照与对齐方案

> 生成日期:2026-07-18
> 依据:对宝塔插件 Python 源码(`monitor_main.py` 448KB、`monitor_seo.py` 114KB、`spider_tool.py`、`monitor_proxy.py`、`service.py`、`export_data.py`、`split_db.py` 等)的三路并行代码考古;对照 or-monitor 现有实现(`internal/*` + `web/src/*`)。
> 图例:✅ 已实现 · 🟡 数据已具备缺前端 · 🟠 需后端补聚合(表/字段已在) · ❌ 完全没有

---

## 0. 架构洞察(先看这个)

| 层 | 宝塔原版 | or-monitor |
|---|---|---|
| 采集/入库/分库/清理 | **Go 常驻服务** `monitor`,nginx/apache `syslog→unix socket` | **Go 单二进制**,nginx `syslog→UDP` |
| 查询/聚合 | Python(`monitor_main.py`),经 UDP+Unix Socket 调 Go 服务 | Go(同进程,直接查 SQLite) |
| 配置/控制 | Python + `config.json` | Go + `config.yaml` |
| SEO/站长/推送 | Python(`monitor_seo.py`/`monitor_proxy.py`) | 无 |
| 前端 | naive-ui + Vue3 + ECharts(Vite 产物) | 朴素 Vue3 + ECharts(骨架) |

**结论**:两者采集内核同构,差距集中在①查询维度的丰富度 ②前端成熟度 ③大量"监控本分之外"的运维/SEO 模块。宝塔把 SEO、站长平台对接、大屏、封禁联动全塞进"监控报表"是因为它活在面板生态里;独立应用**不必**继承全部包袱。

---

## 1. 核心报表类(截图左侧 7 菜单)

| 宝塔功能点 | 宝塔实现要点 | or-monitor | 差距性质 |
|---|---|---|---|
| **概览-汇总卡片** PV/UV/IP/请求/流量/蜘蛛 | `get_glabol_total`/`get_site_total_day`,含 QPS、平均响应时间、慢请求、各状态码 | 🟡 `stats/*`+`spiders` 有数,前端**没做指标卡** | 纯前端 |
| 概览-QPS/平均耗时/上下行(秒级) | 实时 UDP 叠加 | 🟠 采了 `request_time`/`bytes_sent`/`request_length`,realtime 只回 requests+bytes | 后端补聚合 |
| 概览-趋势图(分钟/小时/天颗粒度) | `get_site_total_list_custom`,`part_type=minute/hour/date` | 🟠 只有分钟;`hourly_stats` 表已在 | 后端补小时/天查询 |
| 概览-指标环比(前一天/上周同期) | **代码已注释、未落地**(L2335-2352) | ❌ 无 | 宝塔也没做,前端发两次区间即可实现 |
| 时间范围(今日/昨日/近7/近30/自定义) | `Day`/`start_date`/`end_date` | 🟡 API 收 YYYYMMDD,前端写死 today() | 纯前端 |
| 总览/图表/列表 三视图 | 前端切换 | ❌ 无 | 纯前端 |
| **网站列表** 多站分页+每站指标+排序 | `get_site_list`,`sort_by` 7 维、>50 站缓存 | 🟡 `/sites` 有站点,无指标聚合列/排序 | 纯前端+轻量后端 |
| **IP/地区** IP TOP100 | `get_site_ip_total`,含地区/蜘蛛/恶意IP/是否封禁/下钻URI | 🟡 `top?kind=ip` 有榜,无恶意IP/封禁/下钻 | 部分后端 |
| 地区三级(国/省/市) | `get_site_area_total` | 🟠 `stats/regions` 有省级,无三级 | 后端扩展 |
| 地图可视化(中国省/世界国) | `get_site_map_date`,今日走实时分库 | 🟡 有 `GeoMap` 组件+`regions` | 纯前端接入 |
| 运营商统计 | `get_site_carrier_total` | ❌ 无(未采运营商) | 需采集+库 |
| **访客分析-10分钟活跃用户** | `get_ten_minutes_user`,滚动窗口 | 🟠 realtime 有 requests,无滚动去重UV | 后端补 |
| 访客分析-会话列表(多筛选) | `get_session_list`,入口/退出/包含URI/来路/地区/最小请求数 | ❌ 有 session 识别(供UV),无会话列表API | 后端新增 |
| 访客分析-会话足迹回放(停留时长) | `get_session_request_history` | ❌ 无 | 后端新增 |
| 访问明细+CSV导出 | `get_site_access_log`+`export_site_access_log` | 🟡 `/logs` 有多筛选游标分页;**无导出** | 导出=后端新增 |
| **客户端统计-浏览器分布** | `get_site_browser_total`,含机器/扫描器/蜘蛛三类 | ✅ `stats/clients` | 基本齐 |
| 客户端-UA明细TOP100 | `get_site_user_agent_total` | 🟡 `top?kind=ua` | 纯前端 |
| **URI/来源-URI TOP100**(下钻TOP5 IP) | `get_site_uri_total` | 🟡 `top?kind=uri` 无下钻 | 部分后端 |
| 来源TOP100(智能分类搜索引擎) | `get_site_referer_total`+`get_referer_msg` | 🟡 `top?kind=referer` 无来源分类 | 部分后端 |
| 请求方法(GET/POST)统计 | `get_site_method_total` | ❌ 采了 method,未聚合 | 后端补 |
| 蜘蛛访问URI统计 | `get_spider_uri_total` | ❌ 无 | 后端新增 |
| 自定义URI分组监控 | `get_site_custom_uri_total` 系列 | ❌ 无 | 后端新增 |
| **状态码统计**(单日/N天趋势/今日饼) | `get_site_status_total*` | ✅ `stats/status` | 基本齐 |

**核心报表小结**:约 6-7 成差距是**纯前端**(数据现成),其余是后端补聚合(小时颗粒度/QPS·耗时/上下行/method/下钻/滚动活跃用户)或后端新增(会话列表/足迹/导出)。**没有一项因采集缺字段而根本做不了**(仅运营商维度需要额外地理库)。

---

## 2. 日志与运维类(6 菜单)

| 宝塔功能点 | 宝塔实现要点 | or-monitor | 差距性质 |
|---|---|---|---|
| **网站日志**(多维筛选+反选+IP段/IPv6搜索) | `get_site_access_log`,条件取反、CIDR/通配 | 🟡 `/logs` 有基础筛选+游标分页 | 前端+筛选增强 |
| 日志详情(POST原文/IP链/自定义采集字段) | `get_site_access_log_find`+`record_post_data` | ❌ 无 | 需采集+后端 |
| **错误日志** | `get_site_error_log`+按错误源聚合 | 🟡 `Errors` 页骨架 | 前端 |
| **慢日志**(耗时阈值二次筛选) | `get_site_slow_log`,全局+站点两级阈值 | 🟡 有 slow_ms 配置+Errors页 | 前端+筛选 |
| **封禁IP**(内核ipfilter+WAF双向融合) | `shield_ip`/`unshield_ip`,永久/临时/网段,24天上限,btwaf 联动 | ❌ 完全无 | 大模块新增(且依赖防火墙) |
| 恶意IP情报库命中标记 | `check_malicious_ip` 读堡塔情报库 | ❌ 无 | 需情报源 |
| **全局设置-数据保留(天+大小)** | 5 类 day+size | 🟡 config 有 retention 天数,无大小上限 | 后端补 |
| 全局设置-采集过滤规则 | `filter_uri/ext/status/method/ua/host/ip` 黑名单 | ❌ 无(全量入库) | 后端新增 |
| 全局设置-CDN真实IP/百度CDN | `is_cdn`/`is_baidu_cdn` | 🟡 有 `is_cdn`(realip) | 基本齐 |
| 全局设置-POST记录/自定义采集字段 | `record_post_data`/`add_custom_collect` | ❌ 无 | 需采集+后端 |
| 全局设置-数据目录迁移 | `modify_db_path`+`DataMover` | ❌ 无 | 运维新增 |
| **统计服务-健康检查/自动修复** | `monitor_check.py` 全套(用户/权限/时区/配置/服务) | 🟡 有 `no_ingest` 零摄入告警 | 部分 |
| 统计服务-服务安装/启停(systemd) | `install.py` | N/A 容器化天然具备 | 定位不同 |
| 统计服务-分库策略 | 按日期分表 | ✅ 按站+按月分库 | 已有(更优) |
| CSV导出(访问/慢/错误源/封禁) | `export_data.py` 后台+进度条 | ❌ 无 | 后端新增 |
| 邮件报告(日/周/月PDF+附件) | `monitor_script.py`+`ReportManager` | ❌ 无 | 大模块新增 |

**日志运维小结**:日志查询侧 Go 版有骨架,差前端与筛选增强;**封禁IP、采集过滤、POST记录、自定义采集、CSV/PDF导出、邮件报告、数据迁移全部缺失**。其中"封禁IP+WAF联动""邮件报告"是重模块。

---

## 3. 蜘蛛 / SEO / 大屏

| 宝塔功能点 | 宝塔实现要点 | or-monitor | 差距性质 |
|---|---|---|---|
| **蜘蛛识别**(9大引擎+50+含AI爬虫) | UA关键字+IP段库(`spider_net.json`)+rDNS+宽松级别 | ✅ **纯rDNS双向验证+自学习到本地库**(比宝塔更先进) | 已有(方向更优) |
| 假蜘蛛判定 | `get_false_spider` | ✅ rDNS 验证失败即 bot | 已有 |
| 蜘蛛×时间统计 | `get_site_spider_total*` | 🟡 `/spiders` 有抓取量 | 前端 |
| 蜘蛛×URI统计 | `get_spider_uri_total` | ❌ 无 | 后端新增 |
| 蜘蛛访问日志(独立库) | `get_site_spider_log` | ❌ 无 | 后端新增 |
| 蜘蛛深度分析(自定义IP段/URI规则逐日) | `SpiderIPAnalysis/URIAnalysis` | ❌ 无 | 后端新增 |
| 手动绑定蜘蛛IP | `add/del_custom_ip` | ❌ 无(自学习替代) | 定位不同 |
| **robots.txt 管理/生成/批量下发** | `RoBots` 全套 | ❌ 无 | 独立模块 |
| **主动推送/收录提交**(百度token/必应apikey) | `SpiderAPI` 体系,AES加密凭据,定时 | ❌ 无 | **独立SEO域** |
| **SEO-URI收集/收录库** | `SeoUriData` | ❌ 无 | **独立SEO域** |
| **Sitemap生成**(移动端/xml.gz/分页/自动启用) | `SiteMap` 类 | ❌ 无 | **独立SEO域** |
| **死链检测+百度死链文件** | `BadSeoUri` | ❌ 无 | **独立SEO域** |
| **百度站长对接**(索引量/抓取压力/sitemap提交,Cookie登录) | `BaiduZZApi`+`baidu/`登录页 | ❌ 无 | **独立SEO域,高维护成本** |
| **360站长对接**(扫码登录/收录/流量) | `ZZ360Api`+`zz360/`扫码页 | ❌ 无 | **独立SEO域,高维护成本** |
| **大屏管理**(7类卡片:总览/TOP5站/蜘蛛/地图/客户端/状态码异常/访客流) | `get_overview_all` 等,固定卡片非拖拽 | ❌ 无 | 独立可视化模块 |

**蜘蛛/SEO/大屏小结**:蜘蛛**识别内核 Go 版已具备且方向更先进**(纯 rDNS 自学习 vs 宝塔的 IP段库+rDNS),缺的是统计维度(蜘蛛×URI/日志/深度分析);**SEO 优化整块(收录/sitemap/死链/主动推送/百度360站长对接)是一个独立产品域**,和"网站访问监控"不是同一件事;大屏是独立可视化项目。

---

## 4. 差距归类总账

| 类别 | 纯前端(数据现成) | 后端补聚合(表/字段已在) | 后端/采集新增 | 独立模块/产品域 |
|---|---|---|---|---|
| 核心报表 | 指标卡、时间范围、三视图、UA榜、地图接入、网站列表指标列 | 小时颗粒度、QPS·耗时、上下行、method、下钻TOP5IP、来源分类、滚动活跃用户、三级地区 | 会话列表、会话足迹、访问明细导出 | — |
| 日志运维 | 错误/慢日志前端、筛选增强 | 保留大小上限 | 采集过滤规则、POST记录、自定义采集、CSV导出、数据迁移 | 封禁IP+WAF联动、邮件/PDF报告、恶意IP情报 |
| 蜘蛛/SEO/大屏 | 蜘蛛统计前端 | — | 蜘蛛×URI、蜘蛛日志、蜘蛛深度分析 | robots、主动推送、SEO收录、sitemap、死链、百度/360站长、大屏 |

---

## 5. 对齐路线图(分层,建议按 P0→P3 推进)

### P0 — 核心报表产品化(最高性价比,数据几乎全现成)
1. 后端小改(4 项):realtime 增 QPS/平均耗时/上下行拆分;trend 增小时/天颗粒度(用 `hourly_stats`);滚动 10 分钟活跃用户;top 增 method 维度。
2. 前端重做单站仪表盘 `Site.vue`:6 指标卡(带环比,前端发两次区间)、时间范围快捷、颗粒度切换、QPS/耗时/上下行双图、活跃用户 mini 图。
3. 前端补:网站列表(指标列+排序)、UA 榜、地图接入 regions、总览/图表/列表三视图。
**产出**:概览页视觉与维度对齐截图。工作量:前端为主 + 后端 4 处小改。

### P1 — 日志运维补强(监控本分)
1. 会话分析:会话列表(多筛选)+ 足迹回放(需后端新增 session 查询)。
2. 访问/慢/错误日志前端完善 + 筛选增强(反选、IP段/IPv6)。
3. 采集过滤规则(filter_uri/ext/status…,减少噪声入库,顺带治理你线上那 442 条 pending)。
4. 数据保留"大小上限"补齐。
5. CSV 导出(访问明细/慢日志)。
**产出**:日志与访客深度分析可用。工作量:后端为主。

### P2 — 蜘蛛深化(契合定位)
1. 蜘蛛×URI 统计、蜘蛛访问日志。
2. (可选)蜘蛛深度分析(自定义 IP段/URI 规则逐日)。
**产出**:蜘蛛报表对齐。工作量:后端中等。

### P3 — 重模块(建议**暂缓或单独立项**,理由见第 6 节)
- 封禁IP + 防火墙/WAF 联动
- 邮件/PDF 定时报告
- 大屏管理
- **SEO 优化整块**(收录/sitemap/死链/主动推送/百度·360站长对接)

---

## 6. 工程判断与取舍建议

1. **P0/P1 值得全做**——这是"网站监控"的本分,且数据基础全在,ROI 最高。
2. **P2 值得做**——蜘蛛是你明确要的差异化,且 Go 版 rDNS 自学习方向已领先宝塔,补齐统计维度即可。
3. **SEO 整块(P3)建议不纳入 or-monitor**:
   - 它是**独立产品域**(收录/sitemap/死链/主动推送),和访问监控是两件事;
   - 百度/360 站长对接靠**抓 Cookie/扫码登录**,官方一改就失效,**维护成本极高**;
   - 宝塔把它塞进"监控报表"是面板生态使然,独立应用背这个包袱不划算。
   - 若确有需求,建议**单独立项**为 `or-seo`,不污染监控内核。
4. **封禁IP**:容器化场景下的 IP 封禁与宿主防火墙/WAF 强耦合,跨环境不通用;建议降级为"标记恶意IP + 导出规则"给外部执行,而非内置内核级 ipfilter。
5. **大屏**:可作为 P0 完成后的"只读多站汇总页",复用已有聚合,轻量实现,不必照搬宝塔 7 卡片。

---

## 7. 需你拍板

"全面产品化对齐"若指**监控本分对齐**(P0+P1+P2),方向清晰、性价比高,建议按此推进;若指**连 SEO/站长/大屏一起搬**(P3),则等于把 or-monitor 变成"监控+SEO 套件",工作量翻数倍且引入高维护负担,建议至少把 SEO 拆出去单独立项。请圈定要落地的层级。
