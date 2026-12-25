import { Paperclip, ShieldCheck, ShieldX } from 'lucide-react'
import type { PlayerView } from '@/lib/types'
import { cn } from '@/lib/utils'
import { roleMeta } from '@/lib/killer3'
import { RolePortrait } from './RolePortrait'

interface SeatCardProps {
  player: PlayerView
  self: boolean
  role?: string
  selected?: boolean
  targetable?: boolean
  onSelect?: () => void
}

export function SeatCard({ player, self, role, selected, targetable, onSelect }: SeatCardProps) {
  const meta = roleMeta(role)
  const dead = !player.alive
  const known = Boolean(role)
  return (
    <button
      type="button"
      onClick={onSelect}
      disabled={!onSelect}
      aria-label={`档案 ${player.seat + 1}${known ? ' ' + meta.label : ''}${dead ? ' 已出局' : ''}`}
      className={cn(
        'group relative aspect-[3/4.15] w-full overflow-hidden border bg-ivory text-left transition',
        'border-mutedink/70 shadow-[4px_5px_0_rgba(37,34,32,.13)]',
        targetable && 'cursor-pointer ring-2 ring-inkblue/70 ring-offset-2 ring-offset-parchment',
        selected && 'ring-4 ring-crimson/60',
        dead && 'grayscale-[.75] opacity-75',
      )}
    >
      <div className="tarot-sheen absolute inset-0" />
      <div className="absolute inset-[5px] border border-mutedink/25" />
      <div className="absolute left-3 top-0 z-10 h-5 w-2.5 border border-mutedink/50 border-t-0 bg-parchment-deep" />
      <Paperclip className="absolute -top-1 right-8 z-10 h-8 w-4 rotate-12 text-mutedink/70" />

      <div className="relative flex h-full flex-col p-3">
        <div className="flex items-start justify-between gap-1">
          <div>
            <div className="font-code text-[8px] tracking-[.18em] text-mutedink/80">CASE FILE</div>
            <div className="font-display text-[11px] tracking-wide text-ink">档案 {String(player.seat + 1).padStart(3, '0')}</div>
          </div>
          <div className="border border-mutedink/50 bg-parchment/70 px-1.5 py-0.5 text-right">
            <div className="font-code text-[11px] font-bold leading-none text-crimson">#{String(player.seat + 1).padStart(2, '0')}</div>
            <div className={cn('mt-0.5 flex items-center justify-end gap-0.5 font-code text-[7px]', player.alive ? 'text-[#2E7D6B]' : 'text-crimson')}>
              {player.alive ? <ShieldCheck className="h-2.5 w-2.5" /> : <ShieldX className="h-2.5 w-2.5" />}
              {player.alive ? 'ACTIVE' : 'CLOSED'}
            </div>
          </div>
        </div>

        <div
          className="relative mt-2 flex-1 overflow-hidden border border-mutedink/35"
          style={{ background: `radial-gradient(circle at 50% 30%, ${meta.accent}14, transparent 70%)` }}
        >
          <RolePortrait role={known ? role : undefined} className={cn(!known && 'opacity-75 saturate-[.65]')} />
          <div className="absolute inset-x-0 bottom-0 h-9 bg-gradient-to-t from-ivory/80 to-transparent" />
          <span className="absolute bottom-1 right-1.5 border border-mutedink/50 bg-ivory/90 px-1.5 py-0.5 font-code text-[8px] tracking-[.1em] text-mutedink">
            角色 · {known ? meta.label : '未公开'}
          </span>
          {self && <span className="absolute left-1.5 top-1.5 bg-inkblue px-1.5 py-0.5 font-code text-[8px] tracking-wide text-ivory">YOUR FILE</span>}
        </div>

        <div className="mt-2 flex items-end justify-between gap-2">
          <div>
            <div className="font-display text-[13px] leading-tight text-ink">{known ? meta.label : '身份封存'}</div>
            <div className="font-code mt-0.5 text-[8px] tracking-[.16em] text-mutedink/75">{known ? meta.english : 'SEALED'}</div>
          </div>
          <div className="font-code text-[8px] text-mutedink">{player.alive ? 'IN FILE' : 'REMOVED'}</div>
        </div>
      </div>

      {dead && (
        <div className="absolute inset-0 z-20 flex items-center justify-center bg-ivory/20">
          <div className="seal-stamp -rotate-12 border-[3px] bg-ivory/70 px-2 py-1.5 text-center">
            <div className="font-display text-[13px] tracking-[.12em]">ELIMINATED</div>
            <div className="font-code text-[9px] tracking-[.22em]">已出局</div>
          </div>
        </div>
      )}
    </button>
  )
}
