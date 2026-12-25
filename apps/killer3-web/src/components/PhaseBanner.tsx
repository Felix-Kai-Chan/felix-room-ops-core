import { Clock3, Crosshair, FileSearch, Shield, Stethoscope } from 'lucide-react'
import type { View } from '@/lib/types'
import { phaseHeadline, phaseMeta, timelineIndex, TIMELINE, winnerLabel } from '@/lib/killer3'
import { cn } from '@/lib/utils'

const NODES: Record<string, string> = {
  night: 'NIGHT',
  announce: 'ANNOUNCE',
  speech: 'SPEECH',
  vote: 'VOTE',
  check_winner: 'VERDICT',
}

export function PhaseBanner({ view }: { view: View }) {
  const meta = phaseMeta(view.phase)
  const active = timelineIndex(view.phase)
  return (
    <div className="scroll-edge relative overflow-hidden border border-mutedink/70 px-5 py-4 shadow-[4px_5px_0_rgba(37,34,32,.08)]">
      <div className="pointer-events-none absolute inset-0 texture-grain opacity-30" />
      <div className="relative flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <span className="mt-0.5 flex h-10 w-10 shrink-0 items-center justify-center border border-inkblue/50 bg-inkblue/10 text-inkblue">
            <Clock3 className="h-5 w-5" />
          </span>
          <div>
            <div className="font-code text-[9px] tracking-[.24em] text-mutedink">CASE TIMELINE / {view.room_id}</div>
            <div className="mt-0.5 font-display text-xl tracking-wide text-ink sm:text-2xl">{phaseHeadline(view)}</div>
            <div className="mt-1 flex flex-wrap items-center gap-2 text-[10px] text-mutedink">
              <span>{view.finished ? winnerLabel(view.winner) || meta.hint : meta.hint}</span>
              {!view.finished && (
                <span className="flex items-center gap-1 border border-mutedink/30 bg-parchment/60 px-1.5 py-0.5">
                  <Shield className="h-2.5 w-2.5 text-inkblue" /> 杀手/警察/医生/狙击手
                </span>
              )}
            </div>
          </div>
        </div>
        <div className="font-code text-right text-[9px] leading-4 text-mutedink">
          <div>ROUND {String(view.round).padStart(2, '0')}</div>
          <div>PHASE / {view.phase.toUpperCase()}</div>
        </div>
      </div>

      <ol className="relative mt-4 grid grid-cols-5 gap-1 border-t border-mutedink/25 pt-3">
        {TIMELINE.map((phase, i) => {
          const done = i < active || view.finished
          const current = i === active && !view.finished
          return (
            <li key={phase} className="relative text-center">
              <div className={cn('mx-auto flex h-5 w-5 items-center justify-center border font-code text-[8px]', current ? 'border-crimson bg-crimson text-ivory' : done ? 'border-inkblue bg-inkblue text-ivory' : 'border-mutedink/40 bg-ivory text-mutedink')}>
                {done ? '✓' : i + 1}
              </div>
              <div className={cn('mt-1 font-code text-[8px] tracking-[.08em]', current ? 'font-bold text-crimson' : done ? 'text-inkblue' : 'text-mutedink/60')}>
                {NODES[phase]}
              </div>
            </li>
          )
        })}
      </ol>

      <div className="mt-2 flex flex-wrap items-center gap-2 font-code text-[8px] text-mutedink/70">
        <Crosshair className="h-3 w-3 text-[#A67C52]" /> 狙击手
        <Stethoscope className="h-3 w-3 text-[#2E7D6B]" /> 医生
        <FileSearch className="h-3 w-3 text-inkblue" /> 警察
      </div>
    </div>
  )
}
