# On-call Runbook

## 0. 先判断影响面

```bash
curl -fsS http://127.0.0.1:10000/healthz
curl -fsS -H "X-Admin-Token: $ADMIN_TOKEN" http://127.0.0.1:10000/metrics | head -50
kubectl -n felix-production get pods,svc,ingress,hpa
kubectl -n felix-production logs deploy/felix-server --tail=200
```

按告警选择下面章节；任何 page 都要记录时间线。

## 1. HTTP 5xx / 可用性下降

1. 看 `/metrics` 的 `felix_http_requests_total{status=~"5.."}` 定位 route。
2. 查日志 `http_request` + `request_id`；如果是 PG 相关，查 `postgres_migrate_failed`、`store: ...`。
3. 检查 PG 连接与迁移版本：
   ```bash
   psql "$DATABASE_URL" -c 'select version();'
   psql "$DATABASE_URL" -c 'select count(*) from room_events;'
   ```
4. 最近发布导致 → `kubectl rollout undo deploy/felix-server`；先回滚再分析。

## 2. Agent 降级 / 工具错误

1. 看 `felix_agent_degraded_total` 与 `felix_agent_tool_errors_total` 增长率。
2. 查 `AGENT_LLM_BASE_URL`/key/网络；LLM 不可用时应自动降级到 rule planner，且 run 标记 `degraded=true`。
3. 如果是工具错误，从 audit 查 run：
   ```bash
   curl -H "Authorization: Bearer $TOKEN" \
     "$BASE/api/v1/rooms/$ROOM/agent/audit?limit=50"
   ```
4. 不要手工跳过审批；只能 reject 陈旧/错误草案。

## 3. 审批积压 / 陈旧草案

1. `felix_agent_runs_awaiting_approval` 持续上升 → 检查前端审批人是否在线。
2. 房间已推进后点 Approve 应返回 `agent_run_stale`；这是保护，不是故障。
3. 批量清理：用 reject + 审计记录，禁止直接改 DB 状态。

## 4. WS 连接骤降 / 重连补发

1. 看 `felix_ws_connections`、Ingress 5xx、Pod 重启。
2. 确认 owner 迁移：
   ```bash
   psql "$DATABASE_URL" -c 'select room_id, instance_id, fencing_token, lease_expires_at from room_owners order by room_id limit 20;'
   ```
3. 客户端应自动重连带 `after=<last_seq>`；检查新 owner 的 `felix_http_requests_total{route="/api/v1/rooms/{roomID}/ws"}`。
4. 老 owner 僵尸写入应被 fencing 拒绝（`room.ErrLeaseLost`）；若出现覆盖，按 P0 处理。

## 5. 优雅停机 / 扩容 / 回滚

```bash
kubectl -n felix-production rollout status deploy/felix-server
kubectl -n felix-production rollout undo deploy/felix-server
```

- 先跑迁移 Job，再滚动 Deployment。
- `terminationGracePeriodSeconds=40`；SIGTERM 后 flush 事件并 `ReleaseLease`，备用节点秒级接管。
- 回滚镜像不自动回滚 DB schema；迁移需保持向后兼容（expand/contract）。

## 6. 备份恢复演练

```bash
DATABASE_URL='postgres://.../felix?sslmode=disable' \
RESTORE_DB='felix_restore_check' \
scripts/backup-restore.sh
```

验证 `rooms / room_events / room_owners / agent_runs / users` 行数，再删除临时库。
恢复后先只读验证，再切流量。

## 7. 密钥轮换

1. 在 Secret 的 `SESSION_SECRETS` 前面加新密钥，保留旧密钥。
2. 滚动重启 Deployment。
3. 等一个 `SESSION_TTL` 后删除旧密钥。
4. 轮换 `ADMIN_TOKEN` 时同步更新 Prometheus scrape secret。

## 8. 升级检查清单

- [ ] CI：gofmt / vet / unit / race / Agent Eval / web build
- [ ] 迁移 Job 成功
- [ ] `/healthz` 就绪
- [ ] `/metrics` 有 Agent 指标
- [ ] 审批流 dry-run → approve → 审计可查
- [ ] kill owner 后客户端重连且 seq 连续

## 9. 混沌 / staging 校验

```bash
# lease/fencing、WS 接管、Agent 降级
TEST_DATABASE_URL='postgres://...' scripts/chaos.sh suite

# 硬杀 owner，验证客户端重连与 after 补发
DATABASE_URL='postgres://.../felix_demo?sslmode=disable' scripts/chaos.sh owner-kill

# 检查 Kustomize 渲染与官方 API 对象
scripts/k8s.sh validate

# staging 冒烟：health + metrics + guest + room + agent dry-run
BASE='https://felix-staging.example.com' ADMIN_TOKEN='...' scripts/staging-smoke.sh
```

## 10. M6.3 / M6.4 / P2

```bash
# WS 连接压测（先 port-forward felix-server 10000）
ROOMS=10 SEATS=12 DURATION=15s scripts/loadtest.sh ws

# AI 实时解说 run（只读）
curl -X POST "$BASE/api/v1/rooms/$ROOM/agent/runs" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"scenario":"commentary"}'

# 管理员强制关房
curl -X DELETE "$BASE/api/v1/admin/rooms/$ROOM" -H "X-Admin-Token: $ADMIN_TOKEN"
```
