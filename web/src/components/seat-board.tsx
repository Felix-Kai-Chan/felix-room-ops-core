import type { ComponentType } from 'react'
import {
  Crosshair,
  Eye,
  FastForward,
  FlaskConical,
  Focus,
  Ghost,
  HeartPulse,
  Lock,
  Shield,
  Skull,
  Target,
  User,
  Users,
} from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  availableActions,
  channelMeta,
  factionLabel,
  roleMeta,
  type ViewerActionSpec,
} from '@/lib/format'
import type { PlayerView, View } from '@/lib/types'
import { cn, shortId } from '@/lib/utils'

const ROLE_ICONS: Record<string, ComponentType<{ className?: string }>> = {
  killer: Crosshair,
  wolf: Crosshair,
  police: Shield,
  seer: Eye,
  doctor: HeartPulse,
  witch: FlaskConical,
  sniper: Focus,
  hunter: Target,
  idiot: Ghost,
  civilian: User,
  villager: User,
}

interface SeatBoardProps {
  view: View
  activeSeat: number
  busy: boolean
  onSelectSeat: (seat: number) => void
  onAction: (spec: ViewerActionSpec) => void
  onAdvance: () => void
}

export function SeatBoard({ view, activeSeat, busy, onSelectSeat, onAction, onAdvance }: SeatBoardProps) {
  const players = [...view.players].sort((a, b) => a.seat - b.seat)
  const visibleRoles = players.filter((p) => Boolean(p.role)).length
  const actions = availableActions(view)
  const channel = channelMeta(view.channel)
  const me = view.viewer

  return (
    <Card className="shrink-0 gap-0 overflow-hidden">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 pt-3">
        <div className="flex items-center gap-2">
          <Users className="size-4 text-zinc-500" />
          <span className="text-sm font-medium">玩家视角</span>
        </div>
        <span className="text-[11px] text-muted-foreground">每座位独立 token · 切换即重新鉴权投影</span>
        <div className="ml-auto flex items-center gap-1.5 text-[11px] text-muted-foreground">
          <Eye className="size-3.5 text-zinc-500" />
          可见身份
          <span className="font-mono text-zinc-300">{visibleRoles}</span>
          <span className="font-mono text-zinc-600">/ {players.length}</span>
        </div>
      </div>

      <div className="flex flex-wrap gap-1.5 px-4 pt-2.5 pb-3">
        {players.map((p) => {
          const active = p.seat === activeSeat
          return (
            <button
              key={p.id}
              type="button"
              aria-pressed={active}
              title={`Seat ${p.seat + 1} · ${p.id}`}
              onClick={() => onSelectSeat(p.seat)}
              className={cn(
                'h-7 min-w-9 rounded-md border px-2 font-mono text-[11px] transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/60',
                active
                  ? 'border-zinc-100 bg-zinc-100 font-semibold text-zinc-950 shadow-sm'
                  : 'border-zinc-800 bg-zinc-950/60 text-zinc-500 hover:border-zinc-700 hover:text-zinc-200',
              )}
            >
              S{p.seat + 1}
            </button>
          )
        })}
      </div>

      <div className="grid grid-cols-2 gap-2 border-t border-border/70 bg-zinc-950/40 p-3 sm:grid-cols-3 lg:grid-cols-4">
        {players.map((p) => (
          <SeatCard key={p.id} player={p} isSelf={p.id === view.viewer_id} ruleSet={view.rule_set} />
        ))}
      </div>

      <div className="flex flex-wrap items-center gap-2 border-t border-border/70 bg-zinc-950/60 px-4 py-2.5">
        <div className="mr-auto flex flex-wrap items-center gap-2">
          <span className="font-mono text-[11px] tracking-wide text-zinc-500">
            SEAT {String(activeSeat + 1).padStart(2, '0')}
          </span>
          {me?.role ? (
            <Badge variant={roleMeta(me.role).variant}>{roleMeta(me.role).label}</Badge>
          ) : (
            <Badge variant="outline">未知身份</Badge>
          )}
          <Badge variant={channel.variant} className="font-mono text-[10px]">
            {channel.label}
          </Badge>
          {!me?.alive && (
            <Badge variant="destructive">
              <Skull />
              已出局
            </Badge>
          )}
        </div>

        {view.finished ? (
          <Badge variant="success">对局结束 · {factionLabel(view.winner)}获胜</Badge>
        ) : (
          <>
            {actions.length === 0 && (
              <span className="text-[11px] text-zinc-500">
                {me?.alive === false ? '已出局 · 等待推进' : '当前阶段无可用动作'}
              </span>
            )}
            {actions.map((spec) => (
              <Button
                key={spec.type}
                size="sm"
                variant={spec.variant ?? 'outline'}
                title={spec.hint}
                disabled={busy}
                onClick={() => onAction(spec)}
              >
                {spec.label}
              </Button>
            ))}
            <Button size="sm" variant="secondary" onClick={onAdvance} disabled={busy} title="手动推进到下一阶段">
              <FastForward />
              推进阶段
            </Button>
          </>
        )}
      </div>
    </Card>
  )
}

function SeatCard({ player, isSelf, ruleSet }: { player: PlayerView; isSelf: boolean; ruleSet: string }) {
  const meta = roleMeta(player.role)
  const RoleIcon = player.role ? (ROLE_ICONS[player.role] ?? User) : Lock
  const hidden = !player.role

  return (
    <div
      className={cn(
        'relative flex flex-col gap-2 rounded-lg border px-3 py-2.5 transition-colors',
        player.alive ? 'border-border/80 bg-zinc-950/70' : 'border-border/50 bg-zinc-950/30',
        isSelf && 'border-zinc-500/80 bg-zinc-900/60 shadow-[0_0_0_1px_rgba(244,244,245,0.06)]',
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 font-mono text-[10px] tracking-wider text-zinc-500">
          <span>SEAT {String(player.seat + 1).padStart(2, '0')}</span>
          {isSelf && (
            <Badge variant="outline" className="h-4 px-1 text-[9px] tracking-normal text-zinc-300">
              当前
            </Badge>
          )}
        </div>
        {player.alive ? (
          <span className="inline-flex items-center gap-1 text-[10px] font-medium text-emerald-400">
            <span className="size-1.5 rounded-full bg-emerald-400" />
            存活
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 text-[10px] font-medium text-red-400">
            <span className="size-1.5 rounded-full bg-red-400" />
            出局
          </span>
        )}
      </div>

      <div className="flex items-center justify-between gap-2">
        {hidden ? (
          <span
            className="inline-flex h-6 items-center gap-1.5 text-xs text-zinc-500"
            title="服务端投影未向当前视角下发该身份"
          >
            <Lock className="size-3.5" />
            身份隐藏
          </span>
        ) : (
          <Badge variant={meta.variant} className={cn('h-6 gap-1 rounded-md px-2 text-xs', !player.alive && 'opacity-70')}>
            <RoleIcon className="size-3" />
            {meta.label}
          </Badge>
        )}
        {!player.alive && <Skull className="size-3.5 text-zinc-600" />}
      </div>

      <div className="flex items-center justify-between font-mono text-[10px] text-zinc-600">
        <span title={player.id}>{shortId(player.id, 6, 4)}</span>
        <span className="tracking-wide text-zinc-700">{ruleSet}</span>
      </div>
    </div>
  )
}
