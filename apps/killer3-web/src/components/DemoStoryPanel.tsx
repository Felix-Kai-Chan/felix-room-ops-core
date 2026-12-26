import { Clapperboard, Flag, Vote } from 'lucide-react'
import type { DemoStory } from '@/hooks/use-demo-director'
import { cn } from '@/lib/utils'

const TONE: Record<string, string> = {
  wolf: 'border-crimson/30 bg-crimson/5 text-crimson',
  good: 'border-inkblue/25 bg-inkblue/5 text-inkblue',
  vote: 'border-gold-deep/30 bg-gold/10 text-gold-deep',
  win: 'border-gold-deep/45 bg-gold/15 text-gold-deep',
  narrator: 'border-mutedink/25 bg-ivory/65 text-mutedink',
}

export function DemoStoryPanel({ story }: { story: DemoStory }) {
  return (
    <section className="paper-card mt-4">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-mutedink/30 px-4 py-2.5">
        <div className="flex items-center gap-2">
          <Clapperboard className="h-4 w-4 text-crimson" />
          <h2 className="font-display text-sm tracking-wide">剧本放映 · {story.title}</h2>
          <span className="border border-mutedink/35 bg-parchment/60 px-2 py-0.5 font-code text-[8px] tracking-[.12em] text-mutedink">全部发言与解说 · {story.lines.length} 条</span>
        </div>
        <div className="flex items-center gap-2 font-code text-[9px] text-mutedink">
          <span className="border border-mutedink/30 bg-ivory/55 px-2 py-0.5">{story.act}</span>
          <span className={cn('flex items-center gap-1 border px-2 py-0.5', story.done ? 'border-gold-deep/40 bg-gold/15 text-gold-deep' : 'border-inkblue/30 bg-inkblue/10 text-inkblue')}>
            {story.done ? <Flag className="h-3 w-3" /> : <Vote className="h-3 w-3" />} {story.done ? `演示结束 · 游戏结束 · ${story.outcome}` : '放映中'}
          </span>
        </div>
      </header>
      <div className="max-h-72 space-y-1.5 overflow-y-auto px-4 py-2.5">
        {story.lines.map((line, i) => (
          <div key={`${i}-${line.who}`} className={cn('flex gap-2 border px-2 py-1.5 text-[10px] leading-4', TONE[line.tone ?? 'narrator'])}>
            <span className="shrink-0 font-code font-semibold">{line.who}</span>
            <span className="text-ink/85">{line.text}</span>
          </div>
        ))}
      </div>
    </section>
  )
}
