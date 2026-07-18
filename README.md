# or-monitor

[English](README.en.md) | 简体中文

适用于**容器化 OpenResty** 的轻量网站监控应用。单机 Docker / docker-compose sidecar 部署，**Go 单二进制 + SQLite + 内嵌 Vue 报表前端**，通过 nginx syslog 实时采集访问日志，提供流量、PV/UV、状态码、蜘蛛、客户端、地域等多维度报表。

参考宝塔面板「网站监控报表」的架构思路重新设计实现，去除面板耦合，面向容器场景。

---

## 特性

- **零侵入采集**：OpenResty 侧只需两段配置（`log_format` + `access_log syslog:...`），经 UDP 把 JSON 日志推给监控容器；nginx 原生异步，对业务无性能影响。
- **富化管道**：真实 IP 还原（CDN 提供商绑定 + XFF 右取防伪造）、GeoIP 归属地、UA 解析（浏览器/OS/设备）、**纯 rDNS 双向验证的蜘蛛识别**（不打包第三方 IP 库，自学习沉淀到本地）、会话识别。
- **半自动分站**：按 `$http_host` 自动归组，新域名先进 `__default__` 待确认，UI 一键升级为独立站点（杜绝 Host 洪泛与路径注入）。
- **精确口径**：`requests = pv + spider_count + pending_count + bot_count`（日级恒等式可自证）；UV 用 HyperLogLog、跨天 merge 精确去重。
- **按站+按月分库**：每站独立 SQLite，明细按月分库，过期删文件（免 VACUUM）；每库专属写协程串行写、WAL。
- **完整报表前端**：Vue 3 + ECharts，7 个页面（总览/仪表盘/明细/错误慢请求/蜘蛛/访客含地域地图/设置），`go:embed` 打包进二进制。
- **单用户鉴权**：bcrypt 密码 + 内存 token，保护全部 API。
- **可运维**：保留策略热更新、双阈值磁盘保护、零摄入告警、schema 迁移框架。

---

## 架构

```
┌─────────────────────── Docker 主机 ───────────────────────┐
│  ┌────────────┐  syslog UDP(JSON)   ┌────────────────────┐ │
│  │ OpenResty  │ ───────────────────▶ │  monitor 容器 (Go) │ │
│  │  容器      │  固定IP:5140         │ Ingest→Pipeline→   │ │
│  │ log_format │                      │ Aggregate→Storage  │ │
│  │ access_log │        浏览器 :8080▶ │ HTTP API+内嵌前端  │ │
│  └────────────┘                      │ (SQLite, /data 卷) │ │
│                                       └────────────────────┘ │
└──────────────────────────────────────────────────────────────┘
```

单 Go 进程五组件（channel 串联）：**Ingest**（UDP 收包 + 来源白名单 + 字节限流队列）→ **Pipeline**（剥帧/解析/富化）→ **Aggregator**（分钟聚合 + HLL + 上卷）→ **Storage**（按站按月分库、单写协程）→ **HTTP**（查询 API + 内嵌前端）。

---

## 快速开始

### docker-compose（推荐）

```bash
cd deploy
docker compose up -d --build
```

- 报表 UI：`http://127.0.0.1:8080`（默认只绑本机）
- 首次启动会在数据卷生成随机密码，写入容器内 `/data/initial_password`（`docker compose exec monitor cat /data/initial_password`），登录后可在「设置」改密。
- OpenResty 采集配置见 `deploy/openresty/00-monitor.conf`（放入 http 块），syslog 目标为 monitor 容器固定 IP `172.31.88.10:5140`。

> **注意**：monitor 容器必须使用固定静态 IP——nginx 对 syslog 目标域名只在配置加载时解析一次，容器重建换 IP 会导致日志静默丢失。compose 已配好静态 IP。

### 本地开发运行

```bash
# 1. 构建前端（产物输出到 internal/api/dist，供 go:embed）
cd web && npm install && npm run build && cd ..

# 2. 运行后端（自定义数据目录）
OR_MONITOR_DATA=/tmp/ormon-data go run ./cmd/monitor

# 前端热更新开发：cd web && npm run dev（vite 代理 /api 到 :8080）
```

---

## GeoIP（地域功能）

因 MaxMind EULA 限制，镜像**不内置** GeoLite2 数据库。需自行注册 MaxMind 账号下载 `GeoLite2-City.mmdb` 放入数据卷 `/data/geoip/`；缺失时地域功能自动降级、其余功能不受影响。中国省级地图 GeoJSON 使用阿里 DataV.GeoAtlas 公共数据（已随前端源码打包）。

---

## 配置（`/data/config.yaml`，首启自动生成）

| 键 | 说明 | 默认 |
|---|---|---|
| `timezone` | 时区（空取容器 TZ，缺省 UTC）；入库后不可变 | UTC |
| `listen.syslog` / `listen.http` | 监听端口 | `:5140` / `:8080` |
| `auth.password_bcrypt` | 密码 bcrypt（空则首启随机生成） | — |
| `ingest_source_allow` | syslog 来源 IP 白名单（CIDR） | compose 子网 |
| `ingest.is_cdn` | 是否启用真实 IP 还原 | true |
| `slow_ms` | 慢请求阈值(ms) | 1000 |
| `retention.detail_days` | 明细保留天数（月库粒度） | 31 |
| `retention.{minute,hourly,daily}_days` | 各级聚合保留 | 7/90/365 |

---

## API 概览（`/api/v1`，除登录外均需 `Authorization: Bearer <token>`）

| 端点 | 说明 |
|---|---|
| `POST /auth/login` `POST /auth/password` | 登录换 token / 改密码 |
| `GET /system/status` | 摄入丢弃数、零摄入标志 |
| `GET /sites` `GET /sites/pending` | 独立站点 / 待确认站点 |
| `POST /sites/{id}/promote` `/ignore` `/merge` | 站点管理 |
| `GET /realtime` | 近 5 分钟实时曲线 |
| `GET /stats/trend` `/stats/uv` | 分钟趋势 / UV |
| `GET /stats/top?kind=uri\|ip\|referer\|ua` | Top 排行 |
| `GET /stats/status` `/stats/clients` `/stats/regions` | 状态码 / 客户端 / 地域分布 |
| `GET /spiders` | 蜘蛛抓取 |
| `GET /logs` | 访问明细（多条件 + 游标分页） |
| `GET/PUT /config` | 保留策略等热更新 |

---

## 项目结构

```
or-monitor/
├── cmd/monitor/main.go        # 组装：config→ingest→pipeline→aggregate→storage→api
├── internal/
│   ├── ingest/ pipeline 相关: syslogframe, logentry, realip, hostnorm,
│   │   uaparse, geoip, spiderrule, rdns, spiderverify, session, enrich
│   ├── aggregate/ storage/ detaildb/ dbmanager/ detailbuf/ backfill/
│   │   detailquery/ metadb/ siteresolver/ retention/ migrate/ realtime/
│   ├── auth/                  # 鉴权
│   └── api/                   # HTTP 端点 + go:embed 前端（dist/）
├── web/                       # Vue 3 + Vite + ECharts 前端源码
├── assets/spider_rules.json   # 蜘蛛规则库
├── deploy/                    # Dockerfile, docker-compose.yml, openresty 片段
└── docs/superpowers/          # 设计规格(spec) 与 实施计划(plans)
```

设计文档见 `docs/superpowers/specs/`，分阶段实施计划见 `docs/superpowers/plans/`。

---

## 开发约定

- Go 1.25；SQLite 驱动 `modernc.org/sqlite`（纯 Go，免 cgo）。
- 全程 TDD、小步提交；每个 SQLite 库单写协程串行写。
- `go test ./...` 全绿、`go build ./...` 通过后再提交。

---

## 状态

v1 功能完整：核心采集管道、富化与多站分库、完整查询 API 与鉴权、Vue 报表前端均已实现，测试通过、端到端验证通过。

**推迟到 v1.1**：GeoIP qqwry 备选、蜘蛛/过滤规则热更新、多机汇聚、告警通知、PDF 导出。

## 许可证

[MIT](LICENSE)
