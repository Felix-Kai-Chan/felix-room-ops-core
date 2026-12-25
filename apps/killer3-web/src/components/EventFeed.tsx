import { ScrollText } from 'lucide-react'
import type { RoomEvent, View } from '@/lib/types'
import { formatEvent } from '@/lib/format'
import { phaseMeta } from '@/lib/killer3'
import { cn } from '@/lib/utils'

export function EventFeed({ view, events }: { view: View; events: RoomEvent[] }) {
  const recent = events.slice(-60).reverse()
  return (
    <section className="paper-card flex h-[340px] min-h-0 flex-col rounded-xl lg:h-full">
      <header className="flex items-center justify-between border-b border-gold/35 px-4 py-3">
        <div className="flex items-center gap-2">
          <ScrollText className="h-4 w-4 text-gold-deep" />
          <h2 className="font-display text-lg tracking-wide">案件记录</h2>
        </div>
        <span className="font-code text-[10px] text-mutedink">#{view.room_id.slice(-8)}</span>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 py-2">
        {recent.length === 0 && <p className="px-2 py-8 text-center text-xs text-mutedink">尚无公开案件记录。</p>}
        {recent.map((ev) => {
          const f = formatEvent(ev, view.players)
          return (
            <div key={ev.seq} className={cn('relative border-l border-gold/30 py-2 pl-3', ev.backfilled && 'bg-gold/5')}>
              <span className="absolute -left-[3px] top-3 h-1.5 w-1.5 rounded-full bg-gold-deep" />
              <div className="flex items-baseline justify-between gap-2">
                <span className="text-xs font-medium text-ink">{f.title}</span>
                <span className="font-code text-[10px] text-mutedink">seq {ev.seq}</span>
              </div>
              <div className="mt-0.5 flex flex-wrap items-center gap-1 text-[11px] text-mutedink">
                <span>{f.detail}</span>
                {ev.backfilled && <span className="rounded bg-gold/15 px-1.5 py-0.5 text-[9px] text-gold-deep">补发</span>}
                <span className="text-mutedink/60">· {phaseMeta(ev.phase).title}</span>
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}
