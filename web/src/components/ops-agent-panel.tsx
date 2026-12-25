import { useEffect, useState, type ReactNode } from 'react'
import {
  Activity,
  Bot,
  Check,
  ChevronRight,
  FileText,
  GitPullRequest,
  Hash,
  ListTree,
  LoaderCircle,
  Play,
  Radio,
  RotateCcw,
  ShieldCheck,
  X,
} from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { ThroughputChart } from '@/components/throughput-chart'
import * as api from '@/lib/api'
import type {
  AgentAuditEntry,
  AgentRun,
  AgentStats,
  AgentToolCall,
  AgentToolSpec,
  AgentScenario,
  ConnState,
  CreateAgentRunRequest,
  RoomEvent,
  View,
} from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'

interface OpsAgentPanelProps {
  roomId: string
  token: string
  viewerId: string
  view: View | null
  events: RoomEvent[]
  cursorSeq: number
  missingSeq: number
  conn: ConnState
}

const STATUS_META: Record<string, { label: string; badge: 'warning' | 'success' | 'destructive' | 'info' | 'muted' }> = {
  pending: { label: '准备中', badge: 'info' },
  awaiting_approval: { label: '待审批', badge: 'warning' },
  approved: { label: '已批准', badge: 'success' },
  rejected: { label: '已拒绝', badge: 'destructive' },
  executed: { label: '已执行', badge: 'success' },
  failed: { label: '失败', badge: 'destructive' },
  expired: { label: '已过期', badge: 'muted' },
  stale: { label: '已陈旧', badge: 'warning' },
}

const SCENARIOS: { value: AgentScenario; label: string; hint: string }[] = [
  { value: 'ops_agent', label: 'Ops', hint: '告警解释 / 配置建议' },
  { value: 'review_coach', label: 'Coach', hint: '只读复盘' },
  { value: 'commentary', label: 'Cast', hint: 'AI 实时解说' },
  { value: 'delegate', label: 'Delegate', hint: '托管玩家动作' },
]

export function OpsAgentPanel({ roomId, token, viewerId, view, events, cursorSeq, missingSeq, conn }: OpsAgentPanelProps) {
  const [tools, setTools] = useState<AgentToolSpec[]>([])
  const [stats, setStats] = useState<AgentStats | null>(null)
  const [runs, setRuns] = useState<AgentRun[]>([])
  const [audit, setAudit] = useState<AgentAuditEntry[]>([])
  const [current, setCurrent] = useState<AgentRun | null>(null)
  const [loading, setLoading] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [deciding, setDeciding] = useState(false)
  const [scenario, setScenario] = useState<AgentScenario>('ops_agent')
  const [fallback, setFallback] = useState<'abstain' | 'follow'>('abstain')
  const [actionType, setActionType] = useState('')
  const [targetId, setTargetId] = useState('')

  async function loadData(selectLatest = false) {
    if (!token) return
    setRefreshing(true)
    try {
      const [toolRes, statsRes, runRes, auditRes] = await Promise.allSettled([
        api.listAgentTools(token),
        api.getAgentStats(token),
        api.listAgentRuns(token, roomId, 10),
        api.listAgentAudit(token, roomId, 12),
      ])
      if (toolRes.status === 'fulfilled') setTools(toolRes.value.tools)
      if (statsRes.status === 'fulfilled') setStats(statsRes.value)
      if (runRes.status === 'fulfilled') {
        setRuns(runRes.value)
        if (selectLatest) setCurrent((prev) => prev ?? runRes.value[0] ?? null)
      }
      if (auditRes.status === 'fulfilled') setAudit(auditRes.value)
      const rejected = [toolRes, statsRes, runRes, auditRes].find((r) => r.status === 'rejected')
      if (rejected && rejected.status === 'rejected') {
        toast.error('Agent 服务不可用', { description: api.describeApiError(rejected.reason) })
      }
    } finally {
      setRefreshing(false)
    }
  }

  useEffect(() => {
    setCurrent(null)
    setRuns([])
    setAudit([])
    setStats(null)
    void loadData(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [roomId, token])

  async function startRun() {
    if (!token || loading) return
    setLoading(true)
    try {
      const req: CreateAgentRunRequest = { scenario, fallback }
      if (scenario === 'delegate') {
        if (actionType.trim()) req.action_type = actionType.trim()
        if (targetId.trim()) req.target_id = targetId.trim()
      }
      const run = await api.createAgentRun(token, roomId, req)
      setCurrent(run)
      await loadData(false)
      toast.success(run.status === 'awaiting_approval' ? 'Agent 草案待审批' : 'Agent 巡检完成', {
        description: `${SCENARIOS.find((s) => s.value === scenario)?.label ?? scenario} · ${run.tool_calls?.length ?? 0} 个工具 · seq #${run.event?.seq ?? '—'}`,
      })
    } catch (err) {
      toast.error('Agent 运行失败', { description: api.describeApiError(err) })
    } finally {
      setLoading(false)
    }
  }

  async function decide(kind: 'approve' | 'reject') {
    if (!token || !current || deciding) return
    setDeciding(true)
    try {
      const updated = await api.decideAgentRun(token, roomId, current.id, {
        kind,
        note: kind === 'approve' ? 'approved from Ops Console' : 'rejected from Ops Console',
      })
      setCurrent(updated)
      await loadData(false)
      if (kind === 'approve') {
        toast.success(updated.status === 'executed' ? '已批准并执行' : '已批准', {
          description: updated.event ? `已通过 SubmitAction 写入 seq #${updated.event.seq}` : 'dry_run 配置草案，无真实副作用',
        })
      } else {
        toast('已拒绝草案', { description: '未提交任何玩家动作或配置变更' })
      }
    } catch (err) {
      toast.error('审批失败', { description: api.describeApiError(err) })
    } finally {
      setDeciding(false)
    }
  }

  const toolCalls = current?.tool_calls ?? []
  const maxDuration = Math.max(1, ...toolCalls.map((c) => c.duration_ms))
  const status = current?.status ?? 'pending'
  const statusMeta = STATUS_META[status] ?? STATUS_META.pending
  const draft = current?.draft
  const pending = status === 'awaiting_approval'

  return (
    <Card className="flex min-h-[640px] min-w-0 flex-col gap-0 overflow-hidden xl:min-h-0 xl:h-full">
      <div className="flex items-center justify-between gap-2 border-b border-border/70 px-4 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <div className="grid size-8 shrink-0 place-items-center rounded-md border border-border bg-zinc-900">
            <Bot className="size-4 text-zinc-300" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2 text-sm font-medium">
              Agent Bypass
              <Badge variant="success" className="h-4 px-1.5 font-mono text-[9px] tracking-wider">
                M4 LIVE
              </Badge>
            </div>
            <div className="truncate text-[11px] text-muted-foreground">只读工具链 → dry_run 草案 → 人工审批 → SubmitAction</div>
          </div>
        </div>
        <Button size="xs" variant="outline" onClick={() => void loadData(false)} disabled={refreshing}>
          {refreshing ? <LoaderCircle className="animate-spin" /> : <RotateCcw />}
          {refreshing ? '刷新中' : '刷新'}
        </Button>
      </div>

      <ScrollArea className="min-h-0 min-w-0 flex-1">
        <div className="flex min-w-0 flex-col gap-5 p-4">
          <section className="min-w-0">
            <div className="mb-2 flex flex-wrap items-center gap-1.5">
              {SCENARIOS.map((s) => (
                <Button
                  key={s.value}
                  size="xs"
                  variant={scenario === s.value ? 'secondary' : 'ghost'}
                  onClick={() => setScenario(s.value)}
                  title={s.hint}
                  disabled={loading}
                >
                  {s.label}
                </Button>
              ))}
              <span className="ml-auto font-mono text-[10px] text-zinc-600">{viewerId || 'no viewer'}</span>
            </div>
            {scenario === 'delegate' && (
              <div className="mb-2 grid grid-cols-2 gap-2">
                <Input
                  value={actionType}
                  onChange={(e) => setActionType(e.target.value)}
                  placeholder="action_type（可选）"
                  className="h-8 font-mono text-xs"
                />
                <Input
                  value={targetId}
                  onChange={(e) => setTargetId(e.target.value)}
                  placeholder="target_id（可选）"
                  className="h-8 font-mono text-xs"
                />
              </div>
            )}
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" onClick={() => void startRun()} disabled={loading || !token}>
                {loading ? <LoaderCircle className="animate-spin" /> : <Play />}
                {loading ? '运行中…' : '运行 Agent'}
              </Button>
              <select
                value={fallback}
                onChange={(e) => setFallback(e.target.value as 'abstain' | 'follow')}
                disabled={scenario !== 'delegate' || loading}
                className="h-8 rounded-md border border-border bg-zinc-900/60 px-2 font-mono text-[11px] text-zinc-300 disabled:opacity-40"
                title="超时降级策略"
              >
                <option value="abstain">fallback: abstain</option>
                <option value="follow">fallback: follow</option>
              </select>
              {current && (
                <span className="ml-auto font-mono text-[10px] text-zinc-600">
                  run {current.id.slice(0, 12)}… · prompt v{current.prompt_version} · {current.model}
                </span>
              )}
            </div>
          </section>

          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <ListTree className="size-3.5 text-zinc-500" />
                工具调用链
              </h3>
              <span className="font-mono text-[10px] text-zinc-500">
                {toolCalls.length} tools · {toolCalls.reduce((sum, c) => sum + c.duration_ms, 0)}ms
              </span>
            </div>
            <div className="overflow-hidden rounded-lg border border-border/80 bg-zinc-950/50">
              {toolCalls.length === 0 ? (
                <div className="px-3 py-4 text-[11px] text-zinc-600">
                  运行 Agent 后显示白名单工具的真实 JSON 结果。
                </div>
              ) : (
                toolCalls.map((call, idx) => (
                  <TraceRow key={call.id} call={call} index={idx} maxDuration={maxDuration} />
                ))
              )}
            </div>
          </section>

          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <Activity className="size-3.5 text-zinc-500" />
                Agent 指标
              </h3>
              <span className="font-mono text-[10px] text-zinc-600">
                phase={view?.phase ?? '—'} · round={view?.round ?? 0}
              </span>
            </div>
            <div className="grid grid-cols-3 gap-2">
              <StatTile label="RUNS" value={String(stats?.runs ?? 0)} icon={<Bot className="size-3 text-zinc-500" />} />
              <StatTile
                label="待审批"
                value={String(stats?.awaiting_approval ?? 0)}
                icon={<GitPullRequest className="size-3 text-zinc-500" />}
                accent={(stats?.awaiting_approval ?? 0) > 0}
              />
              <StatTile
                label="TOKENS"
                value={String(stats?.total_tokens ?? 0)}
                icon={<Hash className="size-3 text-zinc-500" />}
              />
            </div>
            <div className="mt-2 grid grid-cols-3 gap-2">
              <StatTile label="EXECUTED" value={String(stats?.executed ?? 0)} icon={<Check className="size-3 text-zinc-500" />} />
              <StatTile label="DEGRADED" value={String(stats?.degraded ?? 0)} icon={<ShieldCheck className="size-3 text-zinc-500" />} />
              <StatTile
                label="SEQ 游标"
                value={`#${cursorSeq}`}
                icon={<Radio className={cn('size-3', missingSeq > 0 ? 'text-amber-400' : 'text-zinc-500')} />}
                accent={missingSeq > 0}
              />
            </div>
            <div className="mt-2 h-[80px] rounded-lg border border-border/80 bg-zinc-950/50 px-1.5 pt-1.5">
              <ThroughputChart events={events} />
            </div>
            <div className="mt-1.5 flex items-center justify-between font-mono text-[10px] text-zinc-600">
              <span>ws={conn} · seq_lag={missingSeq} · events={events.length}</span>
              <span>{tools.length} whitelisted tools</span>
            </div>
          </section>

          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <GitPullRequest className="size-3.5 text-zinc-500" />
                草案与人工审批
              </h3>
              <span className="font-mono text-[10px] text-zinc-600">human-in-the-loop</span>
            </div>

            <div
              className={cn(
                'overflow-hidden rounded-lg border bg-zinc-950/50',
                pending && 'border-amber-500/30',
                status === 'executed' && 'border-emerald-500/30',
                status === 'rejected' && 'border-red-500/30',
                status === 'failed' && 'border-red-500/30',
                status === 'expired' && 'border-zinc-700',
              )}
            >
              <div className="flex items-start justify-between gap-3 border-b border-border/70 px-3 py-2.5">
                <div className="flex min-w-0 items-start gap-2.5">
                  <div
                    className={cn(
                      'mt-0.5 grid size-7 shrink-0 place-items-center rounded-md border',
                      status === 'executed'
                        ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                        : status === 'rejected' || status === 'failed'
                          ? 'border-red-500/30 bg-red-500/10 text-red-300'
                          : 'border-amber-500/30 bg-amber-500/10 text-amber-300',
                    )}
                  >
                    <GitPullRequest className="size-3.5" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-xs font-medium text-zinc-100">
                      {draft?.summary ?? (current ? 'Agent 未生成草案' : '尚未运行 Agent')}
                    </div>
                    <div className="mt-0.5 text-[11px] leading-relaxed text-zinc-500">
                      {draft?.reason ?? '选择场景后点击“运行 Agent”，服务端会记录完整工具 trace 与审批审计。'}
                    </div>
                  </div>
                </div>
                <div className="flex shrink-0 flex-col items-end gap-1">
                  <Badge variant={statusMeta.badge}>{statusMeta.label}</Badge>
                  {draft && (
                    <Badge variant="outline" className="font-mono text-[9px] text-zinc-500">
                      {draft.kind}
                      {current?.degraded ? ' · degraded' : ''}
                    </Badge>
                  )}
                </div>
              </div>

              {draft && (
                <div className="border-b border-border/70 px-3 py-2">
                  <div className="mb-1.5 flex items-center gap-1.5 font-mono text-[10px] text-zinc-500">
                    <FileText className="size-3" />
                    {draft.kind === 'config_change' ? 'config/runtime.env · dry_run' : `draft ${draft.id.slice(0, 14)}`}
                  </div>
                  {draft.action ? (
                    <div className="rounded-md border border-border/70 bg-black/30 px-2 py-1.5 font-mono text-[11px] text-zinc-300">
                      {draft.action.type} → {draft.action.target_id || '—'}
                      <span className="ml-2 text-zinc-600">actor={viewerId || draft.action.actor_id}</span>
                    </div>
                  ) : draft.diff && draft.diff.length > 0 ? (
                    <div className="overflow-hidden rounded-md border border-border/70">
                      {draft.diff.map((line, idx) => (
                        <div
                          key={idx}
                          className={cn(
                            'flex items-start gap-2 px-2 py-0.5 font-mono text-[11px] leading-relaxed',
                            line.kind === 'del' && 'bg-red-500/[0.08] text-red-300',
                            line.kind === 'add' && 'bg-emerald-500/[0.08] text-emerald-300',
                            line.kind === 'ctx' && 'text-zinc-500',
                          )}
                        >
                          <span className="w-3 shrink-0 select-none text-zinc-500">
                            {line.kind === 'del' ? '-' : line.kind === 'add' ? '+' : ''}
                          </span>
                          <span className="min-w-0 whitespace-pre-wrap break-all">{line.text}</span>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <div className="rounded-md border border-border/70 bg-black/30 px-2 py-1.5 text-[11px] text-zinc-500">
                      {draft.kind === 'abstain' ? '弃权：不会提交任何动作。' : '只读报告：无副作用。'}
                    </div>
                  )}
                </div>
              )}

              {pending && (
                <div className="flex flex-wrap items-center gap-2 px-3 py-3">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void decide('reject')}
                    disabled={deciding}
                    className="border-red-500/30 text-red-300 hover:bg-red-500/10 hover:text-red-200"
                  >
                    <X />
                    Reject
                  </Button>
                  <Button
                    size="sm"
                    onClick={() => void decide('approve')}
                    disabled={deciding}
                    className="bg-emerald-500 text-zinc-950 hover:bg-emerald-400"
                  >
                    {deciding ? <LoaderCircle className="animate-spin" /> : <Check />}
                    {deciding ? '执行中…' : 'Approve & Execute'}
                  </Button>
                  <span className="ml-auto font-mono text-[10px] text-zinc-600">
                    {current?.event ? `event #${current.event.seq}` : 'dry_run 无真实副作用'}
                  </span>
                </div>
              )}

              {!pending && current && (
                <div className="flex flex-wrap items-center gap-2 px-3 py-3 text-[11px]">
                  <span
                    className={cn(
                      status === 'executed' && 'text-emerald-300',
                      status === 'rejected' && 'text-red-300',
                      status === 'failed' && 'text-red-300',
                      status === 'expired' && 'text-zinc-400',
                    )}
                  >
                    {status === 'executed'
                      ? current.event
                        ? `已执行 · SubmitAction seq #${current.event.seq}`
                        : '已执行 · dry_run / 只读，无副作用'
                      : status === 'rejected'
                        ? '已拒绝 · 未执行任何变更'
                        : status === 'failed'
                          ? `失败 · ${current.error ?? 'unknown'}`
                          : `状态：${statusMeta.label}`}
                  </span>
                  {current.decision && (
                    <span className="font-mono text-[10px] text-zinc-600">
                      {current.decision.actor_id} · {formatClock(new Date(current.decision.at).getTime())}
                    </span>
                  )}
                </div>
              )}
            </div>
          </section>

          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <Hash className="size-3.5 text-zinc-500" />
                最近运行 / 审计
              </h3>
              <span className="font-mono text-[10px] text-zinc-600">{runs.length} runs</span>
            </div>
            <div className="space-y-1">
              {runs.slice(0, 4).map((run) => (
                <button
                  key={run.id}
                  type="button"
                  onClick={() => setCurrent(run)}
                  className={cn(
                    'flex w-full items-center gap-2 rounded-md border px-2 py-1.5 text-left font-mono text-[10px] transition-colors',
                    current?.id === run.id
                      ? 'border-zinc-600 bg-zinc-900/70 text-zinc-200'
                      : 'border-border/70 bg-zinc-950/40 text-zinc-500 hover:bg-zinc-900/40',
                  )}
                >
                  <span className="w-10 shrink-0">{run.scenario}</span>
                  <span className="w-20 shrink-0 truncate">{run.id.slice(0, 10)}…</span>
                  <Badge variant={STATUS_META[run.status]?.badge ?? 'muted'} className="h-4 px-1 text-[9px]">
                    {STATUS_META[run.status]?.label ?? run.status}
                  </Badge>
                  <span className="ml-auto truncate text-zinc-600">{run.draft?.summary ?? run.model}</span>
                </button>
              ))}
              {runs.length === 0 && <div className="text-[11px] text-zinc-600">暂无 Agent 运行记录。</div>}
            </div>
            {audit.length > 0 && (
              <div className="mt-2 overflow-hidden rounded-md border border-border/70 bg-zinc-950/40">
                {audit.slice(0, 5).map((entry) => (
                  <div
                    key={entry.id}
                    className="flex items-center gap-2 border-b border-border/60 px-2 py-1 font-mono text-[10px] last:border-b-0"
                  >
                    <span className="w-16 shrink-0 text-zinc-400">{entry.action}</span>
                    <span className="min-w-0 flex-1 truncate text-zinc-500">{entry.summary || entry.note || entry.run_id}</span>
                    <span className="shrink-0 text-zinc-600">{entry.actor_id}</span>
                  </div>
                ))}
              </div>
            )}
          </section>

          <div className="rounded-lg border border-dashed border-border/80 px-3 py-2 text-[10px] leading-relaxed text-zinc-600">
            M4 真实链路：GET /agent/tools → 服务端白名单 + schema 校验 → read-only 工具 trace → dry_run 草案 → 人工审批 → SubmitAction（幂等键 = run id）。
            配置建议只做 dry_run，不会修改运行中的进程。
          </div>
        </div>
      </ScrollArea>
    </Card>
  )
}

function TraceRow({ call, index, maxDuration }: { call: AgentToolCall; index: number; maxDuration: number }) {
  const [open, setOpen] = useState(false)
  const err = Boolean(call.error)
  const widthPct = err ? 100 : Math.max(10, Math.round((call.duration_ms / maxDuration) * 100))

  return (
    <div className={cn('border-b border-border/60 last:border-b-0', index === 0 && 'rounded-t-lg')}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full min-w-0 items-center gap-2 px-3 py-2 text-left transition-colors hover:bg-zinc-900/50"
        aria-expanded={open}
      >
        <ChevronRight className={cn('size-3 shrink-0 text-zinc-600 transition-transform', open && 'rotate-90')} />
        <span className={cn('grid size-3.5 shrink-0 place-items-center rounded-full border', err ? 'border-red-500/40 bg-red-500/10' : 'border-emerald-500/40 bg-emerald-500/10')}>
          {err ? <X className="size-2.5 text-red-400" /> : <Check className="size-2.5 text-emerald-400" />}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <span className="font-mono text-[11px] text-zinc-200">{call.name}</span>
            <span className="min-w-0 truncate font-mono text-[10px] text-zinc-600">{JSON.stringify(call.args ?? {})}</span>
          </div>
          <div className={cn('truncate text-[10px]', err ? 'text-red-300' : 'text-zinc-500')}>{toolSummary(call)}</div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <div className="h-1 w-10 overflow-hidden rounded-full bg-zinc-800">
            <div className={cn('h-full rounded-full', err ? 'bg-red-400/70' : 'bg-sky-400/70')} style={{ width: `${widthPct}%` }} />
          </div>
          <span className="w-9 text-right font-mono text-[10px] text-zinc-400 tabular-nums">{call.duration_ms}ms</span>
        </div>
      </button>

      {open && (
        <div className="mx-3 mb-2 ml-7 rounded-md border border-border/70 bg-black/40 p-2 font-mono text-[10px] leading-relaxed">
          <div className="text-zinc-600">args</div>
          <pre className="overflow-x-auto text-zinc-300">{JSON.stringify(call.args ?? {}, null, 2)}</pre>
          <div className="mt-1.5 text-zinc-600">{err ? 'error' : 'result'}</div>
          <pre className={cn('max-h-40 overflow-auto', err ? 'text-red-300' : 'text-zinc-300')}>
            {err ? call.error : JSON.stringify(call.result, null, 2)}
          </pre>
        </div>
      )}
    </div>
  )
}

function toolSummary(call: AgentToolCall): string {
  if (call.error) return call.error
  const result = call.result as Record<string, unknown> | unknown[] | undefined
  if (call.name === 'get_room_status' && result && !Array.isArray(result)) {
    const r = result as Record<string, unknown>
    return `phase=${String(r.phase ?? '—')} · round=${String(r.round ?? 0)} · seq=#${String(r.latest_seq ?? 0)}`
  }
  if (call.name === 'read_events' && Array.isArray(result)) return `返回 ${result.length} 条事件`
  if (call.name === 'check_metrics' && result && !Array.isArray(result)) {
    const r = result as Record<string, unknown>
    return `runs=${String(r.runs ?? 0)} · tokens=${String(r.total_tokens ?? 0)} · degraded=${String(r.degraded ?? 0)}`
  }
  if (call.name === 'get_room_view' && result && !Array.isArray(result)) {
    const r = result as Record<string, unknown>
    return `viewer=${String(r.viewer_id ?? '—')} · phase=${String(r.phase ?? '—')}`
  }
  return JSON.stringify(result ?? null)?.slice(0, 100) ?? 'ok'
}

function StatTile({ label, value, icon, accent }: { label: string; value: string; icon: ReactNode; accent?: boolean }) {
  return (
    <div
      className={cn(
        'rounded-lg border px-2.5 py-2',
        accent ? 'border-amber-500/30 bg-amber-500/[0.06]' : 'border-border/80 bg-zinc-950/50',
      )}
    >
      <div className="flex items-center justify-between gap-1 text-[10px] tracking-wide text-zinc-500">
        <span>{label}</span>
        {icon}
      </div>
      <div className={cn('mt-1 font-mono text-lg leading-none font-semibold tabular-nums', accent ? 'text-amber-300' : 'text-zinc-100')}>
        {value}
      </div>
    </div>
  )
}
