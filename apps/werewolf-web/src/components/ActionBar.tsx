import { ChevronRight, Clock3, Swords, X } from 'lucide-react'
import type { View } from '@/lib/types'
import { availableActions, type ViewerActionSpec } from '@/lib/format'
import { cn } from '@/lib/utils'

interface ActionBarProps {
  view: View
  pending: ViewerActionSpec | null
  busy: boolean
  onPick: (spec: ViewerActionSpec | null) => void
  onAdvance: () => void
}

export function ActionBar({ view, pending, busy, onPick, onAdvance }: ActionBarProps) {
  const actions = availableActions(view)
  return (
    <div className="paper-card rounded-xl px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <span className="flex h-8 w-8 items-center justify-center rounded-full border border-gold/60 bg-gold/10 text-gold-deep">
            <Swords className="h-4 w-4" />
          </span>
          <div>
            <div className="font-display text-sm tracking-wide">你的行动</div>
            <div className="text-[11px] text-mutedink">{pending ? '选择一个座位作为目标' : actions.length ? '选择技能后点击目标座位' : '当前阶段无可用技能'}</div>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {pending ? (
            <button
              type="button"
              onClick={() => onPick(null)}
              className="inline-flex items-center gap-1 rounded-md border border-crimson/40 bg-ivory px-3 py-2 text-xs text-crimson hover:bg-crimson/5"
            >
              <X className="h-3.5 w-3.5" /> 取消选择
            </button>
          ) : (
            actions.map((spec) => (
              <button
                key={spec.type}
                type="button"
                disabled={busy}
                onClick={() => onPick(spec)}
                className={cn(
                  'rounded-md border px-3 py-2 text-xs tracking-wide shadow-sm transition',
                  spec.variant === 'destructive'
                    ? 'border-crimson/60 bg-crimson text-ivory hover:bg-crimson/90'
                    : 'border-gold-deep/45 bg-gold/10 text-ink hover:bg-gold/20',
                )}
              >
                {spec.label}
              </button>
            ))
          )}
          <button
            type="button"
            onClick={onAdvance}
            disabled={busy}
            className="inline-flex items-center gap-1 rounded-md border border-inkblue/35 bg-inkblue/5 px-3 py-2 text-xs text-inkblue hover:bg-inkblue/10 disabled:opacity-50"
          >
            <Clock3 className="h-3.5 w-3.5" /> 推进阶段 <ChevronRight className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>
    </div>
  )
}
