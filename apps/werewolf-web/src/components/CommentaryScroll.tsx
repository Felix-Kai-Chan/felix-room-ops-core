import { Feather, RefreshCw, Sparkles } from 'lucide-react'
import type { CommentaryEntry } from '@/hooks/use-commentary'
import type { DemoStoryLine } from '@/hooks/use-demo-director'
import { cn } from '@/lib/utils'

interface CommentaryScrollProps {
  entries: CommentaryEntry[]
  storyLines?: DemoStoryLine[]
  loading: boolean
  error: string | null
  onRefresh: () => void
}

export function CommentaryScroll({ entries, storyLines = [], loading, error, onRefresh }: CommentaryScrollProps) {
  return (
    <section className="paper-card flex h-[340px] min-h-0 flex-col rounded-xl lg:h-full">
      <header className="flex items-center justify-between border-b border-gold/35 px-4 py-3">
        <div className="flex items-center gap-2">
          <Feather className="h-4 w-4 text-gold-deep" />
          <h2 className="font-display text-lg tracking-wide">说书人手札</h2>
          <span className="rounded-full border border-gold/40 bg-gold/10 px-2 py-0.5 text-[9px] uppercase tracking-[.15em] text-gold-deep">全部发言 · 解说</span>
        </div>
        <button
          type="button"
          onClick={onRefresh}
          disabled={loading}
          className="inline-flex items-center gap-1 rounded-full border border-gold/40 bg-ivory/70 px-2.5 py-1 text-[10px] text-mutedink hover:text-ink disabled:opacity-50"
        >
          <RefreshCw className={cn('h-3 w-3', loading && 'animate-spin')} /> 刷新
        </button>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
        {storyLines.length > 0 && (
          <div className="mb-3 rounded-lg border border-gold/25 bg-ivory/65 px-3 py-2.5">
            <div className="flex items-center justify-between font-code text-[9px] tracking-[.14em] text-gold-deep">
              <span>全部发言与解说</span>
              <span>{storyLines.length} 条</span>
            </div>
            <ol className="mt-2 space-y-1.5">
              {storyLines.map((line, i) => (
                <li key={`story-${i}-${line.who}`} className="flex gap-2 rounded border border-gold/20 bg-ivory/60 px-2 py-1.5 text-[10px] leading-4">
                  <span className="shrink-0 font-code font-semibold text-gold-deep">{line.who}</span>
                  <span className="text-ink/85">{line.text}</span>
                </li>
              ))}
            </ol>
          </div>
        )}

        <div className="flex items-center justify-between font-code text-[9px] tracking-[.14em] text-mutedink">
          <span>AI 解说（全部）</span>
          <span>{entries.length} 条</span>
        </div>
        {entries.length === 0 && !loading && (
          <p className="py-6 text-center text-xs leading-6 text-mutedink">
            说书人尚未开口。<br />点击刷新，让 AI 为当前对局添一段注脚。
          </p>
        )}
        <ol className="mt-2 space-y-3">
          {entries.map((entry) => (
            <li key={entry.id} className="relative rounded-lg border border-gold/25 bg-ivory/60 px-3 py-2.5">
              <div className="flex items-center justify-between gap-2 font-code text-[9px] tracking-wide text-mutedink">
                <span>seq {entry.seq || '—'}</span>
                <span>{new Date(entry.at).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })}</span>
              </div>
              <p className="mt-1.5 font-display text-[13px] leading-6 text-ink">{entry.text}</p>
              {entry.reason && <p className="mt-1 text-[10px] leading-4 text-mutedink">{entry.reason}</p>}
            </li>
          ))}
        </ol>
        {error && <p className="mt-3 rounded border border-crimson/20 bg-crimson/5 px-2 py-1.5 text-[10px] text-crimson">{error}</p>}
        {loading && <p className="mt-3 flex items-center gap-1 text-[10px] text-mutedink"><Sparkles className="h-3 w-3 animate-pulse" /> 说书人正在观察牌桌…</p>}
      </div>
    </section>
  )
}
