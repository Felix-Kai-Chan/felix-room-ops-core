<div align="center">

# felix-room-ops-core

**实时多人推理游戏平台 × AI Agent 旁路层**

可水平扩展的多房间游戏后端（狼人杀 / 杀手 3.0）、四个独立前端，以及带工具白名单、dry-run 草案、人工审批、审计与降级的 Ops Control Plane。

[![CI](https://github.com/Felix-Kai-Chan/felix-room-ops-core/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Felix-Kai-Chan/felix-room-ops-core/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Node](https://img.shields.io/badge/Node-22-5FA04E?logo=nodedotjs&logoColor=white)](.github/workflows/ci.yml)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white)](docker-compose.yml)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)](apps/game-portal/package.json)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)](apps/game-portal/package.json)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](docker-compose.yml)

**中文** · [English](README.en.md)

</div>

---

## 导航

[项目亮点](#项目亮点) · [系统架构](#系统架构) · [前端与截图](#前端与截图) · [快速开始](#快速开始) · [脚本总览](#脚本总览) · [前端使用说明书](#前端使用说明书) · [游戏规则摘要](#游戏规则摘要) · [项目结构](#项目结构) · [API 摘要](#http--websocket-api-摘要) · [Agent API](#agent-api-与配置) · [环境变量](#环境变量) · [测试与质量](#测试与质量) · [当前进度](#当前进度) · [相关文档](#相关文档)

---

## 项目亮点

| 模块 | 你得到什么 |
|---|---|
| 🎮 **玩家端** | 月光游戏厅（总入口）· 狼人杀 · 杀手 3.0，全部支持一键演示、匹配队列、观战与 AI 解说 |
| 🛠 **运维端** | Ops Control Plane：实时监控、房间治理、Agent 运行、审批队列、评测与护栏，中英文实时切换 |
| ⚙️ **后端** | Go 单写者房间 Actor + 可插拔 RuleSet + 事件流 / checkpoint + 内存 / PostgreSQL Store + 多副本租约与 fencing |
| 🤖 **AI Agent 旁路层** | `delegate` / `ops_agent` / `review_coach` / `commentary`；只读工具白名单、dry-run、人工审批 + stale 校验、审计、LLM 失败降级到 rule planner |
| 📚 **文档** | [中文前端使用说明书](docs/manual/zh/frontends.md) · [English Frontend Manual](docs/manual/en/frontends.md) · 架构图 · 全套界面截图 |

---

## 系统架构

![系统架构图](docs/assets/system-architecture.svg)

| 层级 | 关键能力 |
|---|---|
| **前端层** | 总入口 `:5180`、狼人杀 `:5175`、杀手 3.0 `:5176`、Ops `:5177` |
| **接入层** | REST `/api/v1/*` + WebSocket `/api/v1/rooms/{id}/ws`；游客 HMAC token、动作幂等、按玩家限流、owner 透明转发 |
| **房间层** | 单写者 Actor、有界 Inbox、FSM、事件日志（`seq` / checkpoint / `after` 补发）、panic 隔离 |
| **规则层** | 狼人杀预女猎白（12 / 16 人）、杀手 3.0（9 / 12 / 16 人） |
| **Agent 旁路层** | `delegate` / `ops_agent` / `review_coach` / `commentary`；只读工具白名单、dry-run 草案、审批 + stale 校验、审计、LLM 失败降级到 rule planner |
| **存储与可观测** | 内存 Store（本地演示）或 PostgreSQL（房间、事件、快照、租约/fencing、幂等键、限流桶、Agent 数据）；`/metrics`、结构化日志、OTLP tracing、Prometheus/Grafana/Loki、pprof、备份恢复 |

---

## 前端与截图

| 前端 | 目录 | 地址 | 详细说明 |
|---|---|---|---|
| 月光游戏厅（总入口） | `apps/game-portal` | <http://127.0.0.1:5180/> | [中文](docs/manual/zh/frontends.md#1-月光游戏厅总入口5180) / [English](docs/manual/en/frontends.md#1-moonlight-playground-portal-5180) |
| 狼人杀 | `apps/werewolf-web` | <http://127.0.0.1:5175/> | [中文](docs/manual/zh/frontends.md#2-狼人杀5175) / [English](docs/manual/en/frontends.md#2-werewolf-5175) |
| 杀手 3.0 | `apps/killer3-web` | <http://127.0.0.1:5176/> | [中文](docs/manual/zh/frontends.md#3-杀手-305176) / [English](docs/manual/en/frontends.md#3-killer-30-5176) |
| Ops Control Plane | `apps/ops-web` | <http://127.0.0.1:5177/> | [中文](docs/manual/zh/frontends.md#4-ops-control-plane5177) / [English](docs/manual/en/frontends.md#4-ops-control-plane-5177) |

### 月光游戏厅 · 总入口

<p align="center">
  <img src="docs/assets/screenshots/portal.png" alt="月光游戏厅总入口" width="820" />
</p>

- 选择狼人杀或杀手 3.0，两张牌桌都提供「进入牌桌」「一键演示」「邀请朋友」
- 无需注册，演示模式自动创建本地游客

### 狼人杀

| 入口页 | 牌桌与演示模式 |
|---|---|
| ![狼人杀入口页](docs/assets/screenshots/werewolf-landing.png) | ![狼人杀牌桌与演示模式](docs/assets/screenshots/werewolf-game.png) |

- 羊皮纸暖色牌桌；6 / 9 / 12 / 16 人选择，标准 12 / 16 人「预女猎白」
- 支持创建房间、匹配队列、输入房间 ID 观战、`?demo=1` 一键演示
- 牌桌内展示阶段横幅、座位状态、私密情报、你的行动、说书人手札（AI 只读解说）、庄园纪事（事件流）
- 终局公布全部身份与每晚验人/用药/击杀结果

### 杀手 3.0

| 入口页 | 牌桌与演示模式 |
|---|---|
| ![杀手 3.0 入口页](docs/assets/screenshots/killer3-landing.png) | ![杀手 3.0 牌桌与演示模式](docs/assets/screenshots/killer3-game.png) |

- 复古警匪档案风；6 / 9 / 12 / 16 人选择，标准预设 9 / 12 / 16 人
- 杀手、警察、医生、狙击手、平民；支持匹配队列、房间号旁听、`?demo=1` 演示
- 阶段时间线 `NIGHT → ANNOUNCE → SPEECH → VOTE → VERDICT`，以及剧本放映、全部发言与解说、遗言与结案画面
- 完整规则包括医生空针 / 救人、狙击穿透、平票 PK 与三种胜负模式

### Ops Control Plane

| 总览（中文） | Overview（English） |
|---|---|
| ![Ops 总览（中文）](docs/assets/screenshots/ops-overview-zh.png) | ![Ops Overview（English）](docs/assets/screenshots/ops-overview-en.png) |

<p align="center">
  <img src="docs/assets/screenshots/ops-rooms.png" alt="Ops 房间页" width="820" />
</p>

- **总览**：活跃房间、WS 连接、事件/秒、存活玩家、待审批草案、Agent 运行；实时吞吐、Agent 来源分布、房间与节点矩阵、活跃告警、实时事件流、最近运行
- **房间**：搜索、刷新、`X-Admin-Token`、创建 Ops 演示房、进入房间、强制关闭房间
- **Agent 运行**：按 trace/房间/摘要过滤，选择房间与场景（`ops_agent` / `review_coach` / `commentary` / `delegate`）启动 Run，查看 Span 瀑布流、Token、成本、草案与审批
- **审批**：集中审批、批准/拒绝、stale 草案拦截、房间审计账本
- **评测与护栏**：白名单工具矩阵、离线评估基线、Prompt 版本、配置 dry-run 下发（MOCK）
- 顶部 `中文 / EN` 可实时切换界面语言

---

## 快速开始

### 方式 A：一键本地演示（最常用）

```bash
# 总入口 + 狼人杀 + 杀手 3.0 + Ops + 后端（内存 Store）
./scripts/demo.sh all

# 只启动总入口 + 两个玩家端 + 后端
./scripts/demo.sh portal

# 单独启动
./scripts/demo.sh werewolf   # 自动打开狼人杀 ?demo=1
./scripts/demo.sh killer3    # 自动打开杀手 3.0 ?demo=1
./scripts/demo.sh ops        # 只启动 Ops
```

> `OPEN=0 ./scripts/demo.sh all` 不自动打开浏览器。
>
> `API_PORT` / `PORTAL_PORT` / `WEREWOLF_PORT` / `KILLER3_PORT` / `OPS_PORT` 可覆盖端口。
>
> 本地演示后端为内存 Store，重启后端即清空房间；日志在 `/tmp/felix-demo-*.log`。

### 方式 B：一键并发演示（16 人 37 局 + 12 人 34 局）

```bash
# 关闭旧房间后并发执行 71 局（狼人杀/杀手3交替分配）
./scripts/test-concurrent.sh --clean

# 只跑测试、保留当前旧房间
./scripts/test-concurrent.sh

# 只关闭旧房间
./scripts/test-concurrent.sh --clean-only

# 狼人杀、杀手3各自都跑 37/34 局（共142局）
./scripts/test-concurrent.sh --each
```

默认运行 `16 人 37 局 + 12 人 34 局`，共 71 个房间同时推进完整对局，适合在 Ops 总览中观察大量活跃房间、事件吞吐与房间矩阵。默认每阶段 `750ms`，结果写入 `/tmp/felix-concurrent-demo-rooms.txt`。

### 方式 C：本地开发（PG + 经典控制台）

```bash
./scripts/dev.sh
# 只起服务不打开浏览器
OPEN=0 ./scripts/dev.sh --no-open
```

Docker 可用时自动启动 PostgreSQL（映射 `5433`），后端 `:10000`，经典 Web 控制台 `web/` 在 `:5178` 并自动进入 `?demo=1`；Docker/PG 不可用时回退内存 Store。

### 方式 D：Docker Compose

```bash
docker compose up --build
curl -s http://localhost:10000/healthz

# 容器内全量测试（含 PG 集成测试）
docker compose --profile test run --rm store-test
```

---

## 脚本总览

所有脚本位于 `scripts/`（除注明外均可直接执行）。

### 启动、演示与并发

| 脚本 | 作用 | 常用方式 |
|---|---|---|
| `scripts/demo.sh` | 一键启动本地演示：复用/启动内存后端、启动指定前端或全部前端 | `./scripts/demo.sh [portal\|werewolf\|killer3\|ops\|all]`；`OPEN=0`、自定义端口 |
| `scripts/test-concurrent.sh` | **一键并发测试入口**：健康检查后调用 `concurrent-demo.mjs`；支持清理旧房间、透传所有参数 | `./scripts/test-concurrent.sh [--clean\|--clean-only\|--each\|--rooms16 N\|--rooms12 N\|--phase-delay 750ms\|--close-after]` |
| `scripts/concurrent-demo.mjs` | 并发演示引擎（Node 18+）：并发建房、读取各座位视角、同时推进完整对局、输出房间明细；支持管理接口批量关房 | `node scripts/concurrent-demo.mjs --help` |
| `scripts/dev.sh` | 本地开发一键启动：可自动拉起 Docker PostgreSQL、迁移、构建并启动后端、启动经典 `web/` 并自动登录 | `./scripts/dev.sh [--no-open] [--no-demo] [--seats=6]` |
| `scripts/demo-lib.sh` | 演示脚本公共库（`build_demo_bin` / `start_server` / `stop_servers`）；被其他脚本 `source`，不单独执行 | `source scripts/demo-lib.sh` |

### 压测、稳定性与故障演练

| 脚本 | 作用 | 常用方式 |
|---|---|---|
| `scripts/soak.sh` | 多轮持久压测：反复执行 loadtest 并抓取 `/metrics` 关键指标 | `ROUNDS=3 DURATION=30s ROOMS=4 ./scripts/soak.sh`；可设 `BASE` / `ADMIN_TOKEN` |
| `scripts/m3-load.sh` | HTTP 轻量压测：读 view/events + 少量 advance，输出 RPS 与 p50/p95/p99 | `ROOMS=2 PLAYERS=12 DURATION=10s CONCURRENCY=16 ./scripts/m3-load.sh http://127.0.0.1:10000` |
| `scripts/m6-ws-load.sh` | WebSocket 并发连接压测（`cmd/wsloadtest`） | `ROOMS=10 SEATS=12 DURATION=15s ./scripts/m6-ws-load.sh` |
| `scripts/m3-drill.sh` | 故障演练：租约接管、fencing、跨实例幂等、owner 转发、WS 接管、Inbox 背压 | 需 `TEST_DATABASE_URL` 指向一次性测试库：`TEST_DATABASE_URL=... ./scripts/m3-drill.sh` |
| `scripts/demo-owner-failover.sh` | 启动两个后端 A/B，`kill -9` 房主节点，验证客户端重连、租约接管、`after` 历史补发 | 需 `DATABASE_URL`、`go`、`curl`、`jq`（`psql` 可选） |
| `scripts/chaos.sh` | 混沌入口：`suite`（租约/fencing/WS/Agent 降级测试）、`owner-kill`（调用 failover 脚本）、`llm-timeout`（离线 Agent 降级评测） | `TEST_DATABASE_URL=... ./scripts/chaos.sh suite`；`DATABASE_URL=... ./scripts/chaos.sh owner-kill` |
| `scripts/backup-restore.sh` | PG 备份恢复演练：`pg_dump` → 重建临时库 → `pg_restore` → 核对表行数 | `DATABASE_URL=... ./scripts/backup-restore.sh`；可用 `RESTORE_DB` / `DUMP` 覆盖 |
| `scripts/staging-smoke.sh` | 预发/线上烟测：`/healthz`、管理员 `/metrics`、游客建房、启动 dry-run `ops_agent` | `BASE=https://... ADMIN_TOKEN=... ./scripts/staging-smoke.sh` |

### Agent、Kubernetes 与发布运维

| 脚本 | 作用 | 常用方式 |
|---|---|---|
| `scripts/m5-eval.sh` | Agent 离线评估：运行 `TestAgentOfflineEval`，输出工具/动作准确率与越权写拦截率 | `./scripts/m5-eval.sh` |
| `scripts/demo-agent-approval.sh` | 演示 Agent 闭环：启动后端 → 建房 → 创建 `ops_agent` dry-run → 人工批准 → 查询审计 | `./scripts/demo-agent-approval.sh`（需 `go`、`curl`、`jq`） |
| `scripts/k8s-validate.sh` | 渲染并校验 `deploy/k8s/overlays/{staging,production}`（Deployment / HPA / PDB / Job / NetworkPolicy），输出 `/tmp/felix-*.yaml` | `./scripts/k8s-validate.sh`（需 `kubectl`） |
| `scripts/k8s-local.sh` | 本地 kind 一键部署：创建集群、构建镜像、加载 Postgres 与应用镜像、创建 Secret、部署 staging overlay | `./scripts/k8s-local.sh`（需 `docker`、`kubectl`、`kind`、`go`、`npm`） |
| `scripts/k8s.sh` | 已有集群的部署 / 登录 / 查看状态（port-forward 前端并打开 `?demo=1`） | `./scripts/k8s.sh deploy staging`、`./scripts/k8s.sh login staging`、`./scripts/k8s.sh status staging` |

> **并发脚本补充**：`scripts/test-concurrent.sh` 默认操作本地 `http://127.0.0.1:10000`，可用 `FELIX_BASE_URL` 覆盖；`--admin-token` 或 `ADMIN_TOKEN` 用于非本地环境。`scripts/concurrent-demo.mjs` 直接支持 `--base`、`--rooms16`、`--rooms12`、`--each`、`--phase-delay`、`--create-concurrency`、`--seed`、`--clean`、`--clean-only`、`--close-after`、`--admin-token`、`--out`，执行 `--help` 可查看全部选项。

### 前端 npm 命令

```bash
# 单个前端本地开发
cd apps/werewolf-web && npm run dev     # :5175
cd apps/killer3-web  && npm run dev     # :5176
cd apps/ops-web     && npm run dev      # :5177
cd apps/game-portal && npm run dev      # :5180

# 质量检查（各前端均有类型检查/构建/测试脚本，按 package.json 为准）
npm ci
npm run typecheck
npm test
npm run build
```

经典控制台 `web/`（`:5178`，`scripts/dev.sh` 使用）：

```bash
cd web
npm run dev
npm run typecheck
npm test
npm run build
```

---

## 前端使用说明书

完整详细说明（页面元素、按钮、流程、截图、权限、排查）见：

- **中文**：[docs/manual/zh/frontends.md](docs/manual/zh/frontends.md)
- **English**：[docs/manual/en/frontends.md](docs/manual/en/frontends.md)

本 README 中的截图可快速预览；更细的点击路径与字段解释请查阅上述手册。

---

## 游戏规则摘要

### 狼人杀（预女猎白）

- 角色：`Wolf` / `Seer` / `Witch` / `Hunter` / `Idiot` / `Villager`
- 标准预设：
  - `Preset12`：4 狼 + 预言家 + 女巫 + 猎人 + 白痴 + 4 平民
  - `Preset16`：5 狼 + 预言家 + 女巫 + 猎人 + 白痴 + 7 平民
- 阶段：`night → announce → [hunter_shoot] → [last_words] → speech → vote → [vote_pk | hunter_shoot | last_words] → check_winner → (night | finished)`
- 夜间：狼多数目标击杀（可自刀/空刀，平票无人死）；预言家查验累积；女巫解药/毒药各 1、同夜互斥、首夜可自救后续不可，解药必须匹配当前狼刀目标；被毒者标记 `Poisoned`，猎人被毒不能开枪
- 白天：首夜死者有遗言、被投出者有遗言、续夜死者无遗言；平票默认 `pk`（可切 `no_elimination`）
  - 白痴首次被投出翻牌免死并永久失去投票权，再被投出/夜间被杀/被毒均死亡
  - 猎人被投出/被刀（非毒）进入 `hunter_shoot`，可开枪或放弃；开枪后重判胜负
- 胜负：狼全灭 → 好人胜；神职全灭 OR 平民全灭 → 狼胜（屠边；不存在的边不触发）
- 配置：`Settings{wolves,seers,witches,hunters,idiots,villagers}`，`Options{tie_mode}`

### 杀手 3.0

- 角色：`Killer` / `Police` / `Doctor` / `Sniper` / `Civilian`；医生、狙击手数量取 `0/1`，平民为余数
- 预设：
  - `Preset9`：2 杀手 / 2 警察 / 1 医生 / 0 狙击 / 4 平民
  - `Preset12`：3 杀手 / 3 警察 / 1 医生 / 1 狙击 / 4 平民
  - `Preset16`：4 杀手 / 4 警察 / 1 医生 / 1 狙击 / 6 平民
- 阶段：`night → announce → [last_words] → speech → vote → [vote_pk] → [last_words] → check_winner → (night | finished)`
- 夜间（并发提交，当晚被杀者已提交的动作仍生效）：
  - 杀手多数目标出刀（可自刀/刀队友），平票或空刀无人死
  - 警察多数目标共享查验（结果全员可见，只返回 杀手/非杀手）
  - 医生可自针/空针：一针无刀 → 空针 +1，满 2 针死；刀+针 → 救活且不计空针；`clear_shot_on_save=true` 时额外清空已有空针
  - 狙击开枪：穿透医生保护、直接致死；`sniper_bullets` 默认 2，`-1` 为每晚可狙
  - 叠加：刀+针+狙 → 狙杀必死；刀+针 → 救活
- 白天：最高票出局，被投出者有遗言；首夜死亡者有遗言，续夜死亡无遗言
- 平票：`tie_mode=no_elimination`（默认平安日）或 `pk`（候选人重投，二次平票仍平安日）
- 胜负 `win_mode`：`parity` 存活杀手 ≥ 存活好人（默认）/ `kill_all_police` 警察全灭 / `exterminate` 好人全灭
- 配置：`Settings{killers,polices,doctors,snipers,sniper_bullets}`，`Options{win_mode,tie_mode,clear_shot_on_save}`

---

## 项目结构

```text
internal/
├── engine/       纯逻辑引擎：State / Action / View / RuleSet 接口 / 共享发牌与投票
├── room/         单写者 Actor、有界 Inbox、事件日志 seq / checkpoint / 重放
├── lobby/        Lobby / Router / Store 契约、租约、幂等建房、恢复与接管
├── store/        Store 实现：memory / PostgreSQL / 迁移 SQL / 租约与共享限流
├── agent/        Agent 旁路层：工具白名单、planner/LLM、审批、审计、评测、PG 存储
├── gateway/      HTTP + WS 接入、鉴权、限流、幂等、协议 DTO、metrics
└── cmd/          server / migrate / loadtest / wsloadtest / webfront

ruleset/
├── killer3/      杀手 3.0 规则（Preset9/12/16、投影、快照）
└── werewolf/     狼人杀 · 预女猎白（Preset12/16、投影、快照）

apps/
├── game-portal/  卡通总入口（:5180）
├── werewolf-web/ 狼人杀前端（:5175）
├── killer3-web/  杀手 3.0 前端（:5176）
└── ops-web/      Ops Control Plane（:5177）

web/              经典 Ops/协议控制台（:5178，scripts/dev.sh）
scripts/          一键启动、并发演示、压测、演练、K8s 与运维脚本
docs/             手册、基线、SLO、Runbook、演示 GIF、架构图与截图
deploy/           Docker / K8s overlays / Prometheus / Grafana / Loki
```

---

## HTTP / WebSocket API 摘要

| 方法与路径 | 说明 |
|---|---|
| `POST /api/v1/auth/guest` | 发放游客 `player_id` + HMAC token；后续请求 `Authorization: Bearer <token>`，WS 可用 `?token=` |
| `POST /api/v1/auth/refresh` | 刷新会话 token（支持 `SESSION_SECRETS` 多密钥轮换） |
| `POST /api/v1/rooms` | 建房，body：`rule_set`、`players`、可选 `seed/settings/options/hints`；`Idempotency-Key` 或 body 键幂等 |
| `GET /api/v1/rooms` / `GET /api/v1/rooms/{id}` | 房间列表 / 公开信息（仅存活与序号，无角色） |
| `POST /api/v1/rooms/{id}/join` | 成员校验并返回房间信息（座位创建时固定） |
| `DELETE /api/v1/rooms/{id}` | 成员关房（关闭 actor + 标记 closed） |
| `GET /api/v1/rooms/{id}/view` | 当前 token 玩家的视角投影（服务端计算，不泄露他人角色） |
| `POST /api/v1/rooms/{id}/actions` | 提交动作 `{client_msg_id?, type, target_id?}`，actor 始终取 token 玩家 |
| `POST /api/v1/rooms/{id}/advance` | 手动推进阶段（`PHASE_DURATION=0` 的演示/测试场景） |
| `GET /api/v1/rooms/{id}/events?after=N` | 增量事件回填（`events` + `latest_seq`） |
| `GET /api/v1/rooms/{id}/ws?token=&after=N` | WebSocket：`welcome` → 补发/推送 `events`；支持 `action` / `advance` / `resync` / `ping` |
| `GET /api/v1/rooms/{id}/spectate` | 只读观战投影 |
| `POST /api/v1/matchmaking/join` / `DELETE .../leave` / `GET .../status` | 匹配队列：满员自动建房 |
| `GET /api/v1/admin/rooms` | 管理端房间列表；`ADMIN_TOKEN` 保护（本地为空可留空） |
| `DELETE /api/v1/admin/rooms/{id}` | 管理员强制关房：关闭 actor、移出列表、写审计日志 |
| `GET /healthz` / `GET /metrics` | 健康检查 / Prometheus 指标（生产由 `ADMIN_TOKEN` 保护） |

- 错误统一为 `{"error":{"code":"...","message":"..."}}`，稳定码包括 `wrong_phase`、`forbidden`、`not_member`、`room_not_found`、`rate_limited`、`inbox_full`、`persistence_failed`、`idempotency_conflict`、`lease_lost`、`route_unavailable` 等。
- WS 断线重连使用 `after` 游标补发；前端对 `lease_lost` / `route_forward_failed` / `route_unavailable` 自动重试。
- 多副本下 `room_owners` 租约 + fencing token 保证单写者；非 owner 请求透明转发至 owner（`X-Felix-Owner`）。

---

## Agent API 与配置

所有 Agent 接口沿用游客 Bearer token；房间级接口校验成员资格，只有 run owner 能审批。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/v1/agent/tools` | 工具白名单与 input schema |
| `GET /api/v1/agent/stats` | run / approval / tool / token / degraded 指标 |
| `GET /api/v1/agent/prompts` | prompt 版本列表 |
| `POST /api/v1/rooms/{roomID}/agent/runs` | 创建 run：`scenario=delegate\|ops_agent\|review_coach\|commentary` |
| `GET /api/v1/rooms/{roomID}/agent/runs` | 最近 run 列表 |
| `GET /api/v1/rooms/{roomID}/agent/runs/{runID}` | run 详情与工具 trace |
| `POST /api/v1/rooms/{roomID}/agent/runs/{runID}/decision` | `{"kind":"approve\|reject","note":"..."}` |
| `GET /api/v1/rooms/{roomID}/agent/audit` | 审批 / 执行 / 降级审计 |
| `PUT /api/v1/rooms/{roomID}/agent/policy` | 委托 fallback 策略（`abstain` / `follow`） |

Agent 默认使用确定性 rule planner，不依赖外网。启用真实 LLM 时设置：

```bash
AGENT_LLM_BASE_URL='https://api.openai.com/v1'
AGENT_LLM_API_KEY='...'
AGENT_LLM_MODEL='gpt-4o-mini'
AGENT_RATE_RPS='2'
AGENT_TIMEOUT='15s'
AGENT_RUN_TTL='10m'
```

- 写操作必须人工审批；审批时校验 `phase/round/latest_seq` 快照，陈旧草案返回 `agent_run_stale`。
- LLM 失败会重试并自动降级到 rule planner（run 标记 `degraded=true`）。
- 离线评测：`./scripts/m5-eval.sh`（输出工具/动作准确率与越权写拦截率）。

---

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `HTTP_ADDR` | `:10000` | 后端监听地址 |
| `DATABASE_URL` | 空 | 空 = 内存 Store（重启不保留）；设置后启用 PostgreSQL 并启动迁移 |
| `SESSION_SECRET` | 开发默认值 | 游客 token HMAC 密钥；生产必须配置强随机值 |
| `SESSION_SECRETS` | 空 | 多密钥滚动轮换（首项签名，其余验签） |
| `ADMIN_TOKEN` | 空 | 保护 `/metrics`、`/api/v1/admin/*` 等管理接口；本地可为空 |
| `SESSION_TTL` | `24h` | 游客 token 有效期 |
| `RATE_RPS` / `RATE_BURST` | `10` / `20` | 每玩家限流；`<=0` 关闭 |
| `PHASE_DURATION` | `0` | 阶段自动推进间隔；`0` = 仅手动/前端导演推进 |
| `CHECKPOINT_EVERY` | `16` | 每 N 条事件保存 checkpoint |
| `INBOX_SIZE` | `64` | 房间 Actor 有界 Inbox 容量 |
| `PERSIST_TIMEOUT` | `5s` | 持久化超时 |
| `WS_POLL_INTERVAL` | `100ms` | WS 事件轮询间隔 |
| `SHUTDOWN_TIMEOUT` | `10s` | 优雅退出超时 |
| `INSTANCE_ID` / `INSTANCE_ENDPOINT` | hostname / 空 | 多副本标识与其他节点可访问的地址 |
| `LEASE_TTL` / `LEASE_RENEW` | `10s` / `3s` | 房间 owner 租约与续约 |
| `PPROF_ADDR` | 空 | 独立 pprof 管理端口（如 `127.0.0.1:6060`） |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | 空 | 可选 OTLP/HTTP tracing |
| `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` / `OIDC_REDIRECT_URL` | 空 | 可选真实账号 OIDC 登录 |

---

## 测试与质量

```bash
# 后端静态检查与测试
go vet ./...
go test ./... -race -count=1

# PG 集成测试（需一次性测试库；未设置 TEST_DATABASE_URL 时跳过 PG 用例）
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/felix_test?sslmode=disable' \
  go test ./... -race -count=1

# Agent 离线评估
./scripts/m5-eval.sh

# 故障演练（PG）
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/felix_test?sslmode=disable' \
  ./scripts/m3-drill.sh
```

前端质量检查（`web/`、`apps/werewolf-web`、`apps/killer3-web`、`apps/game-portal`、`apps/ops-web`）：

```bash
npm ci
npm run typecheck
npm test
npm run build
```

CI（`.github/workflows/ci.yml`）在 push / PR 时执行：

- **test**：`gofmt` 校验、`go vet`、带 PostgreSQL 18 service 的 `go test ./... -race -count=1`、Agent 离线评估、`go build`
- **web / werewolf-web / killer3-web / game-portal**：各自的 `npm ci`、typecheck、单测与构建
- **docker**：`docker compose config` 校验与全部镜像构建

---

## 当前进度

- **规则与房间核心**：两套纯逻辑 RuleSet（狼人杀预女猎白 12/16；杀手 3.0 9/12/16）、确定性发牌/保底/偏好、单写者房间 Actor、有界 Inbox、panic 隔离、事件流 `seq` / checkpoint / 重放
- **协议与持久化**：REST + WebSocket、游客 HMAC token、幂等动作、按玩家限流、内存 / PostgreSQL Store、断线重连 `after` 补发、重启恢复、checkpoint compaction、清理 action_keys / rate_limit_buckets
- **多副本与生产化**：PG 租约 + fencing token、owner 透明转发、旧 owner 提交拒绝、优雅停机接管、`cmd/migrate`、Docker Compose、K8s base/staging/production overlay、HPA/PDB/NetworkPolicy、GHCR 发布流水线
- **AI Agent 旁路层**：只读工具白名单 + JSON schema 校验、dry-run 草案、人工审批与 stale 校验、审计账本、委托策略、`delegate` / `ops_agent` / `review_coach` / `commentary`、LLM 重试/限流/降级/成本指标、18 条确定性 Offline Eval
- **前端与体验**：月光游戏厅（:5180）、狼人杀（:5175）、杀手 3.0（:5176）、Ops Control Plane（:5177，中英切换）；匹配队列、只读观战、AI 解说「说书人手札」/剧本放映、Mock 激励视频积分、Ops 房间治理与强制关房
- **并发演示与测试**：`scripts/test-concurrent.sh` + `scripts/concurrent-demo.mjs` 可一键并发执行 16 人 37 局 + 12 人 34 局（可按玩法各自执行、可清理旧房间），并在 Ops 中实时观察
- **可观测与演练**：`/metrics`、结构化日志、可选 OTLP tracing、Prometheus 规则、Grafana/Loki 配置、pprof、`soak.sh`、`backup-restore.sh`、`chaos.sh`、`staging-smoke.sh`、owner failover 与 Agent 审批演示 GIF
- **文档**：中文 README（默认）、英文 README、中文/英文前端使用说明书、系统架构图、前端截图、`docs/benchmark.md`、`docs/slo.md`、`docs/runbook.md`

---

## 相关文档

| 文档 | 说明 |
|---|---|
| [中文前端使用说明书](docs/manual/zh/frontends.md) · [English Frontend Manual](docs/manual/en/frontends.md) | 页面元素、按钮流程、权限与排查 |
| [压测基线与容量说明](docs/benchmark.md) | 性能基线与容量评估 |
| [SLO](docs/slo.md) | 服务目标与错误预算 |
| [运维 Runbook](docs/runbook.md) | 部署、排障与应急流程 |
| [Kubernetes 部署说明](deploy/k8s/README.md) | base / staging / production overlays |
| [English README](README.en.md) | English version |

演示动图：[Owner 切换演示](docs/demo/owner-failover.gif) · [Agent 审批演示](docs/demo/agent-approval.gif)

---

<div align="center">

**中文** · [English](README.en.md)

</div>
