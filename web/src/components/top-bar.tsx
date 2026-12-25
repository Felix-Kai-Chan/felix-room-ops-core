import { Hash, Plus, Radar, Wifi, WifiOff } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { channelMeta, factionLabel, phaseLabel, viewerTag } from '@/lib/format'
import type { ConnState, View } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'

interface TopBarProps {
  roomId: string | null
  view: View | null
  conn: ConnState
  cursorSeq: number
  missingSeq: number
  lastEventAt: number | null
  onNewRoom: () => void
}

const CONN_META: Record<ConnState, { label: string; dot: string; pill: string }> = {
  live: { label: '实时', dot: 'bg-emerald-400', pill: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300' },
  connecting: { label: '连接中', dot: 'bg-amber-400 animate-pulse', pill: 'border-amber-500/30 bg-amber-500/10 text-amber-300' },
  reconnecting: { label: '补发中', dot: 'bg-amber-400 animate-pulse', pill: 'border-amber-500/30 bg-amber-500/10 text-amber-300' },
  offline: { label: '已断开', dot: 'bg-red-400', pill: 'border-red-500/30 bg-red-500/10 text-red-300' },
}

export function TopBar({ roomId, view, conn, cursorSeq, missingSeq, lastEventAt, onNewRoom }: TopBarProps) {
  const cm = CONN_META[conn]
  const showGap = missingSeq > 0 && conn !== 'live'
  const channel = channelMeta(view?.channel)

  return (
    <header className="flex h-14 shrink-0 items-center gap-3 border-b border-zinc-800/80 bg-zinc-950/90 px-3 backdrop-blur sm:px-4">
      <div className="flex min-w-0 items-center gap-2.5">
        <div className="grid size-8 shrink-0 place-items-center rounded-md border border-zinc-700/80 bg-zinc-900 shadow-inner shadow-black/50">
          <Radar className="size-4 text-zinc-200" />
        </div>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-semibold tracking-tight text-zinc-100">Felix Room Ops</span>
            <Badge variant="outline" className="hidden h-5 px-1.5 font-mono text-[9px] tracking-wider text-zinc-500 sm:inline-flex">
              M2 · CONSOLE
            </Badge>
          </div>
          <div className="hidden text-[10px] tracking-wide text-zinc-600 sm:block">单写者房间 actor · 视角隔离控制台</div>
        </div>
      </div>

      {roomId && (
        <>
          <div className="hidden h-6 w-px bg-zinc-800 sm:block" />
          <div className="flex min-w-0 items-center gap-1.5 font-mono text-xs text-zinc-400">
            <Hash className="size-3.5 shrink-0 text-zinc-600" />
            <span className="truncate" title={roomId}>
              {roomId}
            </span>
          </div>
        </>
      )}

      {view && (
        <div className="hidden items-center gap-1.5 lg:flex">
          <Badge variant="secondary" className="font-mono text-[10px] uppercase">
            R{view.round}
          </Badge>
          <Badge variant={view.finished ? 'success' : 'info'}>{phaseLabel(view.phase)}</Badge>
          {view.finished && view.winner && <Badge variant="success">{factionLabel(view.winner)}胜</Badge>}
          <Badge variant="outline" className="font-mono text-[10px]">
            {viewerTag(view)}
          </Badge>
          <Badge variant={channel.variant} className="font-mono text-[10px]">
            {channel.label}
          </Badge>
        </div>
      )}

      <div className="ml-auto flex shrink-0 items-center gap-2">
        {roomId && (
          <div className="hidden items-center gap-2 font-mono text-[11px] text-zinc-500 md:flex">
            <span className="tabular-nums text-zinc-300">seq #{cursorSeq}</span>
            {lastEventAt && <span className="tabular-nums text-zinc-600">{formatClock(lastEventAt)}</span>}
          </div>
        )}

        {showGap && (
          <Badge variant="warning" className="font-mono text-[10px] tabular-nums">
            缺 {missingSeq} 条
          </Badge>
        )}

        {roomId && (
          <span
            className={cn(
              'inline-flex h-7 items-center gap-1.5 rounded-md border px-2 font-mono text-[10px] tracking-wide',
              cm.pill,
            )}
            title={`WebSocket: ${conn}`}
          >
            {conn === 'offline' ? <WifiOff className="size-3" /> : <Wifi className="size-3" />}
            <span className={cn('size-1.5 rounded-full', cm.dot)} />
            {cm.label}
          </span>
        )}

        <Button size="sm" variant={roomId ? 'outline' : 'default'} onClick={onNewRoom}>
          <Plus />
          <span className="hidden sm:inline">新建房间</span>
        </Button>
      </div>
    </header>
  )
}
