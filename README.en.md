# or-monitor

English | [简体中文](README.md)

A lightweight website monitoring app for **containerized OpenResty**. Deploys as a single-machine Docker / docker-compose sidecar. Built with **a single Go binary + SQLite + an embedded Vue dashboard**. It ingests access logs in real time via nginx syslog and provides multi-dimensional reports: traffic, PV/UV, status codes, crawlers, clients, and geography.

Redesigned and reimplemented from the architecture ideas of Baota Panel's "Website Monitoring Report" plugin — decoupled from any control panel and built for containers.

---

## Features

- **Non-intrusive ingestion**: OpenResty needs only two config lines (`log_format` + `access_log syslog:...`) to push JSON logs over UDP to the monitor container. nginx handles it asynchronously — zero performance impact on your service.
- **Enrichment pipeline**: real client-IP recovery (CDN provider binding + right-most XFF to resist spoofing), GeoIP, UA parsing (browser/OS/device), **crawler identification via pure rDNS forward-confirmed verification** (no bundled third-party IP DB; self-learned into a local store), and session tracking.
- **Semi-automatic site splitting**: auto-groups by `$http_host`; a new domain first lands in `__default__` as "pending", and you promote it to a standalone site with one click in the UI (prevents Host flooding and path injection).
- **Exact metrics**: `requests = pv + spider_count + pending_count + bot_count` (a daily identity that is self-verifiable); UV uses HyperLogLog with cross-day merge for accurate deduplication.
- **Per-site + per-month sharding**: one SQLite DB per site, detail data sharded by month, expiry by file deletion (no VACUUM); each DB has a dedicated serial writer goroutine, WAL mode.
- **Full dashboard**: Vue 3 + ECharts, 7 pages (Overview / Site dashboard / Logs / Errors & slow requests / Crawlers / Visitors incl. geo map / Settings), packed into the binary via `go:embed`.
- **Single-user auth**: bcrypt password + in-memory token protecting all APIs.
- **Operability**: hot-reloadable retention policy, dual-threshold disk protection, zero-ingest alert, schema migration framework.

---

## Architecture

```
┌─────────────────────── Docker host ───────────────────────┐
│  ┌────────────┐  syslog UDP(JSON)   ┌────────────────────┐ │
│  │ OpenResty  │ ───────────────────▶ │  monitor (Go)      │ │
│  │  container │  static IP:5140      │ Ingest→Pipeline→   │ │
│  │ log_format │                      │ Aggregate→Storage  │ │
│  │ access_log │        browser :8080▶│ HTTP API + web UI  │ │
│  └────────────┘                      │ (SQLite, /data)    │ │
│                                       └────────────────────┘ │
└──────────────────────────────────────────────────────────────┘
```

Five components in one Go process (chained via channels): **Ingest** (UDP receive + source allowlist + byte-limited queue) → **Pipeline** (frame strip / parse / enrich) → **Aggregator** (per-minute aggregation + HLL + roll-up) → **Storage** (per-site/per-month sharding, single-writer goroutine) → **HTTP** (query API + embedded frontend).

---

## Quick start

### docker-compose (recommended)

```bash
cd deploy
docker compose up -d --build
```

- Dashboard: `http://127.0.0.1:8080` (bound to localhost by default)
- On first start a random password is generated into `/data/initial_password` inside the container (`docker compose exec monitor cat /data/initial_password`). Change it under "Settings" after logging in.
- OpenResty ingestion config: see `deploy/openresty/00-monitor.conf` (put it in the http block). The syslog target is the monitor container's static IP `172.31.88.10:5140`.

> **Note**: the monitor container must use a fixed static IP — nginx resolves the syslog target hostname only once at config load, so recreating the container with a new IP would silently drop logs. The compose file already pins a static IP.

### Local development

```bash
# 1. Build the frontend (output goes to internal/api/dist for go:embed)
cd web && npm install && npm run build && cd ..

# 2. Run the backend (custom data dir)
OR_MONITOR_DATA=/tmp/ormon-data go run ./cmd/monitor

# Frontend hot-reload: cd web && npm run dev (vite proxies /api to :8080)
```

---

## GeoIP (geography feature)

Due to MaxMind's EULA, the GeoLite2 database is **not bundled** in the image. Register a MaxMind account, download `GeoLite2-City.mmdb`, and place it in the data volume at `/data/geoip/`; when absent, the geography feature degrades gracefully while everything else keeps working. The China provincial map GeoJSON uses the public Alibaba DataV.GeoAtlas data (bundled with the frontend source).

---

## Configuration (`/data/config.yaml`, auto-generated on first run)

| Key | Description | Default |
|---|---|---|
| `timezone` | Timezone (empty → container TZ, fallback UTC); immutable after first write | UTC |
| `listen.syslog` / `listen.http` | Listen ports | `:5140` / `:8080` |
| `auth.password_bcrypt` | bcrypt password (empty → random on first run) | — |
| `ingest_source_allow` | syslog source IP allowlist (CIDR) | compose subnet |
| `ingest.is_cdn` | Enable real-IP recovery | true |
| `slow_ms` | Slow-request threshold (ms) | 1000 |
| `retention.detail_days` | Detail retention days (month-DB granularity) | 31 |
| `retention.{minute,hourly,daily}_days` | Aggregate retention | 7/90/365 |

---

## API overview (`/api/v1`, all require `Authorization: Bearer <token>` except login)

| Endpoint | Description |
|---|---|
| `POST /auth/login` `POST /auth/password` | Login for token / change password |
| `GET /system/status` | Dropped count, zero-ingest flag |
| `GET /sites` `GET /sites/pending` | Standalone / pending sites |
| `POST /sites/{id}/promote` `/ignore` `/merge` | Site management |
| `GET /realtime` | Last-5-minutes realtime curve |
| `GET /stats/trend` `/stats/uv` | Minute trend / UV |
| `GET /stats/top?kind=uri\|ip\|referer\|ua` | Top rankings |
| `GET /stats/status` `/stats/clients` `/stats/regions` | Status code / client / region distribution |
| `GET /spiders` | Crawler crawl volume |
| `GET /logs` | Access logs (multi-filter + cursor pagination) |
| `GET/PUT /config` | Retention policy hot-reload |

---

## Project layout

```
or-monitor/
├── cmd/monitor/main.go        # wiring: config→ingest→pipeline→aggregate→storage→api
├── internal/
│   ├── ingest/pipeline: syslogframe, logentry, realip, hostnorm,
│   │   uaparse, geoip, spiderrule, rdns, spiderverify, session, enrich
│   ├── aggregate/ storage/ detaildb/ dbmanager/ detailbuf/ backfill/
│   │   detailquery/ metadb/ siteresolver/ retention/ migrate/ realtime/
│   ├── auth/                  # authentication
│   └── api/                   # HTTP endpoints + go:embed frontend (dist/)
├── web/                       # Vue 3 + Vite + ECharts frontend source
├── assets/spider_rules.json   # crawler rule set
├── deploy/                    # Dockerfile, docker-compose.yml, openresty snippet
└── docs/superpowers/          # design specs and implementation plans
```

Design docs in `docs/superpowers/specs/`, phased implementation plans in `docs/superpowers/plans/`.

---

## Conventions

- Go 1.25; SQLite driver `modernc.org/sqlite` (pure Go, no cgo).
- TDD throughout, small commits; each SQLite DB has a single serial writer goroutine.
- Commit only after `go test ./...` is green and `go build ./...` passes.

---

## Status

v1 is feature-complete: the core ingestion pipeline, enrichment & multi-site sharding, full query API & auth, and the Vue dashboard are all implemented, tested, and verified end-to-end.

**Deferred to v1.1**: GeoIP qqwry alternative, hot-reload of crawler/filter rules, multi-node aggregation, alerting, PDF export.

## License

[MIT](LICENSE)
