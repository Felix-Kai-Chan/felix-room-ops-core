import { useEffect, useRef, useState, type ReactNode } from 'react'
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
  X,
} from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ScrollArea } from '@/components/ui/scroll-area'
import { ThroughputChart } from '@/components/throughput-chart'
import type { ConnState, RoomEvent, View } from '@/lib/types'
import { cn, formatClock, sleep } from '@/lib/utils'

type ToolStatus = 'idle' | 'running' | 'success'

interface TraceStep {
  id: string
  tool: string
  args: Record<string, unknown>
  result: Record<string, unknown>
  durationMs: number
  status: ToolStatus
  summary: string
}

interface TraceCtx {
  roomId: string
  phase: string
  round: number
  finished: boolean
  viewerId: string
  cursorSeq: number
  eventCount: number
  missingSeq: number
  conn: ConnState
}

function buildSteps(ctx: TraceCtx, status: ToolStatus): TraceStep[] {
  const after = Math.max(0, ctx.cursorSeq - 20)
  const returned = Math.min(ctx.eventCount, 20)
  return [
    {
      id: 'status',
      tool: 'get_room_status',
      args: { room_id: ctx.roomId },
      result: {
        phase: ctx.phase,
        round: ctx.round,
        latest_seq: ctx.cursorSeq,
        finished: ctx.finished,
        viewer: ctx.viewerId,
      },
      durationMs: 42,
      status,
      summary: `phase=${ctx.phase} · round=${ctx.round} · seq=#${ctx.cursorSeq}`,
    },
    {
      id: 'events',
      tool: 'read_events',
      args: { after_seq: after, limit: 20 },
      result: {
        returned,
        buffered: ctx.eventCount,
        latest_seq: ctx.cursorSeq,
      },
      durationMs: 31,
      status,
      summary: `after=#${after} · 返回 ${returned} 条 / 本地缓存 ${ctx.eventCount} 条`,
    },
    {
      id: 'metrics',
      tool: 'check_metrics',
      args: { window: '5m', source: '/metrics' },
      result: {
        ws_state: ctx.conn,
        seq_lag: ctx.missingSeq,
        events_total: ctx.eventCount,
      },
      durationMs: 68,
      status,
      summary: `ws=${ctx.conn} · seq_lag=${ctx.missingSeq} · events=${ctx.eventCount}`,
    },
  ]
}

interface OpsAgentPanelProps {
  roomId: string
  view: View | null
  events: RoomEvent[]
  cursorSeq: number
  missingSeq: number
  conn: ConnState
}

type ApprovalState = 'pending' | 'executing' | 'approved' | 'rejected'

const APPROVAL_META: Record<ApprovalState, { label: string; badge: 'warning' | 'success' | 'destructive' }> = {
  pending: { label: '待审批', badge: 'warning' },
  executing: { label: '执行中', badge: 'warning' },
  approved: { label: '已批准', badge: 'success' },
  rejected: { label: '已拒绝', badge: 'destructive' },
}

const DIFF_LINES: { kind: 'ctx' | 'del' | 'add'; line?: number; text: string }[] = [
  { kind: 'ctx', text: '# config/runtime.env · dry_run preview' },
  { kind: 'del', line: 1, text: 'RATE_BURST=20' },
  { kind: 'add', line: 1, text: 'RATE_BURST=40' },
  { kind: 'del', line: 2, text: 'PHASE_DURATION=0s' },
  { kind: 'add', line: 2, text: 'PHASE_DURATION=45s' },
]

export function OpsAgentPanel({ roomId, view, events, cursorSeq, missingSeq, conn }: OpsAgentPanelProps) {
  const makeCtx = (): TraceCtx => ({
    roomId,
    phase: view?.phase ?? '—',
    round: view?.round ?? 0,
    finished: view?.finished ?? false,
    viewerId: view?.viewer_id ?? '—',
    cursorSeq,
    eventCount: events.length,
    missingSeq,
    conn,
  })

  const ctxRef = useRef<TraceCtx>(makeCtx())
  ctxRef.current = makeCtx()

  const [steps, setSteps] = useState<TraceStep[]>(() => buildSteps(makeCtx(), 'success'))
  const [running, setRunning] = useState(false)
  const runTokenRef = useRef(0)

  const [approval, setApproval] = useState<ApprovalState>('pending')
  const [decidedAt, setDecidedAt] = useState<number | null>(null)

  useEffect(() => {
    return () => {
      runTokenRef.current++
    }
  }, [])

  // Keep completed trace summaries in sync with the live room context while idle.
  useEffect(() => {
    if (running) return
    setSteps((prev) => {
      const applyStep = prev.find((s) => s.id === 'apply')
      const base = buildSteps(ctxRef.current, 'success')
      return applyStep ? [...base, applyStep] : base
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [roomId, view?.phase, view?.round, view?.finished, cursorSeq, events.length, missingSeq, conn])

  async function runInspection() {
    if (running) return
    const token = ++runTokenRef.current
    setRunning(true)
    setApproval('pending')
    setDecidedAt(null)
    setSteps(buildSteps(ctxRef.current, 'idle'))

    const ids: TraceStep['id'][] = ['status', 'events', 'metrics']
    for (const id of ids) {
      await sleep(260)
      if (token !== runTokenRef.current) return
      setSteps((prev) => prev.map((s) => (s.id === id ? { ...s, status: 'running' } : s)))
      await sleep(380)
      if (token !== runTokenRef.current) return
      const fresh = buildSteps(ctxRef.current, 'success').find((s) => s.id === id)
      if (fresh) setSteps((prev) => prev.map((s) => (s.id === id ? fresh : s)))
    }
    if (token === runTokenRef.current) {
      setRunning(false)
      toast.success('巡检完成（演示）', {
        description: 'get_room_status → read_events → check_metrics',
      })
    }
  }

  async function handleApprove() {
    if (approval !== 'pending') return
    setApproval('executing')
    await sleep(650)
    setApproval('approved')
    setDecidedAt(Date.now())
    setSteps((prev) => [
      ...prev.filter((s) => s.id !== 'apply'),
      {
        id: 'apply',
        tool: 'apply_dry_run',
        args: { file: 'config/runtime.env', approved: true },
        result: { ok: true, mode: 'dry_run', applied: ['RATE_BURST=40', 'PHASE_DURATION=45s'] },
        durationMs: 18,
        status: 'success',
        summary: 'dry_run 已模拟应用（演示）',
      },
    ])
    toast.success('已批准并执行（演示）', {
      description: 'RATE_BURST 20→40 · PHASE_DURATION 0s→45s',
    })
  }

  function handleReject() {
    if (approval !== 'pending') return
    setApproval('rejected')
    setDecidedAt(Date.now())
    toast('已拒绝草案（演示）', { description: '未对运行时配置做任何变更' })
  }

  function handleReset() {
    if (approval === 'executing') return
    setApproval('pending')
    setDecidedAt(null)
    setSteps((prev) => prev.filter((s) => s.id !== 'apply'))
  }

  const finishedSteps = steps.filter((s) => s.status === 'success')
  const totalMs = finishedSteps.reduce((sum, s) => sum + (s.id === 'apply' ? 18 : s.durationMs), 0)
  const maxDuration = 68

  return (
    <Card className="flex min-h-[640px] min-w-0 flex-col gap-0 overflow-hidden xl:min-h-0 xl:h-full">
      <div className="flex items-center justify-between gap-2 border-b border-border/70 px-4 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <div className="grid size-8 shrink-0 place-items-center rounded-md border border-border bg-zinc-900">
            <Bot className="size-4 text-zinc-300" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2 text-sm font-medium">
              Ops Agent
              <Badge variant="warning" className="h-4 px-1.5 font-mono text-[9px] tracking-wider">
                M4 PREVIEW
              </Badge>
            </div>
            <div className="truncate text-[11px] text-muted-foreground">旁路只读工具链 → dry_run 草案 → 人工审批</div>
          </div>
        </div>
        <Button size="xs" variant="outline" onClick={runInspection} disabled={running}>
          {running ? <LoaderCircle className="animate-spin" /> : <Play />}
          {running ? '巡检中…' : '运行巡检'}
        </Button>
      </div>

      <ScrollArea className="min-h-0 min-w-0 flex-1">
        <div className="flex min-w-0 flex-col gap-5 p-4">
          {/* Tool trace */}
          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <ListTree className="size-3.5 text-zinc-500" />
                工具调用链
              </h3>
              <span className="font-mono text-[10px] text-zinc-500">
                {finishedSteps.length}/{steps.length} tools · {totalMs}ms
                <span className="text-zinc-700"> · 演示耗时</span>
              </span>
            </div>
            <div className="overflow-hidden rounded-lg border border-border/80 bg-zinc-950/50">
              {steps.map((step, idx) => (
                <TraceRow key={step.id} step={step} index={idx} maxDuration={maxDuration} />
              ))}
            </div>
          </section>

          {/* Metrics */}
          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <Activity className="size-3.5 text-zinc-500" />
                指标快照
              </h3>
              <span className="font-mono text-[10px] text-zinc-600">事件到达 / 5s · 实时</span>
            </div>
            <div className="grid grid-cols-3 gap-2">
              <StatTile label="SEQ 游标" value={`#${cursorSeq}`} icon={<Hash className="size-3 text-zinc-500" />} />
              <StatTile
                label="已缓存事件"
                value={String(events.length)}
                icon={<ListTree className="size-3 text-zinc-500" />}
              />
              <StatTile
                label="待补发"
                value={String(missingSeq)}
                icon={<Radio className={cn('size-3', missingSeq > 0 ? 'text-amber-400' : 'text-zinc-500')} />}
                accent={missingSeq > 0}
              />
            </div>
            <div className="mt-2 h-[86px] rounded-lg border border-border/80 bg-zinc-950/50 px-1.5 pt-1.5">
              <ThroughputChart events={events} />
            </div>
          </section>

          {/* Approval */}
          <section className="min-w-0">
            <div className="mb-2 flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                <GitPullRequest className="size-3.5 text-zinc-500" />
                人工审批
              </h3>
              <span className="font-mono text-[10px] text-zinc-600">human-in-the-loop</span>
            </div>

            <div
              className={cn(
                'overflow-hidden rounded-lg border bg-zinc-950/50',
                approval === 'pending' && 'border-amber-500/30',
                approval === 'executing' && 'border-amber-500/40',
                approval === 'approved' && 'border-emerald-500/30',
                approval === 'rejected' && 'border-red-500/30',
              )}
            >
              <div className="flex items-start justify-between gap-3 border-b border-border/70 px-3 py-2.5">
                <div className="flex min-w-0 items-start gap-2.5">
                  <div
                    className={cn(
                      'mt-0.5 grid size-7 shrink-0 place-items-center rounded-md border',
                      approval === 'approved'
                        ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                        : approval === 'rejected'
                          ? 'border-red-500/30 bg-red-500/10 text-red-300'
                          : 'border-amber-500/30 bg-amber-500/10 text-amber-300',
                    )}
                  >
                    <GitPullRequest className="size-3.5" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-xs font-medium text-zinc-100">调整接待限流与阶段时长</div>
                    <div className="mt-0.5 text-[11px] leading-relaxed text-zinc-500">
                      Agent 建议：放宽突发限流以吸收排队，并启用阶段超时推进，避免玩家长时间停在无响应状态。
                    </div>
                  </div>
                </div>
                <div className="flex shrink-0 flex-col items-end gap-1">
                  <Badge variant={APPROVAL_META[approval].badge}>{APPROVAL_META[approval].label}</Badge>
                  <Badge variant="outline" className="font-mono text-[9px] text-zinc-500">
                    dry_run
                  </Badge>
                </div>
              </div>

              <div className="border-b border-border/70 px-3 py-2">
                <div className="mb-1.5 flex items-center gap-1.5 font-mono text-[10px] text-zinc-500">
                  <FileText className="size-3" />
                  config/runtime.env
                  <span className="text-zinc-700">· 2 处变更</span>
                </div>
                <div className="overflow-hidden rounded-md border border-border/70">
                  {DIFF_LINES.map((line, idx) => (
                    <div
                      key={idx}
                      className={cn(
                        'flex items-start gap-2 px-2 py-0.5 font-mono text-[11px] leading-relaxed',
                        line.kind === 'del' && 'bg-red-500/[0.08] text-red-300',
                        line.kind === 'add' && 'bg-emerald-500/[0.08] text-emerald-300',
                        line.kind === 'ctx' && 'text-zinc-500',
                      )}
                    >
                      <span className="w-4 shrink-0 text-right text-zinc-600 select-none tabular-nums">
                        {line.line ?? ''}
                      </span>
                      <span className="w-3 shrink-0 select-none text-zinc-500">
                        {line.kind === 'del' ? '-' : line.kind === 'add' ? '+' : ''}
                      </span>
                      <span className="min-w-0 whitespace-pre-wrap break-all">{line.text}</span>
                    </div>
                  ))}
                </div>
              </div>

              {(approval === 'pending' || approval === 'executing') && (
                <div className="flex flex-wrap items-center gap-2 px-3 py-3">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={handleReject}
                    disabled={approval === 'executing'}
                    className="border-red-500/30 text-red-300 hover:bg-red-500/10 hover:text-red-200"
                  >
                    <X />
                    Reject
                  </Button>
                  <Button
                    size="sm"
                    onClick={handleApprove}
                    disabled={approval === 'executing'}
                    className="bg-emerald-500 text-zinc-950 hover:bg-emerald-400"
                  >
                    {approval === 'executing' ? <LoaderCircle className="animate-spin" /> : <Check />}
                    {approval === 'executing' ? '执行中…' : 'Approve & Execute'}
                  </Button>
                  <span className="ml-auto font-mono text-[10px] text-zinc-600">dry_run · 无真实副作用</span>
                </div>
              )}

              {(approval === 'approved' || approval === 'rejected') && (
                <div className="flex flex-wrap items-center gap-2 px-3 py-3">
                  <span
                    className={cn(
                      'text-[11px]',
                      approval === 'approved' ? 'text-emerald-300' : 'text-red-300',
                    )}
                  >
                    {approval === 'approved'
                      ? '已批准 · dry_run 已模拟应用'
                      : '已拒绝 · 未执行任何变更'}
                  </span>
                  {decidedAt && <span className="font-mono text-[10px] text-zinc-600">{formatClock(decidedAt)}</span>}
                  <Button size="xs" variant="ghost" className="ml-auto" onClick={handleReset}>
                    <RotateCcw />
                    重置演示
                  </Button>
                </div>
              )}
            </div>
          </section>

          <div className="rounded-lg border border-dashed border-border/80 px-3 py-2 text-[10px] leading-relaxed text-zinc-600">
            演示数据：Agent 工具链、耗时与审批动作均为前端演示；事件数量、seq 缺口与 WS 状态来自真实网关。
            M4 接入 Agent 旁路层后，将替换为真实工具调用与审批 API。
          </div>
        </div>
      </ScrollArea>
    </Card>
  )
}

function TraceRow({ step, index, maxDuration }: { step: TraceStep; index: number; maxDuration: number }) {
  const [open, setOpen] = useState(false)
  const widthPct = step.status === 'success' ? Math.max(14, Math.round((step.durationMs / maxDuration) * 100)) : 0

  return (
    <div className={cn('border-b border-border/60 last:border-b-0', index === 0 && 'rounded-t-lg')}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full min-w-0 items-center gap-2 px-3 py-2 text-left transition-colors hover:bg-zinc-900/50"
        aria-expanded={open}
      >
        <ChevronRight
          className={cn('size-3 shrink-0 text-zinc-600 transition-transform', open && 'rotate-90')}
        />
        {step.status === 'running' ? (
          <LoaderCircle className="size-3.5 shrink-0 animate-spin text-amber-400" />
        ) : step.status === 'success' ? (
          <span className="grid size-3.5 shrink-0 place-items-center rounded-full border border-emerald-500/40 bg-emerald-500/10">
            <Check className="size-2.5 text-emerald-400" />
          </span>
        ) : (
          <span className="size-3.5 shrink-0 rounded-full border border-zinc-700" />
        )}

        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <span className="font-mono text-[11px] text-zinc-200">{step.tool}</span>
            <span className="min-w-0 truncate font-mono text-[10px] text-zinc-600">
              {JSON.stringify(step.args)}
            </span>
          </div>
          <div className={cn('truncate text-[10px]', step.status === 'idle' ? 'text-zinc-600' : 'text-zinc-500')}>
            {step.summary}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <div className="h-1 w-10 overflow-hidden rounded-full bg-zinc-800">
            <div
              className={cn('h-full rounded-full', step.status === 'success' ? 'bg-sky-400/70' : 'bg-amber-400/70')}
              style={{ width: `${widthPct}%` }}
            />
          </div>
          <span className="w-9 text-right font-mono text-[10px] text-zinc-400 tabular-nums">
            {step.status === 'success' ? `${step.durationMs}ms` : step.status === 'running' ? '…' : '—'}
          </span>
        </div>
      </button>

      {open && (
        <div className="mx-3 mb-2 ml-7 rounded-md border border-border/70 bg-black/40 p-2 font-mono text-[10px] leading-relaxed">
          <div className="text-zinc-600">args</div>
          <pre className="overflow-x-auto text-zinc-300">{JSON.stringify(step.args, null, 2)}</pre>
          {step.status === 'success' && (
            <>
              <div className="mt-1.5 text-zinc-600">result</div>
              <pre className="overflow-x-auto text-zinc-300">{JSON.stringify(step.result, null, 2)}</pre>
            </>
          )}
        </div>
      )}
    </div>
  )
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
