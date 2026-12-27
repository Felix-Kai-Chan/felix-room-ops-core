# Benchmark / 排障记录

## 环境

- 单机 PostgreSQL 18（同机）
- `RATE_RPS=0`，2 房间 × 12 人，16 goroutine，持续 8s
- Go 1.25，Linux，`cmd/loadtest`

## 基线

| 指标 | 数值 |
|---|---|
| 总请求 | 25,730 |
| RPS | ≈3,216 |
| 错误 | 0 |
| 动作 P50 | ≈1.96ms |
| 动作 P95 | ≈13.6ms |
| 动作 P99 | ≈55.0ms |

命令：

```bash
RATE_RPS=0 go run ./cmd/loadtest -rooms 2 -players 12 -concurrency 16 -duration 8s
```

保留默认 `RATE_RPS=10` 会快速出现 `429`，这是每玩家共享令牌桶的预期保护行为。

`scripts/loadtest.sh soak` 烟测（内存模式、2 房间 × 12 人、3s、16 workers）：
44,452 请求，≈14,816 RPS，0 错误，P50 0.71ms / P95 2.47ms / P99 4.74ms。
该数字只验证脚本与内存路径；生产容量以 PG 基线为准。

## RTO / 故障接管

| 场景 | 观察 |
|---|---|
| 优雅停机（SIGTERM → Shutdown → ReleaseLease） | 备用节点无需等 TTL，< 2s 接管（`TestM5_GracefulShutdownReleasesLeaseForImmediateTakeover`） |
| owner 进程崩溃（不释放租约） | 等 `LEASE_TTL` 后接管；测试用 250–300ms TTL 验证 fencing 与新 owner 事件继续 |
| WS owner 迁移 | 旧连接断开，客户端重连到新 owner，`after` 补发事件不丢（`TestM3_GatewayForwardsRoomsAndTakesOverAfterOwnerLoss`） |

## 真实排障案例：fencing token 被 ReleaseLease 重置

**现象**：M5.1 新增 fencing DB 测试时，`ReleaseLease` 后新 owner 的 `fencing_token` 又从 1 开始。
旧 owner 如果还持有旧 token=1，就可能在新 owner 写入时通过 DB 校验，形成“僵尸覆盖”。

**定位**：对比 `room_owners` 的 acquire 逻辑与 release 逻辑：

- acquire：`ON CONFLICT ... fencing_token = room_owners.fencing_token + 1`
- release：`DELETE FROM room_owners ...`

`DELETE` 把 token 历史一起删掉，下一次 acquire 重新从 1 开始，单调 fencing 保证被破坏。

**修复**：`ReleaseLease` 改为只把 `lease_expires_at` 置为过期，保留行和 token；同时 `GetLease` 只返回未过期租约。
新增 `TestPGFencingRejectsStaleCommit`：新 owner 接管后，老 owner 带旧 fence 提交 `room_events`/checkpoint，
必须返回 `room.ErrLeaseLost`，且事件与 checkpoint 不落盘。

**回归**：`go test ./internal/store ./internal/lobby ./internal/gateway -race` 通过；fencing 测试覆盖 DB 层。

## pprof / race 使用

```bash
# 管理端口（生产由 NetworkPolicy 限制为 monitoring 命名空间）
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
go test ./... -race -count=1
```

当前 race 全量测试通过；最近一次真实硬 bug 是上面的 fencing token 重置（由 DB 回归测试发现），
不是 pprof 采样发现。后续压测建议同时保留 `pprof` CPU/heap 快照与 `loadtest` 输出，便于对比回归。
