import { Moon, Sun } from 'lucide-react'
import type { View } from '@/lib/types'
import { phaseHeadline, phaseMeta, winnerLabel } from '@/lib/werewolf'

export function PhaseBanner({ view }: { view: View }) {
  const meta = phaseMeta(view.phase)
  const finished = view.finished
  return (
    <div className="scroll-edge relative overflow-hidden rounded-lg border border-gold/70 px-8 py-5 shadow-[0_14px_35px_-26px_rgba(84,57,16,.7)]">
      <div className="pointer-events-none absolute inset-0 texture-grain opacity-40" />
      <div className="relative flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 items-center justify-center rounded-full border border-gold-deep/50 bg-gold/10 text-gold-deep">
            {meta.night ? <Moon className="h-5 w-5" /> : <Sun className="h-5 w-5" />}
          </span>
          <div>
            <div className="font-display text-2xl tracking-wide text-ink">{phaseHeadline(view)}</div>
            <div className="mt-0.5 text-xs text-mutedink">
              {finished ? winnerLabel(view.winner) || meta.hint : meta.hint}
            </div>
          </div>
        </div>
        <div className="flex items-center gap-2 font-code text-[11px] text-mutedink">
          <span className="rounded border border-gold/50 bg-ivory/60 px-2 py-1">ROUND {view.round}</span>
          <span className="rounded border border-gold/50 bg-ivory/60 px-2 py-1">{view.phase.toUpperCase()}</span>
        </div>
      </div>
    </div>
  )
}
