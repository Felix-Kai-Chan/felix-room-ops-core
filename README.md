# felix-room-ops-core

棋牌/休闲游戏平台 + AI Agent 旁路层的单仓库项目。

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

**M3 前置收尾已完成**：真实 PostgreSQL 18 上验证 Store 集成测试；补齐 `Dockerfile` /
`docker-compose.yml`（PostgreSQL + server + test profile）与 GitHub Actions CI（含 PG service）；
README 路线图与里程碑对齐。

**前端控制台已启动（M3 并行）**：`web/` 暗黑控制台（Vite + React + Tailwind + shadcn/ui 风格），
覆盖建房 / 独立游客视角切换 / Public·Mafia·Police 事件流 / WS 断线重连 seq 补发，
以及 Ops Agent 工具链与 dry-run 审批的 M4 预览界面。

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
│   └── manager.go          幂等建房、成员校验、房间注册/路由、Recover 与优雅 Shutdown
├── store/                  持久化实现（同一 Store 契约）
│   ├── memory.go           内存 Store（测试 / 本地无 PG）
│   ├── pg.go               PostgreSQL Store：rooms / room_events / room_checkpoints 原子提交与恢复
│   └── migrations/         迁移 SQL（go:embed，启动可幂等执行）
├── gateway/                HTTP + WebSocket 接入层
│   ├── auth.go             游客令牌（HMAC-SHA256）与按玩家令牌桶限流
│   ├── gateway.go          REST 路由、鉴权、错误映射、请求日志与 metrics
│   ├── ws.go               WS 命令/事件帧、welcome、after 补发、轮询推送
│   ├── protocol.go         线协议 DTO 与稳定错误码
│   ├── dedup.go            client_msg_id / Idempotency-Key 动作去重
│   └── metrics.go          /metrics 最小指标集
├── cmd/server/             服务入口：PG 迁移/恢复、HTTP 服务、SIGTERM 优雅退出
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
curl -s http://localhost:8080/healthz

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
npm run dev        # http://127.0.0.1:5173，代理 /api 与 WS 到 :8080
```

- 默认代理 `http://127.0.0.1:8080`，可用 `VITE_API_PROXY` 覆盖。
- 点“创建演示房间”：前端自动申请 N 个游客身份（每座位独立 token）并建房；左栏切换
  S1–S12 视角即可核对视角隔离（自己的身份 / 同阵营队友可见，其余显示“身份隐藏”）。
- 事件流只切 `Public` / `Mafia` / `Police` 三个通道，每条事件带 seq 与到达时间。点“模拟断线”后
  用 REST 推进阶段或提交动作制造 seq 缺口，再点“重连并补发 N 条”，缺失事件会以琥珀色
  “补发”标记插入流中（对应 WS `after` 游标补发）。
- 右栏 Ops Agent：点击“运行巡检”播放工具调用链，`Approve & Execute` / `Reject` 演示审批闭环
  （M4 接入真实 Agent 后替换为真实工具与审批 API）。
- 会话保存在 localStorage：刷新页面会按原房间、原视角恢复，并重新连 WS 补发事件。
- 前端质量命令：`npm run typecheck` / `npm test` / `npm run build`（CI 已包含）。

常用环境变量：`HTTP_ADDR`（`:8080`）、`DATABASE_URL`、`SESSION_SECRET`、`SESSION_TTL`（`24h`）、
`RATE_RPS`（`10`，<=0 关闭）、`RATE_BURST`（`20`）、`PHASE_DURATION`（`0` 关闭自动推进）、
`CHECKPOINT_EVERY`（`16`）、`INBOX_SIZE`（`64`）、`PERSIST_TIMEOUT`（`5s`）、
`WS_POLL_INTERVAL`（`100ms`）、`SHUTDOWN_TIMEOUT`（`10s`）。`docker-compose.yml` 中的 server
支持用同名环境变量覆盖默认值（如 `SESSION_SECRET=... docker compose up`）。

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
- 当前动作幂等去重为进程内缓存；跨重启的动作级幂等将在后续把 key 写入事件/事务时补齐。
- 多副本路由/租约尚未实现：`Lobby`/`Router`/`RoomHandle` 契约已独立，后续可在不改协议与
  RuleSet 的前提下替换为 PG 目录 + owner 路由。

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
- 预设：`Preset9()` 3/3/1/1+1平民，`Preset12()` 3/3/1/1+4平民，`Preset16()` 4/4/1/1+6平民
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

后续里程碑（M3 起）：

1. **M3 多副本与水平扩展**：PG 房间归属租约 + fencing token 保证单写者；`RoomRouter` 落实为
   PG 目录 + 转发 / `307` 重定向；恢复抢租约与节点宕机接管；跨重启/跨实例动作幂等与分布式限流；
   断线重连补发、慢客户端背压的故障演练，轻量压测与 pprof 基线记录。
2. **M4 AI Agent 旁路层**：Agent 作为玩家接入房间动作面（超时托管/降级）；工具调用白名单、
   审批、审计与护栏；复盘教练 / Ops Agent 场景落地；LLM 限流、重试、成本与质量观测。
3. **M5 生产加固**：完整 Prometheus 指标 / tracing / 告警；登录鉴权升级与密钥管理；迁移管理、
   备份恢复；soak 测试、发布流水线与故障演练。
4. **M6 玩法与业务扩展**：新 RuleSet 插件接入验证；商城 / 经济 / 广告 / 赛事等运营能力竖切片。
