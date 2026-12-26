# felix-room-ops-core

棋牌/休闲游戏平台 + AI Agent 旁路层的单仓库项目。



## 玩家端总入口与杀手 3.0

```bash
./scripts/demo.sh portal     # 卡通总入口 + 两个客户端 + 后端
./scripts/demo.sh werewolf   # 直接进狼人杀演示房
./scripts/demo.sh killer3    # 直接进杀手 3.0 演示房
./scripts/demo.sh ops        # Ops Control Plane（:5177）
./scripts/demo.sh all        # 总入口 + 两个玩家端 + Ops
```

- `apps/game-portal`：卡通风格总入口，选择狼人杀或杀手 3.0（:5180）
- `apps/werewolf-web`：狼人杀 · 网易羊皮纸暖亮风（:5175）
- `apps/killer3-web`：杀手 3.0 · 复古警匪档案风（:5176）
- `apps/ops-web`：多房间 Control Plane + AI Agent 治理后台（:5177）

## 狼人杀专属玩家端 `apps/werewolf-web`

暖米白羊皮纸 + 鎏金古典风的独立玩家客户端，仅服务 `ruleset=werewolf`：

```bash
cd apps/werewolf-web
npm install
npm run dev            # http://127.0.0.1:5175
```

- 自动登录/建房：Landing 页「演示模式」按钮（URL 参数可由 `.env` 配置）
- 匹配队列、观战只读、WS `afterSeq` 断线补发
- AI 实时解说「说书人手札」
- Mock「看广告领积分」播放器，时长/顺序/奖励由后台配置
- 座位塔罗牌、朱红出局印章、古典卷轴阶段横幅；仅渲染当前 `PlayerView`

## 演示

**Owner 切换 / 断线重连 / seq 补发**

![owner failover](docs/demo/owner-failover.gif)

**Ops Agent：故障排查 → dry-run 草案 → 人工 Approve → 审计**

![agent approval](docs/demo/agent-approval.gif)

- 游戏岗叙事：通用房间服框架（单写者 + FSM + 可插拔 RuleSet + 视角隔离）
- Agent 岗叙事：AI 托管玩家 / 复盘教练 / Ops Agent（工具调用、护栏、审批、审计）

## 当前进度

**M0 已完成**：骨架 + 核心模型 + RuleSet 接口 + 两套规则集（Killer 3.0 / 狼人杀预女猎白）
的纯逻辑实现与单测（无 IO、确定性可回放）。

**M1 已完成**：单写者房间 actor（有界 Inbox + 定时器 + panic 隔离）、事件流
（seq / checkpoint / 补发 / 重建）、发牌器接入保底与身份偏好权重，单进程驱动完整对局。

**M2 已完成（竖切片）**：Lobby/Router 契约层 + 进程内管理器（幂等建房、成员校验、列表/关房）、
房间每次权威提交同步落库（内存 / PostgreSQL Store，事件 + checkpoint + 绝对 deadline 原子提交）、
进程重启后按 PG 恢复房间并补齐 seq/状态/阶段定时器、HTTP + WebSocket 单一协议接入
（游客 HMAC token、按玩家令牌桶限流、动作幂等去重、WS 重连 `after` 补发）、
结构化日志 + `/metrics`、优雅退出。当前为单进程路由实现，接口层已为后续多副本路由留出边界。

**M3 已完成**：多副本与水平扩展。PG `room_owners` 租约 + fencing token 保证单写者；
`Route` 路由层在本实例不拥有房间时将请求（REST 和 WebSocket）透明转发到拥有该房间的实例（`X-Felix-Owner`），
节点宕机后其他实例抢过期租约接管，旧节点的提交被 fencing 拒绝。动作幂等键与房间提交同库事务落库，
跨实例/跨重启重放返回原事件；限流在 PG 中共享 token 桶；`SHUTDOWN_TIMEOUT` 内关闭 actor 并释放租约。
前端事件补发（`after`）和 WS 断线重连在节点切换后自动回填 seq 缺口。前端控制台已支持跨副本路由。

**M3.5 / M3.6 已完成**：独立 `PPROF_ADDR` 管理端口（CPU/heap profile）、无依赖
`cmd/loadtest` 压测入口与 `scripts/m3-load.sh`；`scripts/m3-drill.sh` 覆盖租约接管、fencing、
跨实例幂等、REST/WS owner 转发与有界 inbox 背压。前端对 `lease_lost` / `route_forward_failed` /
`route_unavailable` 自动重试，WS 断线后指数退避自动重连并补发，9 人局预设同步为
2 杀手 / 2 警察 / 1 医生 / 4 平民。

**M4 已完成（AI Agent 旁路层）**：`internal/agent` 提供只读工具白名单 + JSON schema 参数校验、
dry-run 草案、人工审批 API、run/审批/审计记录；Agent 玩家动作通过 `SubmitAction` 的幂等路径执行。
支持 `delegate`（托管玩家，`abstain` / `follow` 超时降级）、`ops_agent`（告警解释 + dry-run 配置建议）、
`review_coach`（只读复盘）。LLM 工程包含版本化 prompt、限流、重试、失败降级到确定性 rule planner、
token/成本/质量指标；前端 Ops 面板已接入真实 `/agent/*` API。

**M5.1 / M5.2 已完成**：Agent run/audit/policy 落 PG（`0003_m5_agent.sql`）；
`action_keys` / `rate_limit_buckets` 增加周期清理；fencing token 写入校验与优雅停机秒级接管测试锁定；
新增 16 条确定性 Agent Offline Eval（`scripts/m5-eval.sh`，CI 输出工具准确率与越权拦截率）；
delegate 视角隔离测试确保只投影 `View(actorID)`；审批时校验 `phase/round/latest_seq` 快照，陈旧草案返回
`agent_run_stale`，不会误提交。

**M5.3 / M5.4 已完成**：`/metrics` 增加 Agent run/审批/降级/token/成本指标与告警规则
（`deploy/observability/prometheus-rules.yaml`）；补充 `docs/benchmark.md`（压测基线、RTO、真实 fencing
排障案例）；认证支持 `SESSION_SECRETS` 多密钥滚动轮换与 `POST /api/v1/auth/refresh`；
`ADMIN_TOKEN` 保护 `/metrics`；新增 `cmd/migrate`、Docker 多二进制、K8s base/staging/production
overlay、迁移 Job、HPA/PDB/NetworkPolicy 与 tag 触发的 GHCR 发布流水线。

**可选真实账号 / OIDC**：配置 `OIDC_ISSUER`、`OIDC_CLIENT_ID`、`OIDC_CLIENT_SECRET` 后，
`GET /api/v1/auth/oidc/login` 走标准 Authorization Code Flow；回调验证 ID Token 并 upsert `users` 表，
再签发与 guest 相同的 HMAC session。`users` 表迁移在 `0004_users.sql`，会话仍支持多密钥轮换。

**只读管理后台 API**：`GET /api/v1/admin/rooms`、`GET /api/v1/admin/users`，使用 `ADMIN_TOKEN`
保护；暂不提供写操作，避免在 RBAC/审计模型定稿前放开后台 CRUD。

**M5.5 已完成**：`scripts/soak.sh`、`scripts/backup-restore.sh`、`docs/slo.md`、`docs/runbook.md`；
`docs/demo/` 下有 owner 切换与 Agent 审批两个 GIF；`deploy/observability/` 提供 kube-prometheus-stack
/ Loki / Promtail values、Grafana dashboard 和告警规则。

**P0 完善**：可选 OTLP/HTTP tracing（HTTP → Agent → tool → approval，trace header 跨 owner 转发）；
`scripts/chaos.sh`、`scripts/k8s-validate.sh`、`scripts/staging-smoke.sh`；Playwright UI 录屏脚本
（`web/e2e/record-demo.mjs` + `tools/pngtogif`）。

**M6.1 首切片**：匹配队列（`POST /api/v1/matchmaking/join`、`DELETE .../leave`、`GET .../status`），
满员自动建房；观战只读投影 `GET /api/v1/rooms/{id}/spectate`；用户表增加 `role`（player/admin/support）；
前端 `?demo=1` 自动登录。

**M6.2 首切片**：checkpoint compaction，清理历史快照只保留每房间最新 checkpoint，降低恢复与存储成本；
持续清理 action_keys / rate_limit_buckets。

**M6.3 首切片**：新增只读 `commentary`（AI 实时解说）场景；Offline Eval 扩到 18 条，工具/动作准确率
100%、越权写拦截率 100%。

**M6.4 首切片**：新增 `cmd/wsloadtest` 与 `scripts/m6-ws-load.sh`，实测 120 条 WS 连接；
前端 PDB；HPA/PDB 与多副本部署继续使用。

**P2 支撑**：只读管理 API + 管理员强制关房 `DELETE /api/v1/admin/rooms/{id}`；
本地 kind 一键部署；商城/复杂社交/多区域 active-active 仍留作后续。

**前端控制台已启动（M3 并行）**：`web/` 暗黑控制台（Vite + React + Tailwind + shadcn/ui 风格），
覆盖建房 / 独立游客视角切换 / Public·Mafia·Police 事件流 / WS 断线重连 seq 补发，
以及真实 Agent 工具链 trace、dry-run 草案与人工审批。

```
internal/
├── engine/                 游戏无关的权威状态模型与 RuleSet 契约
│   ├── types.go            State / Player / Faction / Role / Phase / Channel（+ State.Deal）
│   ├── action.go           Action（所有玩家/AI 动作的统一请求类型）
│   ├── errors.go           哨兵错误（ErrWrongPhase / ErrForbidden / ErrInvalidTarget ...）
│   ├── view.go             View / PlayerView（视角投影结果）
│   ├── ruleset.go          RuleSet 接口 + GameConfig（Settings + Options + Hints）
│   ├── vote.go             共享投票统计 TallyChoices（多数生效 / 平票识别）
│   ├── deal.go             共享发牌器 DealRoles + DealSummary + Pity 连败计数助手
│   └── snapshot.go         可选 Snapshotter 接口（checkpoint 快照契约）
├── room/                   单写者房间 actor 与事件流 + 持久化恢复边界
│   ├── types.go            Options / Event / History / Status / Durability / RoomRecord
│   ├── room.go             单 goroutine 拥有 State：数据/控制面分离、定时器、panic 隔离、提交/回滚/Resume
│   └── log.go              追加式事件日志：seq、checkpoint、补发、RestoreFromHistory
├── lobby/                  Lobby / Router / Store 契约 + 进程内房间管理器
│   ├── contracts.go        建房/进房/查询/关房契约、RoomHandle、RoomInfo（不含角色）
│   ├── lease.go            多副本租约/远端 owner 错误/动作幂等键契约
│   ├── manager.go          幂等建房、成员校验、租约恢复/接管、owner 路由与优雅 Shutdown
├── store/                  持久化实现（同一 Store 契约）
│   ├── memory.go           内存 Store（测试 / 本地无 PG，含动作幂等键）
│   ├── pg.go               PostgreSQL Store：rooms / room_events / room_checkpoints 原子提交与恢复
│   ├── pg_lease.go         PG 租约、fencing、action_keys 与共享限流
│   └── migrations/         迁移 SQL（0001 基础表，0002 room_owners/action_keys/rate_limit_buckets）
├── agent/                   M4 AI Agent 旁路层（工具/草案/审批/审计/LLM 工程）
│   ├── service.go           只读工具预取、run 生命周期、审批执行与审计
│   ├── tools.go             工具白名单 + JSON schema 参数校验
│   ├── planner.go           确定性 rule planner、fallback 与 LLM 输出解析
│   ├── llm.go               OpenAI-compatible client、重试、token 桶
│   ├── prompt.go            版本化 prompt registry 与渲染
│   ├── store.go             run/审计/委托策略存储（内存默认，可换 PG）
│   └── agentstore/          PG run/audit/policy 持久化
├── gateway/                HTTP + WebSocket 接入层
│   ├── auth.go             游客令牌（HMAC-SHA256）与按玩家令牌桶限流
│   ├── gateway.go          REST 路由、鉴权、错误映射、请求日志与 metrics
│   ├── agent.go            /api/v1/.../agent/* 与 /api/v1/agent/* 接口
│   ├── ws.go               WS 命令/事件帧、welcome、after 补发、轮询推送
│   ├── protocol.go         线协议 DTO 与稳定错误码
│   ├── dedup.go            client_msg_id / Idempotency-Key 动作去重
│   └── metrics.go          /metrics 最小指标集
├── cmd/server/             服务入口：PG 迁移/恢复、HTTP/管理端口、SIGTERM 优雅退出
├── cmd/loadtest/           无依赖轻量压测器（RPS + p50/p95/p99）
├── scripts/                m3-load.sh / m3-drill.sh（压测与故障演练入口）
├── web/                    前端控制台（Vite + React 19 + TS + Tailwind 4 + shadcn/ui 风格组件）
│   ├── src/components/     顶栏、座位网格、事件流、Ops Agent 审批面板与 ui 组件
│   ├── src/hooks/          useRoomSession：游客身份、视角切换、WS after 补发
│   └── src/lib/            REST/WS 客户端、事件通道映射与格式化（含 vitest 单测）
└── ruleset/
    ├── killer3/            杀手 3.0
    │   ├── killer3.go      角色/阵营/阶段/动作常量、Preset9/12/16
    │   ├── newgame.go      配置/Hints 校验、确定性发牌、开局即判胜拒绝
    │   ├── apply.go        动作校验与记录（允许自刀/自针/狙击子弹限制）
    │   ├── advance.go      夜间优先级结算、投票/PK 结算、遗言路由、回合重置
    │   ├── winner.go       parity / kill_all_police / exterminate
    │   ├── project.go      视角投影（角色可见性 + 私有情报）
    │   └── snapshot.go     Snapshot / Restore
    └── werewolf/           狼人杀·预女猎白（跳过警长竞选）
        ├── werewolf.go     常量 + Preset12
        ├── newgame.go      配置/Hints 校验与发牌
        ├── apply.go        夜间动作/女巫双药/猎人开枪/投票校验
        ├── advance.go      夜间结算、猎人/遗言/PK 条件阶段
        ├── winner.go       屠边胜负（屠神 / 屠民 / 狼全灭）
        ├── project.go      视角投影（含女巫刀口暴露、白痴翻牌公开）
        └── snapshot.go     Snapshot / Restore
```

## 一键启动 / 登录

```bash
# 本地：自动启动 PG（Docker 可用时）、后端、前端，并打开 ?demo=1 自动建房登录
./scripts/dev.sh

# 只想起服务不打开浏览器
OPEN=0 ./scripts/dev.sh --no-open

# 本地 kind：自动创建集群、Postgres、secret、前后端镜像并部署
./scripts/k8s-local.sh

# 已有集群：部署 staging（需先创建 namespace + felix-secrets）
./scripts/k8s.sh deploy staging

# Kubernetes：port-forward 前端，并打开自动登录 demo
./scripts/k8s.sh login staging
```

`?demo=1&seats=6` 会让前端自动申请 6 个游客身份、建房并连 WS，不需要手点登录。

## 运行

```bash
go vet ./...
go test ./... -race -count=1

# 本地无 PG（内存 Store，重启不保留状态）
go run ./cmd/server

# 生产/PG 模式（启动自动执行迁移）
DATABASE_URL='postgres://user:pass@localhost:5432/felix?sslmode=disable' \
SESSION_SECRET='change-me-to-a-long-random-secret' \
go run ./cmd/server

# PG 集成测试（设置 TEST_DATABASE_URL 时运行，未设置则跳过 PG 用例）
createdb felix_test   # 本地 PG 只需执行一次
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/felix_test?sslmode=disable' \
go test ./... -race -count=1

# Docker Compose：PostgreSQL 18 + server（PG 映射到宿主 5433，避免占用本机 5432）
docker compose up --build
curl -s http://localhost:10000/healthz

# 在容器内跑全量测试（-race，含 PG 集成测试）
docker compose --profile test run --rm store-test
```

## 前端控制台（web/）

暗黑极简控制台（Linear / Vercel Dashboard 风格），用于演示 M2 协议的视角隔离与 seq 补发，
并为 M4 Agent 审批闭环预留 UI。Ops Agent 的工具链、耗时与 dry-run 审批当前是**前端演示数据**；
事件内容、seq 缺口与 WS 连接状态来自真实网关。

```bash
cd web
npm install
npm run dev        # http://127.0.0.1:5178，代理 /api 与 WS 到 :10000
```

- 默认代理 `http://127.0.0.1:10000`，可用 `VITE_API_PROXY` 覆盖。
- 点“创建演示房间”：前端自动申请 N 个游客身份（每座位独立 token）并建房；左栏切换
  S1–S12 视角即可核对视角隔离（自己的身份 / 同阵营队友可见，其余显示“身份隐藏”）。
- 事件流只切 `Public` / `Mafia` / `Police` 三个通道，每条事件带 seq 与到达时间。点“模拟断线”后
  用 REST 推进阶段或提交动作制造 seq 缺口，再点“重连并补发 N 条”，缺失事件会以琥珀色
  “补发”标记插入流中（对应 WS `after` 游标补发）。
- 右栏 Agent Bypass：真实调用 `POST /agent/runs` 生成工具 trace 与 dry-run 草案，
  `Approve & Execute` / `Reject` 调用真实审批 API；托管玩家审批通过后通过 `SubmitAction` 幂等写入，
  审计记录包含 actor / viewer / scenario / prompt 版本。
- 会话保存在 localStorage：刷新页面会按原房间、原视角恢复，并重新连 WS 补发事件。
- 多副本切换：WS 异常断开后前端指数退避自动重连（最多 6 次），重连时携带 `after` 游标补发；
  REST 遇到 `lease_lost` / `route_forward_failed` / `route_unavailable` 自动重试（动作/建房沿用幂等键）。
- 前端质量命令：`npm run typecheck` / `npm test` / `npm run build`（CI 已包含）。

常用环境变量：`HTTP_ADDR`（`:10000`）、`DATABASE_URL`、`SESSION_SECRET`、`SESSION_SECRETS`（可选，首项签名，其余验签轮换）、`ADMIN_TOKEN`（保护 `/metrics`）、`SESSION_TTL`（`24h`）、`OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` / `OIDC_REDIRECT_URL`（可选真实账号 OIDC 登录）、`OTEL_EXPORTER_OTLP_ENDPOINT`（可选 OTLP/HTTP tracing）、
`RATE_RPS`（`10`，<=0 关闭）、`RATE_BURST`（`20`）、`PHASE_DURATION`（`0` 关闭自动推进）、
`CHECKPOINT_EVERY`（`16`）、`INBOX_SIZE`（`64`）、`PERSIST_TIMEOUT`（`5s`）、
`WS_POLL_INTERVAL`（`100ms`）、`SHUTDOWN_TIMEOUT`（`10s`）。
多副本额外使用：`INSTANCE_ID`（默认 hostname）、`INSTANCE_ENDPOINT`（其他实例可访问的本节点 URL）、
`LEASE_TTL`（`10s`）、`LEASE_RENEW`（`3s`）。`docker compose up --build` 默认启动
`server`（:10000）与 `server-b`（:10001）共享同一 PG；对任一实例访问都会转发到该房间 owner。
`PPROF_ADDR`（如 `127.0.0.1:6060`，默认关闭）启动独立管理端口，暴露 `/debug/pprof/*` 与 `/healthz`。

## M3.5 压测、pprof 与故障演练

```bash
# 1) 启动一个可压测的本地实例（关闭限流以获得容量基线，正式环境保留 RATE_RPS）
DATABASE_URL='postgres://user:pass@127.0.0.1:5432/felix?sslmode=disable' \
RATE_RPS=0 PPROF_ADDR='127.0.0.1:6060' go run ./cmd/server

# 2) 轻量压测：读 view/events + 少量 advance，输出 RPS 与 p50/p95/p99
DURATION=8s ROOMS=2 PLAYERS=12 CONCURRENCY=16 ./scripts/m3-load.sh http://127.0.0.1:10000

# 3) 故障演练：租约接管、fencing、跨实例幂等、REST/WS owner 转发、inbox 背压
TEST_DATABASE_URL='postgres://user:pass@127.0.0.1:5432/felix_test?sslmode=disable' \
./scripts/m3-drill.sh

# 4) pprof（管理端口单独监听，默认关闭）
go tool pprof -top http://127.0.0.1:6060/debug/pprof/profile?seconds=30
curl -s http://127.0.0.1:6060/debug/pprof/heap?debug=1 | head
```

本机基线（M3.5 代码、单机 PG、`RATE_RPS=0`、2 房间 × 12 人、16 goroutine、8s）：
`requests=25730, rps≈3216, errors=0, p50≈1.96ms, p95≈13.6ms, p99≈55.0ms`。
保留默认 `RATE_RPS=10` 时压测会快速出现 `429`，这是每玩家共享限流桶的预期行为。

## M4 Agent API 与 LLM 配置

所有 Agent 接口沿用游客 Bearer token；房间级接口会校验成员资格，只有 run owner 能审批。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/v1/agent/tools` | 工具白名单与 input schema |
| `GET /api/v1/agent/stats` | run / approval / tool / token / degraded 指标 |
| `GET /api/v1/agent/prompts` | prompt 版本列表 |
| `POST /api/v1/rooms/{roomID}/agent/runs` | 创建 run：`scenario=delegate\|ops_agent\|review_coach` |
| `GET /api/v1/rooms/{roomID}/agent/runs` | 最近 run 列表 |
| `GET /api/v1/rooms/{roomID}/agent/runs/{runID}` | run 详情与工具 trace |
| `POST /api/v1/rooms/{roomID}/agent/runs/{runID}/decision` | `{"kind":"approve\|reject","note":"..."}` |
| `GET /api/v1/rooms/{roomID}/agent/audit` | 审批/执行/降级审计 |
| `PUT /api/v1/rooms/{roomID}/agent/policy` | 委托 fallback 策略（`abstain` / `follow`） |

Agent 默认使用确定性 rule planner，不依赖外网。启用真实 LLM 时设置：

```bash
AGENT_LLM_BASE_URL='https://api.openai.com/v1'
AGENT_LLM_API_KEY='...'
AGENT_LLM_MODEL='gpt-4o-mini'       # 默认
AGENT_RATE_RPS='2'                 # 每玩家 Agent run 限流
AGENT_TIMEOUT='15s'
AGENT_RUN_TTL='10m'                # 审批窗口
CLEANUP_INTERVAL='5m'              # action_keys / rate_limit_buckets 清理周期
ACTION_KEY_TTL='24h'
RATE_LIMIT_BUCKET_TTL='1h'
```

Agent Offline Eval：`scripts/m5-eval.sh`（16 条固定用例，输出工具/动作准确率与越权写拦截率）。

LLM 失败会重试并自动降级到 rule planner，run 上标记 `degraded=true`；`ops_agent` 的配置建议始终是
dry-run，不会修改运行中的进程。

工程基线：GitHub Actions（`.github/workflows/ci.yml`）在 push / PR 时执行 `gofmt` 校验、
`go vet`、带 PostgreSQL 18 service 的 `go test ./... -race -count=1`、`go build`，
以及 `docker compose config` 校验与容器镜像构建（不推送）。

## M2 HTTP / WS 协议速览

| 方法与路径 | 说明 |
|---|---|
| `POST /api/v1/auth/guest` | 发放游客 `player_id` + HMAC token（后续请求 `Authorization: Bearer <token>`；WS 可用 `?token=`） |
| `POST /api/v1/rooms` | 建房，body：`rule_set`、`players`、可选 `seed/settings/options/hints`；`Idempotency-Key` 头或 body 键幂等 |
| `GET /api/v1/rooms` / `GET /api/v1/rooms/{id}` | 房间列表 / 公开信息（仅存活与序号，无角色） |
| `POST /api/v1/rooms/{id}/join` | 成员校验并返回房间信息（座位在创建时固定） |
| `DELETE /api/v1/rooms/{id}` | 成员关房（关闭 actor + 标记 closed） |
| `GET /api/v1/rooms/{id}/view` | 当前 token 玩家的视角投影（服务端计算，不泄露他人角色） |
| `POST /api/v1/rooms/{id}/actions` | 提交动作 `{client_msg_id?, type, target_id?}`，actor 始终取 token 玩家；成功返回 `{event, seq}` |
| `POST /api/v1/rooms/{id}/advance` | 手动推进阶段（`PHASE_DURATION=0` 的演示/测试场景） |
| `GET /api/v1/rooms/{id}/events?after=N` | 增量事件回填（`events` + `latest_seq`） |
| `GET /api/v1/rooms/{id}/ws?token=&after=N` | WebSocket：`welcome` → 补发/推送 `events`；客户端发 `{"type":"action","client_msg_id":"x","action":{...}}` / `advance` / `resync` / `ping` |

- 错误统一为 `{"error":{"code":"...","message":"..."}}`，稳定码包括 `wrong_phase`、`forbidden`、
  `not_member`、`room_not_found`、`rate_limited`、`inbox_full`、`persistence_failed`、`idempotency_conflict` 等。
- 动作幂等：`client_msg_id`（REST 也可用 `Idempotency-Key` 头）在进程内 TTL 去重（默认 10 分钟）。
- 运维：`GET /healthz`、`GET /metrics`（`felix_http_requests_total`、`felix_ws_connections`、
  `felix_rate_limited_total`、`felix_room_actions_total`），JSON 结构化访问日志。

## M2 持久化与恢复语义

- `rooms`（房间元数据 + 幂等建房键 + 当前 phase/round/winner/绝对 `deadline`/latest_seq）、
  `room_events`（seq 主键）、`room_checkpoints`（快照）。
- 每个权威动作/阶段推进在回复调用方之前同步提交一个 `room.Commit` 事务：`rooms` 状态 +
  新事件 + 可选 checkpoint 原子落库；提交失败回滚内存状态并返回 `persistence_failed`，
  当前命令不生效（KV/actor 可安全重试）。
- 重启：`lobby.Manager.Recover` 列出未关闭房间 → 读取事件/checkpoint/记录 →
  `room.Resume` 以「最新 checkpoint + 后缀事件」恢复状态，保留持久化的绝对 `deadline`
  （已过期则立即触发推进），seq 从恢复位置继续递增；`SIGTERM` 先停 HTTP 再关闭 actor。
- 多副本：`room_owners` 记录 `instance_id / endpoint / fencing_token / lease_expires_at`。
  创建/恢复前先 `TryAcquireLease`，成功后才 `room.Resume`；每个 Commit 在 PG 事务内校验
  `instance_id + fencing_token + 未过期`，旧 owner 的写入直接失败（`lease_lost`）。
  其他实例的请求由 Gateway 透明转发到 owner（REST/WS 均保留 Authorization 与 body）。
- 动作幂等：`action_keys(room_id, player_id, client_msg_id) -> seq` 与 action event 在同一事务
  写入；跨实例/重启重放通过该表找回原事件（响应带 `deduplicated: true`）。
- 限流：PG `rate_limit_buckets` 共享 token 桶；PG 异常时回退到进程内桶，避免限流组件拖垮请求。

## RuleSet 契约

```go
type RuleSet interface {
    Name() string
    NewGame(cfg GameConfig) (*State, error)
    Advance(s *State) Phase
    Apply(s *State, act Action) error
    CheckWinner(s *State) (Faction, bool)
    Project(s *State, viewerID string) View
}
```

约定：纯逻辑、确定性（随机只来自 `GameConfig.Seed`）、可回放；
`Apply` 校验失败不改状态；`Project` 返回的 map/slice 都是副本，是唯一的可见性决策点。

## Killer 3.0 规则摘要

- 角色：Killer / Police / Doctor / Sniper / Civilian；`doctors`、`snipers` 取 0/1，平民为余数
- 预设：`Preset9()` 2/2/1/0+4平民，`Preset12()` 3/3/1/1+4平民，`Preset16()` 4/4/1/1+6平民
- 阶段：`night → announce → [last_words] → speech → vote → [vote_pk] → [last_words] → check_winner → (night | finished)`
- 夜间（并发，当晚被杀者已提交的动作仍生效）：
  - 杀手多数目标出刀（可自刀/刀队友），平票或空刀无人死
  - 警察多数目标共享查验（结果全员可见，只返回 杀手/非杀手）
  - 医生可自针/空针：**一针无刀 → 空针 +1，满 2 针死**；**刀+针 → 救活、不计空针**；
    `clear_shot_on_save=true` 时额外清空该玩家已有空针
  - 狙击开枪：穿透医生保护、直接致死；`sniper_bullets` 默认 2，`-1` 为每晚可狙
  - 叠加：刀+针+狙 → 狙杀必死；刀+针 → 救活
- 白天：最高票出局，被投出者有遗言；首夜死亡者有遗言，续夜死亡无遗言
- 平票：`tie_mode=no_elimination`（默认平安日）或 `pk`（候选人重投，二次平票仍平安日）
- 胜负 `win_mode`：`parity` 存活杀手 ≥ 存活好人（默认）/ `kill_all_police` 警察全灭 / `exterminate` 好人全灭
- 配置：`Settings{killers,polices,doctors,snipers,sniper_bullets}`，`Options{win_mode,tie_mode,clear_shot_on_save}`

## 狼人杀（预女猎白）规则摘要

- 角色：Wolf / Seer / Witch / Hunter / Idiot / Villager；`Preset12()` = 4 狼 + 预女猎白 + 4 民
- 阶段：`night → announce → [hunter_shoot] → [last_words] → speech → vote → [vote_pk | hunter_shoot | last_words] → check_winner → (night | finished)`
  （警长竞选 `Election` 预留，后续接入不改接口）
- 夜间：狼多数目标击杀（可自刀/空刀，平票无人死）；预言家查验累积；女巫解药/毒药各 1、同夜互斥、
  首夜可自救后续不可，解药必须匹配当前狼刀目标；被毒者标记 `Poisoned`，猎人被毒不能开枪
- 白天：首夜死者有遗言、被投出者有遗言、续夜死者无遗言；平票默认 `pk`（可切 `no_elimination`）
  - 白痴首次被投出翻牌免死并永久失去投票权，再被投出/夜间被杀/被毒均死亡
  - 猎人被投出/被刀（非毒）进入 `hunter_shoot`，可开枪或放弃；开枪后重判胜负
- 胜负：狼全灭 → 好人胜；神职全灭 OR 平民全灭 → 狼胜（屠边，某边不存在的板子不触发该边）
- 配置：`Settings{wolves,seers,witches,hunters,idiots,villagers}`，`Options{tie_mode}`

## M1 房间 actor 与事件流

- **单写者**：`room.New(rs, cfg, opts)` 生成并持有唯一 `engine.State`，之后只有房间 goroutine
  读写它；外部只能通过 `Submit` / `Advance` / `View` / `EventsSince` / `History` / `Status`
  拿到副本。`Close()` 幂等，取消后排队调用方收到 `room.ErrClosed`。
- **有界 Inbox 与控制面分离**：玩家动作走容量 `Options.InboxSize`（默认 64）的数据面频道，
  满了 `Submit` 立即返回 `room.ErrInboxFull`（不阻塞）；`Advance`/查询/历史走独立控制面
  频道并优先被 select；每阶段重置 `Options.PhaseDuration` 定时器自动推进（0 = 仅手动）。
- **panic 隔离**：每个命令在 `recover()` 边界内执行，规则集 panic 转为 `room.ErrPanic`
  返回给调用方，房间 goroutine 继续存活服务后续命令。
- **事件流**：权威变更追加为不可变 `Event`，`Seq` 从 1 连续递增：
  `game_started` / `action_applied` / `phase_advanced`（含 `from`、回合、`finished`、`winner`）。
  `EventsSince(afterSeq)` 按游标增量补发；`History` 返回一致性的日志 + checkpoint 副本。
- **checkpoint 与重建**：规则集可选实现 `engine.Snapshotter`（`Snapshot`/`Restore`，两套规则集均已实现）；
  房间在 seq 1 及每 `CheckpointEvery`（默认 16，负数关闭周期快照）事件处保存状态快照。
  `room.RestoreFromHistory(rs, h)` = 最新 checkpoint 快照 + 其后事件确定性重放，可校验分歧。

## 发牌器：保底与身份偏好

- `GameConfig.Hints[playerID] = engine.PlayerHint{Preference, PityRole}`，未知玩家/非法值
  返回 `engine.ErrInvalidConfig`。共享实现：`engine.DealRoles`（两个规则集都走这里）。
- **偏好（付费）**：`Preference` 只把该阵营角色的抽取权重提高到 1.5x，配额始终精确，
  永不保证拿到偏好阵营。
- **保底（5 连平民）**：`NextPityStreak` / `PityTokenReady` 维护连续平民计数（非平民或兑换后清零，
  `PityThreshold = 5`）。兑换时通过 `PityRole` 指定具体身份：按座位顺序优先满足，消耗该角色
  配额；配额已被抢空则进入 `Deal.PityFallback`（保留保底令牌、正常参与发牌），成功者进入
  `Deal.PityGranted`，结果记录在 `State.Deal` 且随快照持久化。

## 下一步

后续里程碑（M4 已完成，下一步 M5）：

1. **M4 AI Agent 旁路层（已完成）**：Agent 作为玩家接入房间动作面（超时托管/降级）；工具调用白名单、
   审批、审计与护栏；复盘教练 / Ops Agent 场景落地；LLM 限流、重试、成本与质量观测。
2. **M5 生产加固（下一步）**：完整 Prometheus 指标 / tracing / 告警；登录鉴权升级与密钥管理；迁移管理、
   备份恢复；soak 测试、发布流水线与故障演练；K8s Deployment/Service/Ingress/HPA 与 PG 迁移 Job。
3. **M6 玩法与业务扩展**：新 RuleSet 插件接入验证；商城 / 经济 / 广告 / 赛事等运营能力竖切片。
