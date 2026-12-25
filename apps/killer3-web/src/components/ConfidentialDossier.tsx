import { ChevronDown, FileLock2, LockKeyhole, Users } from 'lucide-react'
import type { Identity, View } from '@/lib/types'
import { seatTag } from '@/lib/format'
import { roleMeta } from '@/lib/killer3'

function intel(view: View): { label: string; value: string }[] {
  const p = view.private ?? {}
  const out: { label: string; value: string }[] = []
  if (Array.isArray(p.teammates) && p.teammates.length > 0) {
    out.push({ label: '同伙档案', value: p.teammates.map((id) => seatTag(view.players, String(id))).join(' / ') })
  }
  if (p.checks && typeof p.checks === 'object' && !Array.isArray(p.checks)) {
    for (const [target, isKiller] of Object.entries(p.checks as Record<string, unknown>)) {
      out.push({ label: `查验 ${seatTag(view.players, target)}`, value: isKiller === true ? '确认杀手' : '非杀手' })
    }
  }
  if (p.empty_shots && typeof p.empty_shots === 'object') {
    for (const [target, count] of Object.entries(p.empty_shots as Record<string, unknown>)) {
      out.push({ label: `空针 ${seatTag(view.players, target)}`, value: `${count} 次` })
    }
  }
  if (typeof p.bullets_left === 'number') {
    out.push({ label: '剩余子弹', value: p.bullets_left < 0 ? '无限' : `${p.bullets_left} 发` })
  }
  return out
}

interface DossierCardProps {
  view: View
  identities: Identity[]
  activeSeat: number
  busy: boolean
  onSwitch: (seat: number) => void
}

export function ConfidentialDossier({ view, identities, activeSeat, busy, onSwitch }: DossierCardProps) {
  const meta = roleMeta(view.viewer?.role)
  const entries = intel(view)
  return (
    <details open className="paper-card group">
      <summary className="flex cursor-pointer list-none items-center justify-between gap-2 border-b border-mutedink/30 px-4 py-3">
        <div className="flex items-center gap-2">
          <FileLock2 className="h-4 w-4 text-crimson" />
          <h2 className="font-display text-sm tracking-wide">机密卷宗</h2>
          <span className="font-code text-[8px] tracking-[.16em] text-mutedink">CONFIDENTIAL</span>
        </div>
        <ChevronDown className="h-4 w-4 text-mutedink transition group-open:rotate-180" />
      </summary>

      <div className="space-y-3 px-4 py-3">
        {identities.length > 1 && (
          <label className="flex items-center justify-between gap-2 border border-mutedink/30 bg-parchment/55 px-2 py-1.5">
            <span className="flex items-center gap-1 font-code text-[9px] text-mutedink"><Users className="h-3 w-3" /> 演示视角</span>
            <select
              value={activeSeat}
              onChange={(e) => onSwitch(Number(e.target.value))}
              disabled={busy}
              className="border border-mutedink/40 bg-ivory px-2 py-1 font-code text-[10px] text-ink outline-none disabled:opacity-50"
            >
              {identities.map((identity, i) => (
                <option key={identity.playerId} value={i}>SEAT {String(i + 1).padStart(2, '0')}</option>
              ))}
            </select>
          </label>
        )}

        <div className="flex items-center gap-3 border border-mutedink/30 px-3 py-2.5" style={{ borderLeft: `5px solid ${meta.accent}` }}>
          <span className="flex h-10 w-10 shrink-0 items-center justify-center border border-mutedink/40 font-display text-lg" style={{ color: meta.accent }}>
            {meta.glyph}
          </span>
          <div className="min-w-0">
            <div className="font-display text-base" style={{ color: meta.accent }}>
              {meta.label} <span className="font-code text-[8px] font-normal tracking-[.12em] text-mutedink">{meta.english}</span>
            </div>
            <p className="truncate text-[10px] text-mutedink">{meta.blurb}</p>
          </div>
          <span className="ml-auto font-code text-[9px] text-mutedink">{seatTag(view.players, view.viewer?.id)}</span>
        </div>

        {entries.length > 0 ? (
          <dl className="grid grid-cols-2 gap-2">
            {entries.map((e) => (
              <div key={e.label} className="border border-mutedink/25 bg-ivory/70 px-2 py-1.5">
                <dt className="font-code text-[8px] tracking-wide text-mutedink">{e.label}</dt>
                <dd className="mt-0.5 text-[11px] font-semibold text-ink">{e.value}</dd>
              </div>
            ))}
          </dl>
        ) : (
          <p className="flex items-center gap-1 border border-dashed border-mutedink/30 px-2 py-2 text-[10px] text-mutedink">
            <LockKeyhole className="h-3 w-3" /> 当前视角暂无额外夜间情报。
          </p>
        )}
        <p className="font-code text-[8px] leading-4 text-mutedink/65">仅展示当前 PlayerView 私有字段；切换视角会重新鉴权并重连事件流。</p>
      </div>
    </details>
  )
}
