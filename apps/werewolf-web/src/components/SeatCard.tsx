import { Moon, Skull } from 'lucide-react'
import { RolePortrait } from './RolePortrait'
import type { PlayerView } from '@/lib/types'
import { cn } from '@/lib/utils'
import { roleMeta } from '@/lib/werewolf'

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
      aria-label={`座位 ${player.seat + 1}${known ? ' ' + meta.label : ' 身份未公开'}${dead ? ' 已出局' : ''}`}
      className={cn(
        'group relative aspect-[2/3] w-full overflow-hidden rounded-[14px] border bg-[#17131a] text-left transition',
        'border-gold/80 shadow-[0_16px_34px_-22px_rgba(86,58,20,.65)]',
        targetable && 'cursor-pointer ring-2 ring-gold-deep/80 ring-offset-2 ring-offset-parchment',
        selected && 'ring-4 ring-crimson/70',
        !targetable && onSelect && 'cursor-default',
        dead && 'saturate-[.55]',
      )}
    >
      <RolePortrait role={known ? role : undefined} className="absolute inset-0" />
      <div className="pointer-events-none absolute inset-0 bg-gradient-to-b from-black/35 via-transparent to-black/80" />
      <div className="pointer-events-none absolute inset-[5px] rounded-[10px] border border-white/20" />

      <div className="absolute inset-x-0 top-0 flex items-start justify-between gap-1 p-2.5">
        <span className="rounded-sm border border-white/25 bg-black/45 px-1.5 py-0.5 font-code text-[9px] tracking-[.16em] text-white/90 backdrop-blur-sm">
          SEAT {String(player.seat + 1).padStart(2, '0')}
        </span>
        <span className="flex items-center gap-1">
          {self && <span className="rounded-sm border border-gold/60 bg-gold/85 px-1.5 py-0.5 font-code text-[8px] text-[#241c10]">你</span>}
          <span className={cn('flex items-center gap-1 rounded-sm border px-1.5 py-0.5 font-code text-[8px] backdrop-blur-sm', player.alive ? 'border-white/25 bg-black/40 text-white/85' : 'border-crimson/50 bg-crimson/70 text-white')}>
            <Moon className="h-2.5 w-2.5" /> {player.alive ? '在场' : '离席'}
          </span>
        </span>
      </div>

      <div className="absolute inset-x-0 bottom-0 p-2.5">
        <div className="flex items-end justify-between gap-2">
          <div className="min-w-0">
            <div className="truncate font-display text-[15px] leading-tight text-white drop-shadow">{known ? meta.label : '身份隐藏'}</div>
            <div className="font-code mt-0.5 truncate text-[8px] tracking-[.18em] text-white/65">{known ? meta.english : 'SEALED'}</div>
          </div>
          <span className="shrink-0 rounded-sm border border-white/30 bg-black/45 px-1.5 py-0.5 font-code text-[8px] tracking-[.08em] text-white/90 backdrop-blur-sm">
            角色 · {known ? meta.label : '未公开'}
          </span>
        </div>
      </div>

      {dead && (
        <div className="absolute inset-0 z-20 flex items-center justify-center bg-black/20">
          <span className="seal-stamp rounded-md bg-ivory/85 px-3 py-1 font-display text-xl font-bold tracking-[.22em]">出局</span>
        </div>
      )}
      {dead && <Skull className="absolute right-2 top-10 h-4 w-4 text-crimson/80" />}
    </button>
  )
}
