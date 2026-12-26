import { Activity, AlertTriangle, ArrowUpRight, Bot, Clock3, Coins, DoorOpen, Gauge, ShieldAlert, Users } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { SourceBadge } from '@/components/ops/SourceBadge'
import { Metric } from '@/components/ops/Metric'
import { TrendCard, roomActivityPoints, tokenPoints } from '@/components/ops/trends'
import type { HealthState, } from '@/hooks/use-ops-console'
import type { AgentRun, AgentStats, RoomInfo } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

interface OverviewProps {
  rooms: RoomInfo[]
  stats: AgentStats | null
  health: HealthState
  pendingRuns: AgentRun[]
  onOpenApprovals: () => void
  onOpenRuns: () => void
  onOpenRoom: (roomId: string) => void
}

interface Alert {
  level: 'critical' | 'warning' | 'info'
  title: string
  detail: string
  source: 'live' | 'mock'
}

function staleRooms(rooms: RoomInfo[]): RoomInfo[] {
  const now = Date.now()
  return rooms.filter((room) => !room.finished && now - new Date(room.updated_at).getTime() > 90_000)
}

export function OverviewView({ rooms, stats, health, pendingRuns, onOpenApprovals, onOpenRuns, onOpenRoom }: OverviewProps) {
  const { tr } = useI18n()
  const active = rooms.filter((room) => !room.finished)
  const players = rooms.reduce((sum, room) => sum + room.players.length, 0)
  const alive = rooms.reduce((sum, room) => sum + room.players.filter((p) => p.alive).length, 0)
  const stale = staleRooms(rooms)
  const alerts: Alert[] = [
    ...(!health.ok ? [{ level: 'critical' as const, title: tr('Gateway healthz unreachable', 'Gateway healthz 不可达'), detail: tr('Check Go backend :10000', '检查 Go backend :10000'), source: 'live' as const }] : []),
    ...(pendingRuns.length ? [{ level: 'warning' as const, title: tr(`${pendingRuns.length} drafts waiting for approval`, `${pendingRuns.length} 个 Draft 等待审批`), detail: tr('Config dry-run or player action held by guardrails', '配置 dry-run 或玩家动作被护栏拦截'), source: 'live' as const }] : []),
    ...(stale.length ? [{ level: 'warning' as const, title: tr(`${stale.length} rooms heartbeat > 90s`, `${stale.length} 个房间心跳超过 90 秒`), detail: tr('Possible disconnect, stalled timer, or lost actor lease', '可能断线、计时停摆或 actor 失去租约'), source: 'mock' as const }] : []),
    ...(stats && stats.failed > 0 ? [{ level: 'critical' as const, title: tr(`${stats.failed} Agent Runs failed`, `${stats.failed} 次 Agent Run 失败`), detail: tr('Inspect error / degraded flags in Agent Runs', '查看 Agent Runs 的 error / degraded 标记'), source: 'live' as const }] : []),
    ...(stats && stats.degraded > 0 ? [{ level: 'info' as const, title: tr(`${stats.degraded} Runs used RULE FALLBACK`, `${stats.degraded} 次 Run 走了 RULE FALLBACK`), detail: tr('Degraded after LLM failure; assess quality impact', 'LLM 失败后已降级，评估质量影响'), source: 'live' as const }] : []),
  ]

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-lg font-semibold tracking-tight text-zinc-100">{tr('Overview', '总览')}</h1>
            <SourceBadge source="live" />
          </div>
          <p className="mt-1 text-xs text-zinc-500">{tr('Global posture · room actors, agent cost, guardrails and approval queue', '全局态势 · 房间 actor、Agent 成本、护栏与审批队列')}</p>
        </div>
        <div className="flex items-center gap-2 font-mono text-[10px] text-zinc-500">
          <span className="size-1.5 rounded-full bg-emerald-400" />
          {tr('last sync', '最近同步')} {health.checkedAt ? formatClock(health.checkedAt) : '—'} · {health.latencyMs}ms
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-6">
        <Metric label={tr('Active rooms', '活跃房间')} value={active.length} detail={tr(`${rooms.length} total · ${players} seats`, `共 ${rooms.length} 间 · ${players} 个座位`)} icon={<DoorOpen className="size-3.5" />} />
        <Metric label={tr('Alive players', '存活玩家')} value={alive} detail={tr(`${players - alive} eliminated`, `已出局 ${players - alive} 人`)} icon={<Users className="size-3.5" />} />
        <Metric label={tr('Pending drafts', '待审批草案')} value={pendingRuns.length} detail={tr('approval queue', '审批队列')} icon={<ShieldAlert className="size-3.5" />} />
        <Metric label={tr('Agent runs', 'Agent 运行')} value={stats?.runs ?? 0} detail={tr(`${stats?.executed ?? 0} executed · ${stats?.failed ?? 0} failed`, `已执行 ${stats?.executed ?? 0} · 失败 ${stats?.failed ?? 0}`)} icon={<Bot className="size-3.5" />} />
        <Metric label={tr('Tool errors', '工具错误')} value={stats?.tool_errors ?? 0} detail={tr(`${stats?.tool_calls ?? 0} tool calls`, `${stats?.tool_calls ?? 0} 次工具调用`)} icon={<Gauge className="size-3.5" />} />
        <Metric label={tr('Token / cost', 'Token / 成本')} value={(stats?.total_tokens ?? 0).toLocaleString()} detail={`$${(stats?.cost_usd ?? 0).toFixed(4)}`} icon={<Coins className="size-3.5" />} />
      </div>

      <div className="grid gap-3 xl:grid-cols-2">
        <TrendCard title={tr('Room activity', '房间活跃度')} subtitle={tr('Latest seq by room · derived from admin room snapshot', '各房间最新 seq · 由管理端房间快照推导')} points={roomActivityPoints(rooms)} source="derived" unit={tr('events', '事件')} />
        <TrendCard title={tr('Token curve', 'Token 曲线')} subtitle={tr('Approximation from aggregate counters · no historical token API', '基于聚合计数估算 · 暂无历史 Token API')} points={tokenPoints(stats?.total_tokens ?? 0, stats?.cost_usd ?? 0)} source="mock-series" unit="tokens" />
      </div>

      <div className="grid gap-3 xl:grid-cols-[1.1fr_.9fr]">
        <Card className="min-w-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><AlertTriangle className="size-3.5 text-amber-400" /> {tr('Active alerts', '活跃告警')}</div>
            <span className="font-mono text-[10px] text-zinc-500">{alerts.length} {tr('open', '条')}</span>
          </div>
          <div className="divide-y divide-zinc-800/70">
            {alerts.length === 0 && <div className="px-4 py-8 text-center text-xs text-zinc-500">{tr('No active alerts. Rooms and agent metrics are stable.', '没有活跃告警，房间与 Agent 指标平稳。')}</div>}
            {alerts.map((alert) => (
              <div key={`${alert.title}-${alert.detail}`} className="flex items-start gap-3 px-4 py-3">
                <span className={cn('mt-1 size-1.5 shrink-0 rounded-full', alert.level === 'critical' ? 'bg-red-400' : alert.level === 'warning' ? 'bg-amber-400' : 'bg-sky-400')} />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 text-xs text-zinc-200">
                    {alert.title}
                    <SourceBadge source={alert.source} />
                  </div>
                  <div className="mt-1 text-[10px] text-zinc-500">{alert.detail}</div>
                </div>
              </div>
            ))}
          </div>
        </Card>

        <Card className="min-w-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><ShieldAlert className="size-3.5 text-amber-300" /> {tr('Approval shortcut', '审批快捷入口')}</div>
            <Button size="xs" variant="outline" onClick={onOpenApprovals}>{tr('Open queue', '打开队列')} <ArrowUpRight /></Button>
          </div>
          <div className="divide-y divide-zinc-800/70">
            {pendingRuns.length === 0 && <div className="px-4 py-8 text-center text-xs text-zinc-500">{tr('Queue is empty. Trigger an Ops Run and its draft will appear here.', '队列为空。触发一个 Ops Run 后，待审批草案会出现在这里。')}</div>}
            {pendingRuns.slice(0, 4).map((run) => (
              <button key={run.id} type="button" onClick={onOpenApprovals} className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-zinc-900/60">
                <span className="grid size-7 place-items-center rounded border border-zinc-800 bg-zinc-900 font-mono text-[9px] text-zinc-400">{run.scenario.slice(0, 2).toUpperCase()}</span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-xs text-zinc-200">{run.draft?.summary ?? run.id}</span>
                  <span className="mt-0.5 block font-mono text-[9px] text-zinc-600">{run.room_id} · {run.id}</span>
                </span>
                <Badge variant="warning">{tr('awaiting', '待审批')}</Badge>
              </button>
            ))}
          </div>
        </Card>
      </div>

      <Card className="min-w-0 gap-0 p-0">
        <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
          <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><Activity className="size-3.5 text-zinc-400" /> {tr('Live room pulse', '实时房间脉搏')}</div>
          <Button size="xs" variant="outline" onClick={onOpenRuns}>{tr('Recent runs', '最近运行')} <ArrowUpRight /></Button>
        </div>
        <div className="grid gap-px bg-zinc-800/60 sm:grid-cols-2 xl:grid-cols-4">
          {rooms.slice(0, 4).map((room) => (
            <button key={room.room_id} type="button" onClick={() => onOpenRoom(room.room_id)} className="bg-zinc-950 p-4 text-left hover:bg-zinc-900/70">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate font-mono text-[11px] text-zinc-300">{room.room_id.slice(-14)}</span>
                <Badge variant={room.finished ? 'muted' : 'success'}>{room.finished ? tr('closed', '已结束') : tr('live', '进行中')}</Badge>
              </div>
              <div className="mt-2 flex items-center gap-2 font-mono text-[10px] text-zinc-500">
                <span>{room.rule_set}</span><span>·</span><span>R{room.round}</span><span>·</span><span>seq {room.latest_seq}</span>
              </div>
              <div className="mt-3 flex items-center gap-1 text-[10px] text-zinc-500"><Clock3 className="size-3" /> {formatClock(room.updated_at)}</div>
            </button>
          ))}
          {rooms.length === 0 && <div className="col-span-full bg-zinc-950 px-4 py-8 text-center text-xs text-zinc-500">{tr('No rooms. Check ADMIN_TOKEN or the backend connection.', '没有房间。检查 ADMIN_TOKEN 或后端连接。')}</div>}
        </div>
      </Card>
    </div>
  )
}
