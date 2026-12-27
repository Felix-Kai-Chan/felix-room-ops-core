<div align="center">

# felix-room-ops-core

**Real-time multiplayer social-deduction game platform × AI Agent sidecar**

A horizontally scalable multi-room game backend (Werewolf and Killer 3.0), four standalone frontends, and an Ops Control Plane with tool whitelists, dry-run drafts, human approvals, audit trails, and LLM fallback.

[![CI](https://github.com/Felix-Kai-Chan/felix-room-ops-core/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Felix-Kai-Chan/felix-room-ops-core/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Node](https://img.shields.io/badge/Node-22-5FA04E?logo=nodedotjs&logoColor=white)](.github/workflows/ci.yml)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white)](docker-compose.yml)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)](apps/game-portal/package.json)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)](apps/game-portal/package.json)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](docker-compose.yml)

[中文](README.md) · **English**

</div>

---

## Navigation

[Highlights](#highlights) · [System Architecture](#system-architecture) · [Frontends and Screenshots](#frontends-and-screenshots) · [Quick Start](#quick-start) · [Script Reference](#script-reference) · [Frontend Manuals](#frontend-manuals) · [Game Rules Summary](#game-rules-summary) · [Project Layout](#project-layout) · [API Summary](#http--websocket-api-summary) · [Agent API](#agent-api-and-configuration) · [Environment Variables](#environment-variables) · [Testing and Quality](#testing-and-quality) · [Current Status](#current-status) · [Related Documentation](#related-documentation)

---

## Highlights

| Module | What you get |
|---|---|
| 🎮 **Player frontends** | Moonlight Playground (portal) · Werewolf · Killer 3.0, all with one-click demos, matchmaking, spectating, and AI commentary |
| 🛠 **Ops frontend** | Ops Control Plane: live monitoring, room governance, Agent Runs, approval queue, eval & guardrails, live zh/EN switch |
| ⚙️ **Backend** | Go single-writer room actors + pluggable RuleSets + event log/checkpoints + in-memory/PostgreSQL Store + multi-replica leases and fencing |
| 🤖 **AI Agent sidecar** | `delegate` / `ops_agent` / `review_coach` / `commentary`; read-only tool whitelist, dry-run drafts, human approval + stale checks, audit, LLM fallback to rule planner |
| 📚 **Docs** | [Frontend Manual (English)](docs/manual/en/frontends.md) · [中文使用说明书](docs/manual/zh/frontends.md) · architecture diagram · full UI screenshots |

---

## System Architecture

![System architecture](docs/assets/system-architecture.svg)

| Layer | Key capabilities |
|---|---|
| **Frontends** | Portal `:5180`, Werewolf `:5175`, Killer 3.0 `:5176`, Ops `:5177` |
| **Gateway** | REST `/api/v1/*` + WebSocket `/api/v1/rooms/{id}/ws`; guest HMAC auth, action idempotency, per-player rate limits, transparent owner forwarding |
| **Room layer** | Single-writer actor, bounded inbox, FSM, event log (`seq` / checkpoint / `after` backfill), panic isolation |
| **Rulesets** | Werewolf Seer/Witch/Hunter/Idiot (12 / 16 players), Killer 3.0 (9 / 12 / 16 players) |
| **Agent sidecar** | `delegate` / `ops_agent` / `review_coach` / `commentary`; read-only tool whitelist, dry-run drafts, approval + stale validation, audit, LLM fallback to rule planner |
| **Storage & observability** | In-memory Store (local demo) or PostgreSQL (rooms, events, checkpoints, leases/fencing, idempotency keys, rate-limit buckets, Agent data); `/metrics`, structured logs, OTLP tracing, Prometheus/Grafana/Loki, pprof, backup/restore |

---

## Frontends and Screenshots

| Frontend | Directory | URL | Detailed manual |
|---|---|---|---|
| Moonlight Playground (Portal) | `apps/game-portal` | <http://127.0.0.1:5180/> | [English](docs/manual/en/frontends.md#1-moonlight-playground-portal-5180) / [中文](docs/manual/zh/frontends.md#1-月光游戏厅总入口5180) |
| Werewolf | `apps/werewolf-web` | <http://127.0.0.1:5175/> | [English](docs/manual/en/frontends.md#2-werewolf-5175) / [中文](docs/manual/zh/frontends.md#2-狼人杀5175) |
| Killer 3.0 | `apps/killer3-web` | <http://127.0.0.1:5176/> | [English](docs/manual/en/frontends.md#3-killer-30-5176) / [中文](docs/manual/zh/frontends.md#3-杀手-305176) |
| Ops Control Plane | `apps/ops-web` | <http://127.0.0.1:5177/> | [English](docs/manual/en/frontends.md#4-ops-control-plane-5177) / [中文](docs/manual/zh/frontends.md#4-ops-control-plane5177) |

### Moonlight Playground (Portal)

<p align="center">
  <img src="docs/assets/screenshots/portal.png" alt="Moonlight Playground portal" width="820" />
</p>

- Choose Werewolf or Killer 3.0; both tables offer **Enter table**, **One-click demo**, and **Invite friends**
- No registration; demo mode auto-creates local guests

### Werewolf

| Landing page | Table in demo mode |
|---|---|
| ![Werewolf landing page](docs/assets/screenshots/werewolf-landing.png) | ![Werewolf table in demo mode](docs/assets/screenshots/werewolf-game.png) |

- Warm parchment table; 6 / 9 / 12 / 16 seats, standard 12 / 16-player Seer/Witch/Hunter/Idiot board
- Create room, matchmaking queue, spectate by room ID, one-click demo via `?demo=1`
- In-table phase banner, seat status, private intel, available actions, Storyteller notes (read-only AI commentary), Manor chronicle (event stream)
- End screen reveals all roles and nightly checks/kills

### Killer 3.0

| Landing page | Table in demo mode |
|---|---|
| ![Killer 3.0 landing page](docs/assets/screenshots/killer3-landing.png) | ![Killer 3.0 table in demo mode](docs/assets/screenshots/killer3-game.png) |

- Retro case-file style; 6 / 9 / 12 / 16 seats, standard presets 9 / 12 / 16
- Killer, Police, Doctor, Sniper, Civilian; matchmaking queue, listen-in by case number, `?demo=1` demo
- Phase timeline `NIGHT → ANNOUNCE → SPEECH → VOTE → VERDICT`, plus script playback, all speech/commentary, last words and case-closed screen
- Full rules: doctor empty shots/heal, sniper pierce, tie PK, three win modes

### Ops Control Plane

| Overview (Chinese) | Overview (English) |
|---|---|
| ![Ops overview (Chinese)](docs/assets/screenshots/ops-overview-zh.png) | ![Ops Overview (English)](docs/assets/screenshots/ops-overview-en.png) |

<p align="center">
  <img src="docs/assets/screenshots/ops-rooms.png" alt="Ops Rooms page" width="820" />
</p>

- **Overview**: active rooms, WS connections, events/sec, alive players, pending drafts, Agent runs; live throughput, Agent source distribution, room & node matrix, active alerts, live event stream, recent runs
- **Rooms**: search, refresh, `X-Admin-Token`, create Ops demo room, enter room, force close room
- **Agent Runs**: filter by trace/room/summary; choose room and scenario (`ops_agent` / `review_coach` / `commentary` / `delegate`); view Span waterfall, tokens, cost, drafts, approval decisions
- **Approvals**: central queue, approve/reject, stale-draft blocking, room audit ledger
- **Eval & Guardrails**: whitelist tool matrix, offline eval baseline, prompt versions, dry-run config delivery (MOCK)
- `中文 / EN` toggle in the header switches the Ops UI live

---

## Quick Start

### Option A: One-command Local Demo (recommended)

```bash
# Portal + Werewolf + Killer 3.0 + Ops + backend (in-memory Store)
./scripts/demo.sh all

# Portal + both game clients + backend (no Ops)
./scripts/demo.sh portal

# Start individually
./scripts/demo.sh werewolf   # opens Werewolf ?demo=1 automatically
./scripts/demo.sh killer3    # opens Killer 3.0 ?demo=1 automatically
./scripts/demo.sh ops        # Ops only
```

> `OPEN=0 ./scripts/demo.sh all` skips opening the browser.
>
> Override ports with `API_PORT`, `PORTAL_PORT`, `WEREWOLF_PORT`, `KILLER3_PORT`, `OPS_PORT`.
>
> The demo backend uses an in-memory Store; restarting clears rooms. Logs: `/tmp/felix-demo-*.log`.

### Option B: One-command Concurrent Demo (37 × 16-player + 34 × 12-player)

```bash
# Close old rooms, then run 71 games concurrently (Werewolf / Killer3 interleaved)
./scripts/test-concurrent.sh --clean

# Run tests and keep existing old rooms
./scripts/test-concurrent.sh

# Only close old rooms
./scripts/test-concurrent.sh --clean-only

# Run 37/34 for each game separately (142 games total)
./scripts/test-concurrent.sh --each
```

By default it runs `37 × 16-player + 34 × 12-player` (71 rooms) in parallel through complete games—ideal for watching active rooms, event throughput, and the room matrix in Ops. Per-phase delay defaults to `750ms`; room details are written to `/tmp/felix-concurrent-demo-rooms.txt`.

### Option C: Local Development (PostgreSQL + legacy console)

```bash
./scripts/dev.sh
# Start services without opening a browser
OPEN=0 ./scripts/dev.sh --no-open
```

When Docker is available, it starts PostgreSQL (mapped to `5433`), backend on `:10000`, and the legacy `web/` console on `:5178` with `?demo=1`; otherwise it falls back to the in-memory Store.

### Option D: Docker Compose

```bash
docker compose up --build
curl -s http://localhost:10000/healthz

# Full test suite in-container (including PG integration tests)
docker compose --profile test run --rm store-test
```

---

## Script Reference

All scripts live in `scripts/` and are executable unless noted.

### Launch, Demo, and Concurrency

| Script | Purpose | Typical usage |
|---|---|---|
| `scripts/demo.sh` | One-command local demo: reuse/start in-memory backend and launch selected frontends | `./scripts/demo.sh [portal\|werewolf\|killer3\|ops\|all]`; `OPEN=0`, custom ports |
| `scripts/test-concurrent.sh` | **One-command concurrent test entry**: health check, then invokes `concurrent-demo.mjs`; supports old-room cleanup and passes all flags through | `./scripts/test-concurrent.sh [--clean\|--clean-only\|--each\|--rooms16 N\|--rooms12 N\|--phase-delay 750ms\|--close-after]` |
| `scripts/concurrent-demo.mjs` | Concurrent demo engine (Node 18+): creates rooms concurrently, reads every seat's view, advances full games, writes room details; supports admin batch close | `node scripts/concurrent-demo.mjs --help` |
| `scripts/dev.sh` | Local dev launcher: optional Docker PG, migrations, backend build/start, legacy `web/` auto-login demo | `./scripts/dev.sh [--no-open] [--no-demo] [--seats=6]` |
| `scripts/demo-lib.sh` | Shared helpers (`build_demo_bin` / `start_server` / `stop_servers`) sourced by other scripts; not run directly | `source scripts/demo-lib.sh` |

### Load, Soak, and Fault Drills

| Script | Purpose | Typical usage |
|---|---|---|
| `scripts/soak.sh` | Multi-round soak load: repeated loadtest plus `/metrics` snapshot | `ROUNDS=3 DURATION=30s ROOMS=4 ./scripts/soak.sh`; `BASE` / `ADMIN_TOKEN` |
| `scripts/m3-load.sh` | Lightweight HTTP load: view/events reads plus a few advances; RPS and p50/p95/p99 | `ROOMS=2 PLAYERS=12 DURATION=10s CONCURRENCY=16 ./scripts/m3-load.sh http://127.0.0.1:10000` |
| `scripts/m6-ws-load.sh` | WebSocket concurrent connection load (`cmd/wsloadtest`) | `ROOMS=10 SEATS=12 DURATION=15s ./scripts/m6-ws-load.sh` |
| `scripts/m3-drill.sh` | Fault drill: lease takeover, fencing, cross-instance idempotency, owner forwarding, WS takeover, inbox backpressure | Requires disposable `TEST_DATABASE_URL=... ./scripts/m3-drill.sh` |
| `scripts/demo-owner-failover.sh` | Start two servers A/B, `kill -9` owner, verify client reconnect, lease takeover, `after` backfill | Requires `DATABASE_URL`, `go`, `curl`, `jq` (`psql` optional) |
| `scripts/chaos.sh` | Chaos entry: `suite` (lease/fencing/WS/Agent degradation tests), `owner-kill` (runs failover script), `llm-timeout` (offline Agent degradation eval) | `TEST_DATABASE_URL=... ./scripts/chaos.sh suite`; `DATABASE_URL=... ./scripts/chaos.sh owner-kill` |
| `scripts/backup-restore.sh` | PostgreSQL backup/restore drill: `pg_dump` → recreate temp DB → `pg_restore` → row-count verification | `DATABASE_URL=... ./scripts/backup-restore.sh`; `RESTORE_DB` / `DUMP` overrides |
| `scripts/staging-smoke.sh` | Staging/prod smoke: `/healthz`, admin `/metrics`, guest room, dry-run `ops_agent` | `BASE=https://... ADMIN_TOKEN=... ./scripts/staging-smoke.sh` |

### Agent, Kubernetes, and Release Operations

| Script | Purpose | Typical usage |
|---|---|---|
| `scripts/m5-eval.sh` | Agent offline eval: runs `TestAgentOfflineEval` for tool/action accuracy and unauthorized-write blocking | `./scripts/m5-eval.sh` |
| `scripts/demo-agent-approval.sh` | Agent round-trip demo: start backend → create room → `ops_agent` dry-run → human approve → query audit | `./scripts/demo-agent-approval.sh` (requires `go`, `curl`, `jq`) |
| `scripts/k8s-validate.sh` | Render and validate `deploy/k8s/overlays/{staging,production}` (Deployment / HPA / PDB / Job / NetworkPolicy); outputs `/tmp/felix-*.yaml` | `./scripts/k8s-validate.sh` (requires `kubectl`) |
| `scripts/k8s-local.sh` | One-command local kind deployment: cluster, images, Postgres, secret, staging overlay | `./scripts/k8s-local.sh` (requires `docker`, `kubectl`, `kind`, `go`, `npm`) |
| `scripts/k8s.sh` | Existing-cluster deploy / login / status (port-forward frontend and open `?demo=1`) | `./scripts/k8s.sh deploy staging`, `./scripts/k8s.sh login staging`, `./scripts/k8s.sh status staging` |

> **Concurrency notes**: `scripts/test-concurrent.sh` targets `http://127.0.0.1:10000` by default (`FELIX_BASE_URL` overrides this); use `--admin-token` or `ADMIN_TOKEN` outside local demos. `scripts/concurrent-demo.mjs` directly supports `--base`, `--rooms16`, `--rooms12`, `--each`, `--phase-delay`, `--create-concurrency`, `--seed`, `--clean`, `--clean-only`, `--close-after`, `--admin-token`, and `--out`; run `--help` for details.

### Frontend npm Commands

```bash
# Local dev for a single frontend
cd apps/werewolf-web && npm run dev     # :5175
cd apps/killer3-web  && npm run dev     # :5176
cd apps/ops-web     && npm run dev      # :5177
cd apps/game-portal && npm run dev      # :5180

# Quality checks (see each package.json for exact scripts)
npm ci
npm run typecheck
npm test
npm run build
```

Legacy `web/` console (`:5178`, used by `scripts/dev.sh`):

```bash
cd web
npm run dev
npm run typecheck
npm test
npm run build
```

---

## Frontend Manuals

Full manuals (page elements, buttons, flows, screenshots, permissions, troubleshooting):

- **English**: [docs/manual/en/frontends.md](docs/manual/en/frontends.md)
- **中文**: [docs/manual/zh/frontends.md](docs/manual/zh/frontends.md)

---

## Game Rules Summary

### Werewolf (Seer / Witch / Hunter / Idiot)

- Roles: `Wolf` / `Seer` / `Witch` / `Hunter` / `Idiot` / `Villager`
- Standard boards:
  - `Preset12`: 4 wolves + Seer + Witch + Hunter + Idiot + 4 villagers
  - `Preset16`: 5 wolves + Seer + Witch + Hunter + Idiot + 7 villagers
- Phases: `night → announce → [hunter_shoot] → [last_words] → speech → vote → [vote_pk | hunter_shoot | last_words] → check_winner → (night | finished)`
- Night: wolf majority kill (can self-kill/abstain; tie = no kill); seer checks accumulate; witch has 1 antidote + 1 poison, mutually exclusive on the same night, self-save on night 1 only, antidote must match the current wolf target; poisoned hunter cannot shoot
- Day: night-1 deaths get last words, voted-out players get last words, later-night deaths do not; ties default to `pk` (or `no_elimination`)
  - Idiot: first voted out reveals, survives, permanently loses vote; subsequent elimination/night kill/poison kills normally
  - Hunter killed by wolves or voted out (not poisoned) enters `hunter_shoot`; may shoot or pass; winner re-evaluated after shooting
- Win: all wolves dead → good wins; all gods dead OR all villagers dead → wolves win (side elimination; absent side ignored)
- Config: `Settings{wolves,seers,witches,hunters,idiots,villagers}`, `Options{tie_mode}`

### Killer 3.0

- Roles: `Killer` / `Police` / `Doctor` / `Sniper` / `Civilian`; doctors and snipers are `0/1`, civilians fill the remainder
- Presets:
  - `Preset9`: 2 killers / 2 polices / 1 doctor / 0 snipers / 4 civilians
  - `Preset12`: 3 killers / 3 polices / 1 doctor / 1 sniper / 4 civilians
  - `Preset16`: 4 killers / 4 polices / 1 doctor / 1 sniper / 6 civilians
- Phases: `night → announce → [last_words] → speech → vote → [vote_pk] → [last_words] → check_winner → (night | finished)`
- Night (concurrent submissions; actions already submitted by a player killed that night still apply):
  - Killer majority target (self-kill/team-kill allowed); tie or empty = no kill
  - Police majority target shares check result (visible to all; returns only Killer / Not Killer)
  - Doctor can self-heal or heal empty: no knife + heal → empty-shot count +1, 2 empty shots kill; knife + heal → saved, no empty shot; `clear_shot_on_save=true` additionally clears existing empty shots
  - Sniper shoots through doctor protection, direct kill; `sniper_bullets` defaults to 2, `-1` means every night
  - Stacking: knife + heal + shot → shot kills; knife + heal → saved
- Day: highest votes eliminated, gets last words; night-1 deaths get last words, later-night deaths do not
- Tie: `tie_mode=no_elimination` (default peaceful day) or `pk` (revote among tied candidates; second tie is still peaceful)
- Win modes: `parity` living killers ≥ living good (default) / `kill_all_police` all polices dead / `exterminate` all good dead
- Config: `Settings{killers,polices,doctors,snipers,sniper_bullets}`, `Options{win_mode,tie_mode,clear_shot_on_save}`

---

## Project Layout

```text
internal/
├── engine/       Pure engine: State / Action / View / RuleSet interface / shared deal & voting
├── room/         Single-writer actor, bounded inbox, event log seq / checkpoint / replay
├── lobby/        Lobby / Router / Store contracts, leases, idempotent create, recovery
├── store/        Store implementations: memory / PostgreSQL / migrations / leases & shared rate limit
├── agent/        Agent sidecar: tool whitelist, planner/LLM, approval, audit, eval, PG storage
├── gateway/      HTTP + WS ingress, auth, rate limit, idempotency, protocol DTOs, metrics
└── cmd/          server / migrate / loadtest / wsloadtest / webfront

ruleset/
├── killer3/      Killer 3.0 rules (Preset9/12/16, projection, snapshot)
└── werewolf/     Werewolf Seer/Witch/Hunter/Idiot (Preset12/16, projection, snapshot)

apps/
├── game-portal/  Cartoon portal (:5180)
├── werewolf-web/ Werewolf frontend (:5175)
├── killer3-web/  Killer 3.0 frontend (:5176)
└── ops-web/      Ops Control Plane (:5177)

web/              Legacy Ops/protocol console (:5178, scripts/dev.sh)
scripts/          One-command launch, concurrency demo, load, drills, K8s & ops scripts
docs/             Manuals, benchmark, SLO, runbook, demo GIFs, architecture & screenshots
deploy/           Docker / K8s overlays / Prometheus / Grafana / Loki
```

---

## HTTP / WebSocket API Summary

| Method & path | Description |
|---|---|
| `POST /api/v1/auth/guest` | Issue guest `player_id` + HMAC token; subsequent calls use `Authorization: Bearer <token>` (WS can use `?token=`) |
| `POST /api/v1/auth/refresh` | Refresh session token (supports `SESSION_SECRETS` rotation) |
| `POST /api/v1/rooms` | Create room; body: `rule_set`, `players`, optional `seed/settings/options/hints`; idempotent via `Idempotency-Key` or body key |
| `GET /api/v1/rooms` / `GET /api/v1/rooms/{id}` | Room list / public info (alive players and seq only; no roles) |
| `POST /api/v1/rooms/{id}/join` | Membership check and room info (seats fixed at creation) |
| `DELETE /api/v1/rooms/{id}` | Member closes room (closes actor + marks closed) |
| `GET /api/v1/rooms/{id}/view` | Server-computed view projection for current token; never leaks other roles |
| `POST /api/v1/rooms/{id}/actions` | Submit action `{client_msg_id?, type, target_id?}`; actor always from token |
| `POST /api/v1/rooms/{id}/advance` | Manually advance phase (demo/test with `PHASE_DURATION=0`) |
| `GET /api/v1/rooms/{id}/events?after=N` | Incremental backfill (`events` + `latest_seq`) |
| `GET /api/v1/rooms/{id}/ws?token=&after=N` | WebSocket: `welcome` → backfill/push `events`; client sends `action` / `advance` / `resync` / `ping` |
| `GET /api/v1/rooms/{id}/spectate` | Read-only spectator projection |
| `POST /api/v1/matchmaking/join` / `DELETE .../leave` / `GET .../status` | Matchmaking queue; auto-creates a room when full |
| `GET /api/v1/admin/rooms` | Admin room list; protected by `ADMIN_TOKEN` (blank works locally) |
| `DELETE /api/v1/admin/rooms/{id}` | Admin force-close: closes actor, removes from list, writes audit log |
| `GET /healthz` / `GET /metrics` | Health check / Prometheus metrics (admin-protected in production) |

- Errors use `{"error":{"code":"...","message":"..."}}` with stable codes such as `wrong_phase`, `forbidden`, `not_member`, `room_not_found`, `rate_limited`, `inbox_full`, `persistence_failed`, `idempotency_conflict`, `lease_lost`, `route_unavailable`.
- WS reconnects use the `after` cursor; clients auto-retry `lease_lost` / `route_forward_failed` / `route_unavailable`.
- Multi-replica rooms use `room_owners` leases + fencing tokens for single-writer guarantees; non-owner requests are transparently forwarded (`X-Felix-Owner`).

---

## Agent API and Configuration

All Agent endpoints use guest Bearer tokens; room-scoped endpoints check membership, and only the run owner can approve.

| Method & path | Description |
|---|---|
| `GET /api/v1/agent/tools` | Tool whitelist and input schemas |
| `GET /api/v1/agent/stats` | run / approval / tool / token / degraded metrics |
| `GET /api/v1/agent/prompts` | Prompt version list |
| `POST /api/v1/rooms/{roomID}/agent/runs` | Create run: `scenario=delegate\|ops_agent\|review_coach\|commentary` |
| `GET /api/v1/rooms/{roomID}/agent/runs` | Recent runs |
| `GET /api/v1/rooms/{roomID}/agent/runs/{runID}` | Run details and tool trace |
| `POST /api/v1/rooms/{roomID}/agent/runs/{runID}/decision` | `{"kind":"approve\|reject","note":"..."}` |
| `GET /api/v1/rooms/{roomID}/agent/audit` | Approval / execution / fallback audit |
| `PUT /api/v1/rooms/{roomID}/agent/policy` | Delegate fallback policy (`abstain` / `follow`) |

The Agent uses a deterministic rule planner by default with no external network dependency. To enable a real LLM:

```bash
AGENT_LLM_BASE_URL='https://api.openai.com/v1'
AGENT_LLM_API_KEY='...'
AGENT_LLM_MODEL='gpt-4o-mini'
AGENT_RATE_RPS='2'
AGENT_TIMEOUT='15s'
AGENT_RUN_TTL='10m'
```

- Writes always require human approval; approval validates the `phase/round/latest_seq` snapshot and rejects stale drafts with `agent_run_stale`.
- LLM failures retry and automatically fall back to the rule planner (`degraded=true`).
- Offline eval: `./scripts/m5-eval.sh` (reports tool/action accuracy and unauthorized-write blocking).

---

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `HTTP_ADDR` | `:10000` | Backend listen address |
| `DATABASE_URL` | empty | Empty = in-memory Store (not persisted across restarts); set to enable PostgreSQL and auto-migrations |
| `SESSION_SECRET` | dev default | Guest token HMAC secret; must be a strong random value in production |
| `SESSION_SECRETS` | empty | Multi-key rotation (first signs, rest verify) |
| `ADMIN_TOKEN` | empty | Protects `/metrics` and `/api/v1/admin/*`; may be blank locally |
| `SESSION_TTL` | `24h` | Guest token TTL |
| `RATE_RPS` / `RATE_BURST` | `10` / `20` | Per-player rate limits; `<=0` disables |
| `PHASE_DURATION` | `0` | Auto-advance interval; `0` = manual/frontend director only |
| `CHECKPOINT_EVERY` | `16` | Save checkpoint every N events |
| `INBOX_SIZE` | `64` | Room actor bounded inbox capacity |
| `PERSIST_TIMEOUT` | `5s` | Persistence timeout |
| `WS_POLL_INTERVAL` | `100ms` | WS event polling interval |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown timeout |
| `INSTANCE_ID` / `INSTANCE_ENDPOINT` | hostname / empty | Replica identity and externally reachable endpoint |
| `LEASE_TTL` / `LEASE_RENEW` | `10s` / `3s` | Room owner lease and renewal |
| `PPROF_ADDR` | empty | Separate pprof admin port (e.g. `127.0.0.1:6060`) |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | Optional OTLP/HTTP tracing |
| `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` / `OIDC_REDIRECT_URL` | empty | Optional real-account OIDC login |

---

## Testing and Quality

```bash
# Backend static checks and tests
go vet ./...
go test ./... -race -count=1

# PG integration tests (disposable test database; skipped if TEST_DATABASE_URL is unset)
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/felix_test?sslmode=disable' \
  go test ./... -race -count=1

# Agent offline eval
./scripts/m5-eval.sh

# PG fault drill
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/felix_test?sslmode=disable' \
  ./scripts/m3-drill.sh
```

Frontend quality checks (`web/`, `apps/werewolf-web`, `apps/killer3-web`, `apps/game-portal`, `apps/ops-web`):

```bash
npm ci
npm run typecheck
npm test
npm run build
```

CI (`.github/workflows/ci.yml`) runs on push / PR:

- **test**: `gofmt` checks, `go vet`, `go test ./... -race -count=1` against a PostgreSQL 18 service, Agent offline eval, `go build`
- **web / werewolf-web / killer3-web / game-portal**: each frontend's `npm ci`, typecheck, unit tests, and build
- **docker**: `docker compose config` validation and all image builds

---

## Current Status

- **Rules & room core**: two pure deterministic RuleSets (Werewolf 12/16; Killer 3.0 9/12/16), deterministic deal/pity/preference, single-writer room actor, bounded inbox, panic isolation, event log `seq` / checkpoint / replay
- **Protocol & persistence**: REST + WebSocket, guest HMAC token, action idempotency, per-player rate limits, in-memory / PostgreSQL Store, reconnect `after` backfill, restart recovery, checkpoint compaction, action_keys / rate_limit_buckets cleanup
- **Multi-replica & production**: PG leases + fencing tokens, transparent owner forwarding, stale-owner write rejection, graceful shutdown takeover, `cmd/migrate`, Docker Compose, K8s base/staging/production overlays, HPA/PDB/NetworkPolicy, GHCR release pipeline
- **AI Agent sidecar**: read-only tool whitelist + JSON schema validation, dry-run drafts, human approvals + stale checks, audit ledger, delegate policy, `delegate` / `ops_agent` / `review_coach` / `commentary`, LLM retry/rate-limit/fallback/cost metrics, 18 deterministic Offline Eval cases
- **Frontends & UX**: Moonlight Playground (:5180), Werewolf (:5175), Killer 3.0 (:5176), Ops Control Plane (:5177, zh/EN toggle); matchmaking, read-only spectating, AI commentary / script playback, Mock rewarded-ad points, Ops room governance and force-close
- **Concurrent demo & testing**: `scripts/test-concurrent.sh` + `scripts/concurrent-demo.mjs` run 37 × 16-player + 34 × 12-player concurrently in one command (or per-game, or clean old rooms) and stream results live in Ops
- **Observability & drills**: `/metrics`, structured logs, optional OTLP tracing, Prometheus rules, Grafana/Loki configs, pprof, `soak.sh`, `backup-restore.sh`, `chaos.sh`, `staging-smoke.sh`, owner failover and Agent approval demo GIFs
- **Docs**: Chinese README (default), English README, Chinese/English frontend manuals, architecture diagram, frontend screenshots, `docs/benchmark.md`, `docs/slo.md`, `docs/runbook.md`

---

## Related Documentation

| Document | Description |
|---|---|
| [English Frontend Manual](docs/manual/en/frontends.md) · [中文前端使用说明书](docs/manual/zh/frontends.md) | Page elements, button flows, permissions, troubleshooting |
| [Benchmark & capacity notes](docs/benchmark.md) | Performance baseline and capacity notes |
| [SLO](docs/slo.md) | Service objectives and error budgets |
| [Operations Runbook](docs/runbook.md) | Deployment, troubleshooting, and incident procedures |
| [Kubernetes deployment](deploy/k8s/README.md) | base / staging / production overlays |
| [中文 README](README.md) | Chinese version |

Demo GIFs: [Owner failover demo](docs/demo/owner-failover.gif) · [Agent approval demo](docs/demo/agent-approval.gif)

---

<div align="center">

[中文](README.md) · **English**

</div>
