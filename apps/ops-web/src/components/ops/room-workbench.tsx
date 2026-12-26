import { useEffect, useMemo, useState } from 'react'
import { ArrowLeft, Bot, Hash, LoaderCircle, PlugZap, RefreshCw, ShieldAlert, Wifi, WifiOff } from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ScrollArea } from '@/components/ui/scroll-area'
import { SourceBadge } from '@/components/ops/SourceBadge'
import { useRoomProbe } from '@/hooks/use-room-probe'
import type { useOpsConsole } from '@/hooks/use-ops-console'
import type { AgentRun, RoomEvent, RoomInfo } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

type Ops = ReturnType<typeof useOpsConsole>

const SCENARIOS = [
  { id: 'ops_agent', label: 'Ops', labelZh: 'Ops', hint: 'Alert triage + dry-run config suggestion', hintZh: '告警解释 + dry-run 配置建议' },
  { id: 'review_coach', label: 'Coach', labelZh: '教练', hint: 'Read-only review', hintZh: '只读复盘' },
  { id: 'commentary', label: 'Cast', labelZh: '解说', hint: 'Narration', hintZh: '旁白/解说' },
  { id: 'delegate', label: 'Delegate', labelZh: '托管', hint: 'Delegated player action', hintZh: '托管玩家动作' },
]

function eventTitle(ev: RoomEvent): string {
  if (ev.type === 'game_started') return 'game started'
  if (ev.type === 'phase_advanced') return `${ev.from ?? '—'} → ${ev.phase}`
  if (ev.action) return `${ev.action.actor_id.slice(0, 8)} · ${ev.action.type}${ev.action.target_id ? ` ${ev.action.target_id.slice(0, 8)}` : ''}`
  return ev.type
}

export function RoomWorkbench({ room, ops, onBack, onRunCreated }: { room: RoomInfo; ops: Ops; onBack: () => void; onRunCreated: (run: AgentRun) => void }) {
  const { tr } = useI18n()
  const access = ops.access[room.room_id]
  const [viewerId, setViewerId] = useState(access?.viewerId ?? '')
  const [running, setRunning] = useState<string | null>(null)
  const resolveAccess = ops.resolveAccess
  useEffect(() => {
    if (!access) void resolveAccess(room.room_id)
  }, [access, resolveAccess, room.room_id])

  useEffect(() => { setViewerId(access?.viewerId ?? '') }, [access?.viewerId, room.room_id])
  const activeIdentity = access?.identities.find((identity) => identity.playerId === viewerId) ?? access?.identities.find((identity) => identity.seat === 0)
  const probeAccess = useMemo(() => access ? { ...access, token: activeIdentity?.token ?? access.token, viewerId: activeIdentity?.playerId ?? access.viewerId } : null, [access, activeIdentity])
  const probe = useRoomProbe(room.room_id, probeAccess)
  const players = useMemo(() => (probe.view?.players ?? room.players.map((p) => ({ ...p, role: undefined }))).slice().sort((a, b) => a.seat - b.seat), [probe.view, room.players])
  const source = access?.source === 'spectate' ? 'spectate' : probe.source

  async function runScenario(scenario: string) {
    if (running) return
    setRunning(scenario)
    try {
      const run = await ops.createRun(room.room_id, scenario)
      onRunCreated(run)
      toast.success(tr(`${scenario} run created`, `${scenario} 运行已创建`), { description: run.status === 'awaiting_approval' ? tr('Waiting for approval', '等待审批') : tr('Recorded', '已记录') })
    } catch (err) {
      toast.error(tr('Agent Run failed', 'Agent Run 失败'), { description: err instanceof Error ? err.message : String(err) })
    } finally {
      setRunning(null)
    }
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button size="xs" variant="ghost" onClick={onBack}><ArrowLeft /> {tr('Rooms', '房间')}</Button>
        <span className="font-mono text-xs text-zinc-300">{room.room_id}</span>
        <Badge variant="outline" className="font-mono">{room.rule_set}</Badge>
        <Badge variant={room.finished ? 'muted' : 'success'}>{room.finished ? tr('finished', '已结束') : tr('active', '进行中')}</Badge>
        <SourceBadge source={source} />
        <span className="ml-auto font-mono text-[10px] text-zinc-500">R{probe.view?.round ?? room.round} · {probe.view?.phase ?? room.phase}</span>
      </div>

      {!access && <div className="flex items-center gap-2 rounded border border-amber-500/20 bg-amber-500/5 px-3 py-2 text-[11px] text-amber-300"><LoaderCircle className="size-3.5 animate-spin" /> {tr('Resolving room access…', '正在解析房间访问权限…')}</div>}
      {access?.source === 'spectate' && <div className="flex items-center gap-2 rounded border border-sky-500/20 bg-sky-500/5 px-3 py-2 text-[11px] text-sky-300"><ShieldAlert className="size-3.5" /> {tr('Read-only Spectate: no seat token; event stream and agent writes are unavailable.', '只读 Spectate：没有席位 token，事件流与 Agent 写操作不可用。')}</div>}
      {probe.error && <div className="rounded border border-red-500/20 bg-red-500/5 px-3 py-2 text-[11px] text-red-300">{probe.error}</div>}

      <div className="grid gap-3 xl:grid-cols-[1.05fr_.95fr]">
        <Card className="min-w-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><Hash className="size-3.5 text-zinc-500" /> {tr('Seat projection', '座位视角')}</div>
            <span className="font-mono text-[10px] text-zinc-500">{players.filter((p) => p.alive).length}/{players.length} alive · {tr('viewer', '视角')} {viewerId.slice(0, 12) || 'spectate'}</span>
          </div>
          <div className="grid gap-px bg-zinc-800/60 p-px sm:grid-cols-2">
            {players.map((player) => (
              <button key={player.id} type="button" onClick={() => access?.identities.some((identity) => identity.playerId === player.id) && setViewerId(player.id)} className="bg-zinc-950 p-3 text-left hover:bg-zinc-900/70">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-[11px] text-zinc-300">#{String(player.seat + 1).padStart(2, '0')}</span>
                  <Badge variant={player.alive ? 'success' : 'muted'}>{player.alive ? tr('alive', '存活') : tr('dead', '出局')}</Badge>
                </div>
                <div className="mt-2 truncate font-mono text-[10px] text-zinc-500">{player.id}</div>
                <div className="mt-1 flex items-center gap-1 text-[10px] text-zinc-400">
                  <span>{tr('role', '身份')}</span>
                  <span className="font-mono text-zinc-200">{player.role ?? 'hidden'}</span>
                  {!player.role && <SourceBadge source="spectate" label="PROJECTED" />}
                </div>
                {access?.identities.some((identity) => identity.playerId === player.id) && <div className="mt-2 font-mono text-[9px] text-zinc-600">{tr('click to switch viewer', '点击切换视角')}</div>}
              </button>
            ))}
          </div>
        </Card>

        <Card className="min-w-0 gap-0 p-0">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800/80 px-4 py-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><Wifi className="size-3.5 text-zinc-500" /> {tr('Event stream', '事件流')}</div>
            <div className="flex items-center gap-2 font-mono text-[10px] text-zinc-500">
              <span>cursor #{probe.events.at(-1)?.seq ?? 0}</span>
              {probe.missingSeq > 0 && <Badge variant="warning">missing {probe.missingSeq}</Badge>}
              {probe.backfilled > 0 && <Badge variant="info">backfilled {probe.backfilled}</Badge>}
              <Badge variant={probe.conn === 'live' ? 'success' : probe.conn === 'reconnecting' ? 'warning' : 'muted'}>{probe.conn === 'live' ? tr('live', '实时') : probe.conn === 'reconnecting' ? tr('reconnecting', '补发中') : tr('offline', '已断开')}</Badge>
            </div>
          </div>
          <div className="flex items-center gap-2 border-b border-zinc-800/70 px-4 py-2">
            <Button size="xs" variant="outline" onClick={probe.disconnect} disabled={probe.conn === 'offline' || access?.source === 'spectate'}><WifiOff /> {tr('Disconnect', '断开连接')}</Button>
            <Button size="xs" variant="outline" onClick={() => void probe.reconnect()} disabled={probe.conn !== 'offline' || access?.source === 'spectate'}><PlugZap /> {tr('Reconnect + backfill', '重连并补发')}</Button>
            <Button size="xs" variant="ghost" onClick={() => void probe.tick(false)} disabled={access?.source === 'spectate'}><RefreshCw /> {tr('Poll', '轮询')}</Button>
          </div>
          <ScrollArea className="h-[360px]">
            <div className="divide-y divide-zinc-800/60">
              {probe.events.length === 0 && <div className="px-4 py-10 text-center text-xs text-zinc-500">{access?.source === 'spectate' ? tr('Event stream is unavailable in Spectate mode.', 'Spectate 模式下事件流不可读。') : tr('No events yet, or waiting for the first poll.', '尚无事件，或正在等待首次轮询。')}</div>}
              {[...probe.events].reverse().map((ev) => (
                <div key={ev.seq} className={cn('flex items-start gap-3 px-4 py-2.5', ev.backfilled && 'bg-amber-500/5')}>
                  <span className="w-12 shrink-0 font-mono text-[10px] text-zinc-600">#{ev.seq}</span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[11px] text-zinc-300">{eventTitle(ev)}</div>
                    <div className="mt-0.5 font-mono text-[9px] text-zinc-600">R{ev.round} · {ev.phase}{ev.backfilled ? ` · ${tr('backfilled', '已补发')}` : ''}</div>
                  </div>
                </div>
              ))}
            </div>
          </ScrollArea>
        </Card>
      </div>

      <Card className="min-w-0 gap-0 p-0">
        <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800/80 px-4 py-3">
          <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><Bot className="size-3.5 text-zinc-400" /> {tr('Trigger Agent run', '触发 Agent Run')}</div>
          <span className="ml-auto font-mono text-[10px] text-zinc-500">{access?.source === 'spectate' ? tr('read-only', '只读') : tr('approval-gated', '需审批')}</span>
        </div>
        <div className="grid gap-px bg-zinc-800/60 sm:grid-cols-2 xl:grid-cols-4">
          {SCENARIOS.map((scenario) => (
            <div key={scenario.id} className="bg-zinc-950 p-3">
              <div className="font-mono text-[11px] text-zinc-300">{tr(scenario.label, scenario.labelZh)}</div>
              <div className="mt-1 h-8 text-[10px] leading-4 text-zinc-500">{tr(scenario.hint, scenario.hintZh)}</div>
              <Button size="xs" className="mt-2 w-full" variant="outline" disabled={!access || access.source === 'spectate' || running !== null} onClick={() => void runScenario(scenario.id)}>
                {running === scenario.id ? <LoaderCircle className="animate-spin" /> : <Bot />} {tr('Run', '运行')}
              </Button>
            </div>
          ))}
        </div>
      </Card>

      <div className="flex flex-wrap items-center gap-2 font-mono text-[10px] text-zinc-600">
        <span>{tr('owner', '房主')} <Badge variant={room.owner ? 'success' : 'warning'}>{room.owner ? 'LIVE' : 'MOCK'}</Badge> {room.owner ?? '—'}</span>
        <span>fencing_token <Badge variant={room.fencing_token !== undefined ? 'success' : 'warning'}>{room.fencing_token !== undefined ? 'LIVE' : 'MOCK'}</Badge> {room.fencing_token ?? '—'}</span>
        <span>seq <Badge variant="success">LIVE</Badge> {room.latest_seq}</span>
        <span>{tr('updated', '更新于')} {formatClock(room.updated_at)}</span>
      </div>
    </div>
  )
}
