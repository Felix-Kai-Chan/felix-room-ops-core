import { Eye, LockKeyhole } from 'lucide-react'
import type { View } from '@/lib/types'
import { seatTag } from '@/lib/format'
import { roleMeta } from '@/lib/werewolf'

function privateEntries(view: View): { label: string; value: string }[] {
  const p = view.private ?? {}
  const out: { label: string; value: string }[] = []
  if (Array.isArray(p.teammates) && p.teammates.length > 0) {
    out.push({ label: '狼队友', value: p.teammates.map((id) => seatTag(view.players, String(id))).join(' / ') })
  }
  if (typeof p.wolf_target === 'string' && p.wolf_target) out.push({ label: '今夜狼刀', value: seatTag(view.players, p.wolf_target) })
  if (typeof p.antidote_left === 'boolean') out.push({ label: '解药', value: p.antidote_left ? '尚余一瓶' : '已用尽' })
  if (typeof p.poison_left === 'boolean') out.push({ label: '毒药', value: p.poison_left ? '尚余一瓶' : '已用尽' })
  if (typeof p.can_shoot === 'boolean') out.push({ label: '猎人开枪', value: p.can_shoot ? '可以开枪' : '不可开枪' })
  if (p.checks && typeof p.checks === 'object') {
    for (const [target, isWolf] of Object.entries(p.checks as Record<string, unknown>)) {
      out.push({ label: `查验 ${seatTag(view.players, target)}`, value: isWolf === true ? '狼人' : '好人' })
    }
  }
  return out
}

export function PrivateIntel({ view }: { view: View }) {
  const meta = roleMeta(view.viewer?.role)
  const entries = privateEntries(view)
  return (
    <section className="paper-card rounded-xl px-4 py-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <LockKeyhole className="h-4 w-4" style={{ color: meta.accent }} />
          <h2 className="font-display text-base tracking-wide">私密情报</h2>
        </div>
        <span className="font-code text-[9px] text-mutedink">ONLY YOUR VIEW</span>
      </div>
      <div className="mt-3 flex items-center gap-3 rounded-lg border px-3 py-2.5" style={{ borderColor: meta.accent + '55', background: meta.accent + '0D' }}>
        <span className="flex h-10 w-10 items-center justify-center rounded-full border font-display text-xl" style={{ borderColor: meta.accent + '66', color: meta.accent }}>
          {meta.glyph}
        </span>
        <div className="min-w-0">
          <div className="font-display text-base" style={{ color: meta.accent }}>{meta.label} <span className="font-code text-[9px] text-mutedink">{meta.english}</span></div>
          <p className="truncate text-[10px] text-mutedink">{meta.blurb}</p>
        </div>
        <span className="ml-auto font-code text-[10px] text-mutedink">{seatTag(view.players, view.viewer?.id)}</span>
      </div>
      {entries.length > 0 ? (
        <dl className="mt-2 grid grid-cols-2 gap-2">
          {entries.map((e) => (
            <div key={e.label} className="rounded-md border border-gold/25 bg-ivory/55 px-2 py-1.5">
              <dt className="text-[9px] text-mutedink">{e.label}</dt>
              <dd className="mt-0.5 text-[11px] font-medium text-ink">{e.value}</dd>
            </div>
          ))}
        </dl>
      ) : (
        <p className="mt-2 flex items-center gap-1 text-[10px] text-mutedink"><Eye className="h-3 w-3" /> 当前没有额外私密情报。</p>
      )}
    </section>
  )
}
