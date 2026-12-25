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
      aria-label={`档案 ${player.seat + 1}${known ? ' ' + meta.label : ' 身份未公开'}${dead ? ' 已出局' : ''}`}
      className={cn(
        'group relative aspect-[2/3] w-full overflow-hidden border bg-[#14171c] text-left transition',
        'border-mutedink/75 shadow-[4px_5px_0_rgba(37,34,32,.16)]',
        targetable && 'cursor-pointer ring-2 ring-inkblue/80 ring-offset-2 ring-offset-parchment',
        selected && 'ring-4 ring-crimson/65',
        dead && 'saturate-[.5]',
      )}
    >
      <RolePortrait role={known ? role : undefined} className="absolute inset-0" />
      <div className="pointer-events-none absolute inset-0 bg-gradient-to-b from-black/45 via-transparent to-black/80" />
      <div className="pointer-events-none absolute inset-[5px] border border-white/20" />
      <Paperclip className="pointer-events-none absolute -top-1 right-8 z-10 h-8 w-4 rotate-12 text-white/70 drop-shadow" />

      <div className="absolute inset-x-0 top-0 flex items-start justify-between gap-1 p-2.5">
        <div className="rounded-sm border border-white/25 bg-black/45 px-1.5 py-0.5 backdrop-blur-sm">
          <div className="font-code text-[7px] tracking-[.18em] text-white/60">CASE FILE</div>
          <div className="font-display text-[10px] tracking-wide text-white">档案 {String(player.seat + 1).padStart(3, '0')}</div>
        </div>
        <div className="border border-white/30 bg-black/50 px-1.5 py-1 text-right backdrop-blur-sm">
          <div className="font-code text-[11px] font-bold leading-none text-white">#{String(player.seat + 1).padStart(2, '0')}</div>
          <div className={cn('mt-1 flex items-center justify-end gap-0.5 font-code text-[7px]', player.alive ? 'text-[#8ee0c8]' : 'text-[#ff8c8c]')}>
            {player.alive ? <ShieldCheck className="h-2.5 w-2.5" /> : <ShieldX className="h-2.5 w-2.5" />}
            {player.alive ? 'ACTIVE' : 'CLOSED'}
          </div>
        </div>
      </div>

      <div className="absolute inset-x-0 bottom-0 p-2.5">
        <div className="flex items-end justify-between gap-2">
          <div className="min-w-0">
            <div className="truncate font-display text-[14px] leading-tight text-white drop-shadow">{known ? meta.label : '身份封存'}</div>
            <div className="font-code mt-0.5 truncate text-[8px] tracking-[.16em] text-white/65">{known ? meta.english : 'SEALED'}</div>
          </div>
          <span className="shrink-0 border border-white/30 bg-black/50 px-1.5 py-0.5 font-code text-[8px] tracking-[.06em] text-white/90 backdrop-blur-sm">
            角色 · {known ? meta.label : '未公开'}
          </span>
        </div>
        {self && <span className="mt-1 inline-block border border-inkblue/60 bg-inkblue/80 px-1.5 py-0.5 font-code text-[7px] tracking-wide text-white">YOUR FILE</span>}
      </div>

      {dead && (
        <div className="absolute inset-0 z-20 flex items-center justify-center bg-black/20">
          <div className="seal-stamp border-[3px] bg-ivory/85 px-2 py-1.5 text-center">
            <div className="font-display text-[13px] tracking-[.12em]">ELIMINATED</div>
            <div className="font-code text-[9px] tracking-[.22em]">已出局</div>
          </div>
        </div>
      )}
    </button>
  )
}
