import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Activity, AlertTriangle, ArrowUpRight, Bot, Clock3, DoorOpen, LoaderCircle, Plus, Radio, RefreshCw, ShieldAlert, Users, Wifi } from 'lucide-react'
import { Area, CartesianGrid, ComposedChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { SourceBadge } from '@/components/ops/SourceBadge'
import * as api from '@/lib/api'
import type { HealthState } from '@/hooks/use-ops-console'
import type { AgentRun, AgentStats, RoomInfo } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

interface OverviewProps {
  rooms: RoomInfo[]
  stats: AgentStats | null
  health: HealthState
  pendingRuns: AgentRun[]
  runs: AgentRun[]
  onOpenApprovals: () => void
  onOpenRuns: () => void
  onOpenRoom: (roomId: string) => void
  onCreateDemoRoom?: () => void | Promise<void>
  onRefreshRooms?: () => void | Promise<void>
}

type RangeKey = '5m' | '15m' | '1h'
type RefreshKey = '2s' | '5s' | 'paused'

interface MetricsSnapshot {
  ws: number
  http: number
  actions: number
  actionsErr: number
  runs: number
  failed: number
  degraded: number
}

interface Sample {
  t: number
  time: string
  throughput: number
  ws: number
}

interface TailItem {
  id: string
  kind: 'room' | 'run'
  title: string
  detail: string
  ts: number
  tone: 'info' | 'success' | 'warn' | 'error'
}

const RANGE_MS: Record<RangeKey, number> = {
  '5m': 5 * 60_000,
  '15m': 15 * 60_000,
  '1h': 60 * 60_000,
}

const OWNER_COLORS = ['#38bdf8', '#a78bfa', '#34d399', '#fbbf24', '#fb7185', '#22d3ee', '#f472b6']

function ownerColor(owner?: string) {
  if (!owner) return '#64748b'
  let hash = 0
  for (let i = 0; i < owner.length; i += 1) hash = (hash * 31 + owner.charCodeAt(i)) >>> 0
  return OWNER_COLORS[hash % OWNER_COLORS.length]
}

function parseMetrics(text: string): MetricsSnapshot {
  const out: MetricsSnapshot = { ws: 0, http: 0, actions: 0, actionsErr: 0, runs: 0, failed: 0, degraded: 0 }
  for (const raw of text.split('\n')) {
    const line = raw.trim()
    if (!line || line.startsWith('#')) continue
    const [head, valueText] = line.split(/\s+/)
    const value = Number(valueText)
    if (!head || !Number.isFinite(value)) continue
    if (head === 'felix_ws_connections') out.ws = value
    else if (head.startsWith('felix_http_requests_total')) out.http += value
    else if (head.startsWith('felix_room_actions_total')) {
      out.actions += value
      if (head.includes('result="error"')) out.actionsErr += value
    } else if (head === 'felix_agent_runs_total') out.runs = value
    else if (head === 'felix_agent_runs_failed_total') out.failed = value
    else if (head === 'felix_agent_degraded_total') out.degraded = value
  }
  return out
}

function staleRooms(rooms: RoomInfo[], now: number): RoomInfo[] {
  return rooms.filter((room) => !room.finished && now - new Date(room.updated_at).getTime() > 90_000)
}

export function OverviewView({ rooms, stats, health, pendingRuns, runs, onOpenApprovals, onOpenRuns, onOpenRoom, onCreateDemoRoom, onRefreshRooms }: OverviewProps) {
  const { tr } = useI18n()
  const [creatingDemo, setCreatingDemo] = useState(false)
  const [refreshingRooms, setRefreshingRooms] = useState(false)
  const [range, setRange] = useState<RangeKey>('5m')
  const [refresh, setRefresh] = useState<RefreshKey>('2s')
  const [samples, setSamples] = useState<Sample[]>([])
  const [metrics, setMetrics] = useState<MetricsSnapshot | null>(null)
  const [lastSync, setLastSync] = useState<number | null>(null)
  const [liveError, setLiveError] = useState<string | null>(null)
  const prevMetricsRef = useRef<{ t: number; actions: number; seq: number } | null>(null)
  const roomsRef = useRef(rooms)
  roomsRef.current = rooms

  const sample = useCallback(async () => {
    try {
      const text = await api.readMetrics()
      const next = parseMetrics(text)
      const now = Date.now()
      const seqSum = roomsRef.current.reduce((sum, room) => sum + room.latest_seq, 0)
      const prev = prevMetricsRef.current
      let throughput = 0
      if (prev) {
        const dt = Math.max(0.5, (now - prev.t) / 1000)
        throughput = Math.max(0, ((next.actions - prev.actions) + (seqSum - prev.seq)) / dt)
      }
      prevMetricsRef.current = { t: now, actions: next.actions, seq: seqSum }
      setMetrics(next)
      setLastSync(now)
      setLiveError(null)
      setSamples((current) => [
        ...current,
        { t: now, time: formatClock(now), throughput: Number(throughput.toFixed(2)), ws: next.ws },
      ].slice(-1800))
    } catch (err) {
      setLiveError(api.describeApiError(err))
    }
  }, [])

  useEffect(() => {
    if (refresh === 'paused') return
    void sample()
    const timer = window.setInterval(() => void sample(), refresh === '2s' ? 2000 : 5000)
    return () => window.clearInterval(timer)
  }, [refresh, sample])

  const visibleSamples = useMemo(() => {
    const anchor = samples.at(-1)?.t ?? Date.now()
    return samples.filter((item) => item.t >= anchor - RANGE_MS[range])
  }, [range, samples])

  const [ownerAlerts, setOwnerAlerts] = useState<Record<string, boolean>>({})
  const [seqAlerts, setSeqAlerts] = useState<Record<string, boolean>>({})
  const prevOwnersRef = useRef<Record<string, string>>({})
  const prevSeqsRef = useRef<Record<string, number>>({})
  const alertTimersRef = useRef<Record<string, number>>({})

  useEffect(() => {
    const prev = prevOwnersRef.current
    const next: Record<string, string> = {}
    const changed: string[] = []
    for (const room of rooms) {
      const owner = room.owner ?? 'unknown'
      next[room.room_id] = owner
      if (prev[room.room_id] && prev[room.room_id] !== owner) changed.push(room.room_id)
    }
    prevOwnersRef.current = next
    if (!changed.length) return
    setOwnerAlerts((current) => {
      const following = { ...current }
      for (const id of changed) following[id] = true
      return following
    })
    for (const id of changed) void flashAlert(`owner-${id}`, id, setOwnerAlerts)
  }, [rooms])

  useEffect(() => {
    const prev = prevSeqsRef.current
    const next: Record<string, number> = {}
    const changed: string[] = []
    for (const room of rooms) {
      next[room.room_id] = room.latest_seq
      const prior = prev[room.room_id]
      if (prior !== undefined && room.latest_seq < prior) changed.push(room.room_id)
    }
    prevSeqsRef.current = next
    if (!changed.length) return
    setSeqAlerts((current) => {
      const following = { ...current }
      for (const id of changed) following[id] = true
      return following
    })
    for (const id of changed) void flashAlert(`seq-${id}`, id, setSeqAlerts)
  }, [rooms])

  const flashAlert = useCallback((key: string, id: string, setter: (fn: (current: Record<string, boolean>) => Record<string, boolean>) => void) => {
    const existing = alertTimersRef.current[key]
    if (existing) window.clearTimeout(existing)
    alertTimersRef.current[key] = window.setTimeout(() => {
      setter((current) => ({ ...current, [id]: false }))
    }, 8000)
  }, [])

  const [tail, setTail] = useState<TailItem[]>([])
  const tailSeqRef = useRef(0)
  const seenRunsRef = useRef<Map<string, string>>(new Map())
  const seenRoomsRef = useRef<Map<string, number>>(new Map())

  useEffect(() => {
    const added: TailItem[] = []
    for (const room of rooms) {
      const previous = seenRoomsRef.current.get(room.room_id)
      if (previous === undefined) {
        seenRoomsRef.current.set(room.room_id, room.latest_seq)
        added.push({
          id: `tail-${tailSeqRef.current++}`,
          kind: 'room',
          title: `seq #${room.latest_seq} · ${room.rule_set}`,
          detail: room.room_id,
          ts: Date.now(),
          tone: room.finished ? 'info' : 'success',
        })
      } else if (previous !== room.latest_seq) {
        seenRoomsRef.current.set(room.room_id, room.latest_seq)
        added.push({
          id: `tail-${tailSeqRef.current++}`,
          kind: 'room',
          title: `seq #${room.latest_seq} · ${room.rule_set} · ${room.phase}`,
          detail: room.room_id,
          ts: Date.now(),
          tone: room.finished ? 'info' : 'success',
        })
      }
    }
    for (const run of runs) {
      const previous = seenRunsRef.current.get(run.id)
      const tone: TailItem['tone'] = run.status === 'failed' ? 'error' : run.status === 'executed' ? 'success' : run.status === 'rejected' ? 'warn' : 'info'
      if (previous === undefined) {
        seenRunsRef.current.set(run.id, run.status)
        added.push({
          id: `tail-${tailSeqRef.current++}`,
          kind: 'run',
          title: `${run.scenario} · ${run.degraded ? 'RULE FALLBACK' : 'LIVE LLM'} · ${run.status}`,
          detail: run.id,
          ts: new Date(run.created_at).getTime() || Date.now(),
          tone,
        })
      } else if (previous !== run.status) {
        seenRunsRef.current.set(run.id, run.status)
        added.push({
          id: `tail-${tailSeqRef.current++}`,
          kind: 'run',
          title: `${run.scenario} · ${run.status}`,
          detail: run.id,
          ts: Date.now(),
          tone,
        })
      }
    }
    if (!added.length) return
    setTail((current) => [...added.reverse(), ...current].slice(0, 20))
  }, [rooms, runs])

  const now = lastSync ?? Date.now()
  const active = rooms.filter((room) => !room.finished)
  const alive = rooms.reduce((sum, room) => sum + room.players.filter((player) => player.alive).length, 0)
  const totalSeats = rooms.reduce((sum, room) => sum + room.players.length, 0)
  const stale = staleRooms(rooms, now)
  const staleIds = new Set(stale.map((room) => room.room_id))

  const totalRuns = stats?.runs ?? 0
  const failedRuns = stats?.failed ?? 0
  const fallbackRuns = stats?.degraded ?? 0
  const liveRuns = Math.max(0, totalRuns - failedRuns - fallbackRuns)
  const pct = (value: number) => (totalRuns > 0 ? Math.round((value / totalRuns) * 100) : 0)

  const latestThroughput = visibleSamples.at(-1)?.throughput ?? 0
  const liveState = health.ok && refresh !== 'paused' && !liveError
  const alerts = [
    ...(!health.ok ? [{ tone: 'critical' as const, text: tr('Gateway healthz unreachable', 'Gateway healthz 不可达') }] : []),
    ...(pendingRuns.length ? [{ tone: 'warning' as const, text: tr(`${pendingRuns.length} drafts awaiting approval`, `${pendingRuns.length} 个 Draft 等待审批`) }] : []),
    ...(stale.length ? [{ tone: 'warning' as const, text: tr(`${stale.length} rooms heartbeat > 90s`, `${stale.length} 个房间心跳超过 90 秒`) }] : []),
    ...(failedRuns > 0 ? [{ tone: 'critical' as const, text: tr(`${failedRuns} Agent Runs failed`, `${failedRuns} 次 Agent Run 失败`) }] : []),
    ...(fallbackRuns > 0 ? [{ tone: 'info' as const, text: tr(`${fallbackRuns} Runs used RULE FALLBACK`, `${fallbackRuns} 次 Run 走了 RULE FALLBACK`) }] : []),
  ]

  const kpis = [
    { label: tr('Active rooms', '活跃房间'), value: active.length, detail: tr(`${rooms.length} total · ${totalSeats} seats`, `共 ${rooms.length} 间 · ${totalSeats} 座`), icon: <DoorOpen className="size-3" /> },
    { label: tr('WS connections', 'WS 连接'), value: metrics?.ws ?? 0, detail: '', icon: <Wifi className="size-3" /> },
    { label: tr('Events / sec', '事件/秒'), value: latestThroughput.toFixed(1), detail: '', icon: <Activity className="size-3" /> },
    { label: tr('Alive players', '存活玩家'), value: alive, detail: tr(`${totalSeats - alive} eliminated`, `已出局 ${totalSeats - alive} 人`), icon: <Users className="size-3" /> },
    { label: tr('Pending drafts', '待审批草案'), value: pendingRuns.length, detail: '', icon: <ShieldAlert className="size-3" /> },
    { label: tr('Agent runs', 'Agent 运行'), value: totalRuns, detail: tr(`${stats?.executed ?? 0} executed · ${failedRuns} failed`, `执行 ${stats?.executed ?? 0} · 失败 ${failedRuns}`), icon: <Bot className="size-3" /> },
  ]

  const handleCreateDemoRoom = async () => {
    if (!onCreateDemoRoom || creatingDemo) return
    setCreatingDemo(true)
    try {
      await onCreateDemoRoom()
    } finally {
      setCreatingDemo(false)
    }
  }

  const handleRefreshRooms = async () => {
    if (!onRefreshRooms || refreshingRooms) return
    setRefreshingRooms(true)
    try {
      await onRefreshRooms()
      await sample()
    } finally {
      setRefreshingRooms(false)
    }
  }

  const emptyActions = (
    <div className="flex flex-wrap items-center justify-center gap-2">
      <Button size="xs" onClick={() => void handleCreateDemoRoom()} disabled={!onCreateDemoRoom || creatingDemo}>
        {creatingDemo ? <LoaderCircle className="animate-spin" /> : <Plus />}
        {tr('One-click demo room', '一键创建演示房')}
      </Button>
      <Button size="xs" variant="outline" onClick={() => void handleRefreshRooms()} disabled={!onRefreshRooms || refreshingRooms}>
        <RefreshCw className={refreshingRooms ? 'animate-spin' : ''} />
        {tr('Refresh', '重新拉取')}
      </Button>
    </div>
  )

  return (
    <div className="-m-3 flex min-h-full flex-col gap-2 bg-[#0B0E14] p-2.5 font-mono text-slate-300 sm:-m-4 sm:p-3">
      <div className="flex flex-nowrap items-center justify-between gap-3 overflow-x-auto whitespace-nowrap border border-[#1F2937] bg-[#11161D] px-3 py-1.5">
        <div className="flex shrink-0 items-center gap-2">
          <h1 className="text-sm font-semibold tracking-tight text-slate-100">{tr('Overview', '总览')}</h1>
          <SourceBadge source={metrics ? 'live' : 'mock'} />
          <div className={cn(
            'inline-flex h-6 items-center gap-1.5 rounded border px-1.5 text-[9px] tracking-wider',
            liveState ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300' : 'border-amber-500/30 bg-amber-500/10 text-amber-300',
          )}>
            <span className="relative flex size-1.5">
              {liveState && <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-70" />}
              <span className={cn('relative inline-flex size-1.5 rounded-full', liveState ? 'bg-emerald-400' : 'bg-amber-400')} />
            </span>
            {refresh === 'paused' ? 'PAUSED' : liveState ? 'LIVE' : 'OFFLINE'}
          </div>
          <span className="hidden text-[9px] text-slate-600 2xl:inline">{tr('Realtime control-plane telemetry', '控制面实时监控大屏')}</span>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <div className="flex items-center gap-0.5">
            <span className="mr-1 text-[9px] uppercase tracking-[.14em] text-slate-600">{tr('Range', '时间')}</span>
            {(['5m', '15m', '1h'] as RangeKey[]).map((item) => (
              <button
                key={item}
                type="button"
                onClick={() => setRange(item)}
                className={cn(
                  'h-6 rounded border px-1.5 text-[9px] transition-colors',
                  range === item ? 'border-sky-500/50 bg-sky-500/15 text-sky-300' : 'border-[#1F2937] bg-[#0B0E14] text-slate-500 hover:text-slate-200',
                )}
              >
                {item}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-0.5">
            <span className="mr-1 text-[9px] uppercase tracking-[.14em] text-slate-600">{tr('Refresh', '刷新')}</span>
            {([
              ['2s', 'Live 2s'],
              ['5s', 'Live 5s'],
              ['paused', 'Paused'],
            ] as [RefreshKey, string][]).map(([item, label]) => (
              <button
                key={item}
                type="button"
                onClick={() => setRefresh(item)}
                className={cn(
                  'h-6 rounded border px-1.5 text-[9px] transition-colors',
                  refresh === item ? 'border-violet-500/50 bg-violet-500/15 text-violet-300' : 'border-[#1F2937] bg-[#0B0E14] text-slate-500 hover:text-slate-200',
                )}
              >
                {tr(label, item === 'paused' ? '暂停' : label)}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-1 text-[9px] text-slate-500">
            <Clock3 className="size-3" />
            {lastSync ? formatClock(lastSync) : '—'}
          </div>
        </div>
      </div>
      {liveError && (
        <div className="flex items-center gap-2 rounded border border-red-500/30 bg-red-500/10 px-3 py-2 text-[10px] text-red-300">
          <AlertTriangle className="size-3.5" /> {tr('Metrics scrape failed', '指标抓取失败')}: {liveError}
        </div>
      )}

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
        {kpis.map((kpi) => (
          <div key={kpi.label} className="min-h-[70px] rounded border border-[#1F2937] bg-[#11161D] px-2.5 py-2">
            <div className="flex items-center justify-between gap-2 text-[9px] uppercase tracking-[.12em] text-slate-500">
              <span className="truncate">{kpi.label}</span>
              <span className="shrink-0 text-slate-600">{kpi.icon}</span>
            </div>
            <div className="mt-1.5 text-3xl font-semibold leading-none tracking-tight text-slate-50 tabular-nums">{kpi.value}</div>
            {kpi.detail && <div className="mt-1.5 truncate text-[9px] text-slate-600">{kpi.detail}</div>}
          </div>
        ))}
      </div>

      <div className="grid gap-2 lg:grid-cols-[minmax(0,1.65fr)_minmax(280px,.85fr)]">
        <section className="rounded border border-[#1F2937] bg-[#11161D]">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#1F2937] px-3 py-2">
            <div>
              <div className="flex items-center gap-2 text-[11px] text-slate-200"><Activity className="size-3.5 text-sky-400" /> {tr('Realtime throughput', '实时吞吐')}</div>
              <div className="mt-0.5 text-[10px] text-slate-500">{tr('Room events/sec and active WebSocket connections from /metrics', '来自 /metrics 的房间事件/秒与 WS 活跃连接数')}</div>
            </div>
            <div className="flex items-center gap-3 text-[10px] text-slate-500">
              <span className="flex items-center gap-1"><span className="size-1.5 rounded-full bg-sky-400" /> {tr('events/sec', '事件/秒')}</span>
              <span className="flex items-center gap-1"><span className="size-1.5 rounded-full bg-violet-400" /> WS</span>
            </div>
          </div>
          <div className="h-[186px] px-1 pb-1 pt-2">
            {visibleSamples.length === 0 ? (
              <div className="flex h-full items-center justify-center text-xs text-slate-500">{tr('Waiting for metrics…', '等待指标采样…')}</div>
            ) : (
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={visibleSamples} margin={{ top: 6, right: 8, left: -16, bottom: 0 }}>
                  <defs>
                    <linearGradient id="opsThroughputFill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#38bdf8" stopOpacity={0.32} />
                      <stop offset="100%" stopColor="#38bdf8" stopOpacity={0.02} />
                    </linearGradient>
                    <linearGradient id="opsWsFill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#a78bfa" stopOpacity={0.26} />
                      <stop offset="100%" stopColor="#a78bfa" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid stroke="#1F2937" strokeDasharray="3 3" vertical={false} />
                  <XAxis dataKey="time" tick={{ fill: '#64748b', fontSize: 9, fontFamily: 'var(--font-mono)' }} tickLine={false} axisLine={{ stroke: '#1F2937' }} minTickGap={36} />
                  <YAxis yAxisId="left" tick={{ fill: '#64748b', fontSize: 9, fontFamily: 'var(--font-mono)' }} tickLine={false} axisLine={false} width={36} />
                  <YAxis yAxisId="right" orientation="right" allowDecimals={false} tick={{ fill: '#64748b', fontSize: 9, fontFamily: 'var(--font-mono)' }} tickLine={false} axisLine={false} width={30} />
                  <Tooltip
                    contentStyle={{ background: '#0B0E14', border: '1px solid #1F2937', borderRadius: 4, fontFamily: 'var(--font-mono)', fontSize: 10 }}
                    labelStyle={{ color: '#94a3b8' }}
                    itemStyle={{ color: '#e2e8f0' }}
                  />
                  <Area yAxisId="left" type="monotone" dataKey="throughput" name={tr('events/sec', '事件/秒')} stroke="#38bdf8" strokeWidth={1.5} fill="url(#opsThroughputFill)" isAnimationActive={false} dot={false} />
                  <Area yAxisId="right" type="monotone" dataKey="ws" name={tr('WS connections', 'WS 连接')} stroke="#a78bfa" strokeWidth={1.5} fill="url(#opsWsFill)" isAnimationActive={false} dot={false} />
                </ComposedChart>
              </ResponsiveContainer>
            )}
          </div>
        </section>

        <section className="rounded border border-[#1F2937] bg-[#11161D]">
          <div className="flex items-center justify-between border-b border-[#1F2937] px-3 py-2">
            <div className="flex items-center gap-2 text-[11px] text-slate-200"><Bot className="size-3.5 text-violet-400" /> {tr('Agent source distribution', 'Agent 来源分布')}</div>
            <SourceBadge source={stats ? 'live' : 'mock'} />
          </div>
          <div className="flex flex-col gap-2.5 p-3">
            <div>
              <div className="mb-1.5 flex items-center justify-between text-[9px] text-slate-500">
                <span>{tr('Total runs', '总运行数')}</span>
                <span className="text-slate-200">{totalRuns}</span>
              </div>
              <div className="flex h-2.5 w-full overflow-hidden rounded-sm border border-[#1F2937] bg-[#0B0E14]">
                <div className="bg-sky-400/80 transition-all duration-500" style={{ width: `${pct(liveRuns)}%` }} />
                <div className="bg-amber-400/80 transition-all duration-500" style={{ width: `${pct(fallbackRuns)}%` }} />
                <div className="bg-red-400/80 transition-all duration-500" style={{ width: `${pct(failedRuns)}%` }} />
              </div>
            </div>
            {[
              { label: 'LIVE LLM', count: liveRuns, color: 'bg-sky-400' },
              { label: 'RULE FALLBACK', count: fallbackRuns, color: 'bg-amber-400' },
              { label: 'FAILED', count: failedRuns, color: 'bg-red-400' },
            ].map((item) => (
              <div key={item.label} className="flex items-center gap-2 text-[9px]">
                <span className={cn('size-2 rounded-full', item.color)} />
                <span className="flex-1 text-slate-400">{item.label}</span>
                <span className="text-slate-200">{item.count}</span>
                <span className="w-10 text-right text-slate-500">{pct(item.count)}%</span>
              </div>
            ))}
            <div className="mt-auto grid grid-cols-2 gap-1.5 border-t border-[#1F2937] pt-2 text-[9px]">
              <div>
                <div className="text-slate-600">{tr('Token', 'Token')}</div>
                <div className="mt-0.5 text-slate-200">{(stats?.total_tokens ?? 0).toLocaleString()}</div>
              </div>
              <div>
                <div className="text-slate-600">{tr('Cost', '成本')}</div>
                <div className="mt-0.5 text-slate-200">${(stats?.cost_usd ?? 0).toFixed(4)}</div>
              </div>
              <div>
                <div className="text-slate-600">{tr('Tool errors', '工具错误')}</div>
                <div className="mt-0.5 text-slate-200">{stats?.tool_errors ?? 0}</div>
              </div>
              <div>
                <div className="text-slate-600">{tr('LLM attempts', 'LLM 尝试')}</div>
                <div className="mt-0.5 text-slate-200">{stats?.llm_attempts ?? 0}</div>
              </div>
            </div>
          </div>
        </section>
      </div>

      <div className="grid gap-2 lg:grid-cols-[minmax(0,1.65fr)_minmax(280px,.85fr)]">
        <section className="rounded border border-[#1F2937] bg-[#11161D]">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#1F2937] px-3 py-2">
            <div>
              <div className="flex items-center gap-2 text-[11px] text-slate-200"><Radio className="size-3.5 text-emerald-400" /> {tr('Room & node matrix', '房间与节点矩阵')}</div>
              <div className="mt-0.5 text-[9px] text-slate-500">{tr('Owner dot · seq cursor · red pulse on owner switch · amber pulse on seq anomaly', 'owner 颜色点 · seq 游标 · owner 切换红色脉冲 · seq 异常琥珀色脉冲')}</div>
            </div>
            <span className="text-[9px] text-slate-500">{rooms.length} {tr('rooms', '个房间')} · {stale.length} {tr('stale', '停滞')}</span>
          </div>
          <div className="grid max-h-[176px] grid-cols-[repeat(auto-fill,minmax(104px,1fr))] gap-1.5 overflow-y-auto p-2">
            {rooms.map((room) => {
              const ownerAlert = ownerAlerts[room.room_id]
              const seqAlert = seqAlerts[room.room_id] || staleIds.has(room.room_id)
              return (
                <button
                  key={room.room_id}
                  type="button"
                  onClick={() => onOpenRoom(room.room_id)}
                  title={`${room.room_id} · owner ${room.owner ?? '—'} · seq ${room.latest_seq}`}
                  className={cn(
                    'group min-h-[74px] rounded border border-[#1F2937] bg-[#0B0E14] p-2 text-left transition-colors hover:border-slate-600 hover:bg-[#0e131a]',
                    ownerAlert && 'ops-pulse-red',
                    !ownerAlert && seqAlert && 'ops-pulse-amber',
                  )}
                >
                  <div className="flex items-center justify-between gap-1">
                    <span className="truncate text-[9px] text-slate-300">{room.rule_set}</span>
                    <Badge variant={room.finished ? 'muted' : 'success'} className="h-4 px-1 text-[8px]">{room.finished ? tr('closed', '已结束') : tr('live', '进行中')}</Badge>
                  </div>
                  <div className="mt-1.5 flex items-center gap-1.5 text-[9px] text-slate-500">
                    <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: ownerColor(room.owner) }} />
                    <span className="truncate">{room.owner ?? '—'}</span>
                  </div>
                  <div className="mt-1 truncate text-[8px] text-slate-600">{room.room_id}</div>
                  <div className="mt-1.5 flex items-center justify-between text-[9px] text-slate-500">
                    <span>R{room.round}</span>
                    <span className={cn('text-slate-300', seqAlert && 'text-amber-300', ownerAlert && 'text-red-300')}>seq {room.latest_seq}</span>
                  </div>
                </button>
              )
            })}
            {rooms.length === 0 && (
              <div className="col-span-full flex flex-col items-center justify-center gap-2 py-5 text-center">
                <div className="text-xs text-slate-500">{tr('No rooms. Check ADMIN_TOKEN or the backend connection.', '没有房间。检查 ADMIN_TOKEN 或后端连接。')}</div>
                {emptyActions}
              </div>
            )}
          </div>
        </section>

        <section className="flex flex-col rounded border border-[#1F2937] bg-[#11161D]">
          <div className="flex items-center justify-between border-b border-[#1F2937] px-3 py-2">
            <div className="flex items-center gap-2 text-[11px] text-slate-200"><AlertTriangle className="size-3.5 text-amber-400" /> {tr('Active alerts', '活跃告警')}</div>
            <span className="text-[9px] text-slate-500">{alerts.length} {tr('open', '条')}</span>
          </div>
          <div className="max-h-[108px] divide-y divide-[#1F2937] overflow-y-auto">
            {alerts.length === 0 && <div className="px-3 py-5 text-center text-[10px] text-slate-500">{tr('No active alerts. Rooms and agent metrics are stable.', '没有活跃告警，房间与 Agent 指标平稳。')}</div>}
            {alerts.map((alert) => (
              <div key={alert.text} className="flex items-start gap-2 px-3 py-1.5 text-[9px] text-slate-300">
                <span className={cn('mt-1 size-1.5 shrink-0 rounded-full', alert.tone === 'critical' ? 'bg-red-400' : alert.tone === 'warning' ? 'bg-amber-400' : 'bg-sky-400')} />
                <span>{alert.text}</span>
              </div>
            ))}
          </div>
          <div className="mt-auto border-t border-[#1F2937] px-3 py-2">
            <div className="mb-1.5 flex items-center justify-between text-[9px] text-slate-500">
              <span>{tr('Approval shortcut', '审批快捷入口')}</span>
              <Button size="xs" variant="outline" onClick={onOpenApprovals}>{tr('Open queue', '打开队列')} <ArrowUpRight /></Button>
            </div>
            {pendingRuns.slice(0, 3).map((run) => (
              <button key={run.id} type="button" onClick={onOpenApprovals} className="flex w-full items-center gap-2 border-t border-[#1F2937] py-1.5 text-left text-[9px] first:border-t-0 hover:text-slate-100">
                <span className="min-w-0 flex-1 truncate text-slate-300">{run.draft?.summary ?? run.id}</span>
                <Badge variant="warning">{tr('awaiting', '待审批')}</Badge>
              </button>
            ))}
            {pendingRuns.length === 0 && <div className="text-[9px] text-slate-600">{tr('Queue is empty.', '队列为空。')}</div>}
          </div>
        </section>
      </div>

      <section className="rounded border border-[#1F2937] bg-[#11161D]">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#1F2937] px-3 py-2">
          <div className="flex items-center gap-2 text-[11px] text-slate-200"><Radio className="size-3.5 text-sky-400" /> {tr('Live event tail', '实时事件流')}</div>
          <div className="flex items-center gap-2 text-[9px] text-slate-500">
            <span>{tr('latest 20', '最新 20 条')}</span>
            <Button size="xs" variant="outline" onClick={onOpenRuns}>{tr('Recent runs', '最近运行')} <ArrowUpRight /></Button>
          </div>
        </div>
        <div className="max-h-[220px] divide-y divide-[#1F2937] overflow-auto">
          {tail.length === 0 && (
            <div className="flex flex-col items-center justify-center gap-2 px-3 py-5 text-center text-[10px] text-slate-500">
              <span>{tr('Waiting for room or Agent events…', '等待房间或 Agent 事件…')}</span>
              {rooms.length === 0 && emptyActions}
            </div>
          )}
          {tail.map((item) => (
            <div key={item.id} className="ops-flash-row flex items-start gap-3 px-3 py-1.5 text-[9px]">
              <span className="mt-0.5 w-16 shrink-0 text-slate-600">{formatClock(item.ts)}</span>
              <span className={cn('mt-0.5 size-1.5 shrink-0 rounded-full', item.kind === 'run' ? 'bg-violet-400' : 'bg-emerald-400')} />
              <span className="min-w-0 flex-1">
                <span className={cn('block truncate', item.tone === 'error' ? 'text-red-300' : item.tone === 'warn' ? 'text-amber-300' : item.tone === 'success' ? 'text-emerald-300' : 'text-slate-300')}>{item.title}</span>
                <span className="mt-0.5 block truncate text-[9px] text-slate-600">{item.kind.toUpperCase()} · {item.detail}</span>
              </span>
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}
