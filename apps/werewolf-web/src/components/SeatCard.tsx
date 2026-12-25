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
      aria-label={`座位 ${player.seat + 1}${known ? ' ' + meta.label : ''}${dead ? ' 已出局' : ''}`}
      className={cn(
        'group relative aspect-[3/4.15] w-full overflow-hidden rounded-[14px] border bg-ivory text-left transition',
        'border-gold/80 shadow-[0_16px_34px_-22px_rgba(86,58,20,.65)]',
        targetable && 'cursor-pointer ring-2 ring-gold-deep/70 ring-offset-2 ring-offset-parchment',
        selected && 'ring-4 ring-crimson/60',
        !targetable && onSelect && 'cursor-default',
        dead && 'grayscale-[.85] opacity-75',
      )}
    >
      <div className="tarot-sheen absolute inset-0" />
      <div className="absolute inset-[5px] rounded-[10px] border border-gold/35" />
      <div className="relative flex h-full flex-col p-3">
        <div className="flex items-center justify-between">
          <span className="font-code text-[10px] tracking-[.2em] text-mutedink">SEAT {String(player.seat + 1).padStart(2, '0')}</span>
          {self && <span className="rounded-full border border-gold-deep/40 bg-gold/10 px-2 py-0.5 text-[10px] text-gold-deep">你</span>}
        </div>

        <div
          className="relative mt-2 flex-1 overflow-hidden rounded-[8px] border border-dashed border-gold/45"
          style={{ background: `radial-gradient(circle at 50% 30%, ${meta.accent}18, transparent 70%)` }}
        >
          <RolePortrait role={known ? role : undefined} className={cn(!known && 'opacity-80 saturate-[.7]')} />
          <div className="absolute inset-x-0 bottom-0 h-10 bg-gradient-to-t from-ivory/75 to-transparent" />
          <span className="absolute bottom-1.5 right-2 rounded-sm border border-gold/45 bg-ivory/80 px-1.5 py-0.5 font-code text-[8px] tracking-[.14em] text-mutedink">
            角色 · {known ? meta.label : '未公开'}
          </span>
        </div>

        <div className="mt-2 text-center">
          <div className="font-display text-[15px] leading-tight tracking-wide text-ink">
            {known ? meta.label : '身份隐藏'}
          </div>
          <div className="font-code mt-0.5 text-[8px] tracking-[.18em] text-mutedink/75">
            {known ? meta.english : 'SEALED'}
          </div>
        </div>

        <div className="mt-2 flex items-center justify-center gap-1 text-[10px] text-mutedink">
          <Moon className={cn('h-3 w-3', player.alive ? 'text-gold-deep' : 'text-mutedink')} />
          {player.alive ? '在场' : '离席'}
        </div>
      </div>

      {dead && (
        <div className="absolute inset-0 flex items-center justify-center">
          <span className="seal-stamp rounded-md bg-ivory/70 px-3 py-1 font-display text-2xl font-bold tracking-[.24em]">出局</span>
        </div>
      )}
      {!player.alive && <Skull className="absolute right-2 top-9 h-4 w-4 text-crimson/50" />}
    </button>
  )
}
