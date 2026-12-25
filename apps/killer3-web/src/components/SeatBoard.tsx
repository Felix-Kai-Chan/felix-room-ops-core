import type { View } from '@/lib/types'
import type { ViewerActionSpec } from '@/lib/format'
import { actionTargets, seatTag } from '@/lib/format'
import { phaseMeta, roleMeta, winnerLabel } from '@/lib/killer3'
import { cn } from '@/lib/utils'
import { SeatCard } from './SeatCard'

interface SeatBoardProps {
  view: View
  pending: ViewerActionSpec | null
  onTarget: (playerId: string) => void
  onSeat?: (playerId: string) => void
  spectating?: boolean
}

export function SeatBoard({ view, pending, onTarget, onSeat, spectating }: SeatBoardProps) {
  const targetIds = new Set(pending ? actionTargets(view, view.viewer?.seat ?? -1, pending).map((p) => p.id) : [])
  const players = [...view.players].sort((a, b) => a.seat - b.seat)
  return (
    <div className="relative">
      <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
        <div className="flex h-32 w-32 flex-col items-center justify-center rounded-full border border-gold/40 bg-ivory/40 text-center shadow-[inset_0_0_35px_rgba(201,162,94,.18)]">
          <span className="font-display text-2xl tracking-[.18em] text-gold-deep/80">档案 03</span>
          <span className="font-code mt-1 text-[8px] tracking-[.24em] text-mutedink/70">KILLER 3.0</span>
          <span className="mt-1 text-[10px] text-mutedink">{phaseMeta(view.phase).title}</span>
        </div>
      </div>
      <div className="relative grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
        {players.map((p) => {
          const self = !spectating && p.id === view.viewer?.id
          const role = p.role ?? (self ? view.viewer?.role : undefined)
          const targetable = targetIds.has(p.id)
          return (
            <SeatCard
              key={p.id}
              player={p}
              self={self}
              role={role}
              targetable={targetable}
              onSelect={targetable ? () => onTarget(p.id) : onSeat ? () => onSeat(p.id) : undefined}
            />
          )
        })}
      </div>
      {view.finished && (
        <div className="mt-4 text-center font-display text-lg text-crimson">{winnerLabel(view.winner) || '终局'}</div>
      )}
      {pending && targetIds.size === 0 && (
        <p className={cn('mt-3 text-center text-xs text-mutedink')}>
          当前没有可操作档案（{seatTag(view.players, view.viewer?.id)} · {roleMeta(view.viewer?.role).label}）
        </p>
      )}
    </div>
  )
}
