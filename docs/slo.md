# SLO / 错误预算

## 服务目标（首版）

| SLI | 目标 SLO | 窗口 | 错误预算 |
|---|---|---|---|
| HTTP 可用性（非 5xx） | 99.9% | 30 天 | 43m 12s |
| 动作接口 P99 | < 250ms | 30 天 | 1% 慢请求预算 |
| WS 重连补发成功率 | 99.9% | 30 天 | 0.1% |
| Agent 成功率（非 failed/degraded） | 99% | 30 天 | 7h 12m |
| 审批陈旧拒绝率（stale） | < 5% | 7 天 | 观察项，不设强预算 |

## Prometheus 表达式

```promql
# 5 分钟错误率
sum(rate(felix_http_requests_total{status=~"5.."}[5m]))
/
clamp_min(sum(rate(felix_http_requests_total[5m])), 1)

# Agent 降级率
sum(rate(felix_agent_degraded_total[10m]))
/
clamp_min(sum(rate(felix_agent_runs_total[10m])), 1)

# 审批积压
felix_agent_runs_awaiting_approval

# WS 连接量
felix_ws_connections
```

告警规则见 `deploy/observability/prometheus-rules.yaml`。建议：
- 2% 5xx 持续 10m → page（快速燃烧）
- 5xx 持续 1h 但低于 page 阈值 → ticket（慢速燃烧）
- Agent 降级 > 20% 持续 15m → ticket
- 审批积压 > 20 持续 10m → ticket

## 错误预算策略

- 30 天预算消耗 > 50%：暂停非必要发布，优先修复稳定性。
- 预算耗尽：只允许回滚/修复类变更，下一次发布前补齐复盘。
- 每个 page 告警必须产出：时间线、影响面、根因、修复、回归测试。

## 压测与容量

```bash
# 短压测
RATE_RPS=0 go run ./cmd/loadtest -rooms 2 -players 12 -concurrency 16 -duration 8s

# 多轮 soak（需先启动 server）
ROUNDS=3 DURATION=30s ROOMS=4 scripts/loadtest.sh soak
```

容量结论以 `docs/benchmark.md` 为准；扩容优先看 `felix_ws_connections`、CPU 和动作 P99。
