import { Flag, ShieldAlert } from 'lucide-react'
import type { Action, RoomEvent, View } from '@/lib/types'
import { roleMeta, winnerLabel } from '@/lib/werewolf'
import { cn } from '@/lib/utils'

export interface NightReport {
  round: number
  checks: string[]
  killings: string[]
}

function seatOf(view: View, id: string | undefined): string {
  if (!id) return '—'
  const p = view.players.find((x) => x.id === id)
  return p ? `#${String(p.seat + 1).padStart(2, '0')}` : id.slice(0, 8)
}

function roleOf(view: View, id: string | undefined): string {
  if (!id) return ''
  return view.players.find((x) => x.id === id)?.role ?? ''
}

function latestActions(events: RoomEvent[], round: number, type: string): Action[] {
  const map = new Map<string, Action>()
  for (const ev of [...events].sort((a, b) => a.seq - b.seq)) {
    if (ev.type !== 'action_applied' || ev.round !== round || !ev.action || ev.action.type !== type) continue
    map.set(ev.action.actor_id, ev.action)
  }
  return [...map.values()]
}

function uniqueTop(actions: Action[]): string | undefined {
  const counts = new Map<string, number>()
  for (const action of actions) {
    if (!action.target_id) continue
    counts.set(action.target_id, (counts.get(action.target_id) ?? 0) + 1)
  }
  let max = 0
  let top: string[] = []
  for (const [id, count] of counts) {
    if (count > max) {
      max = count
      top = [id]
    } else if (count === max) {
      top.push(id)
    }
  }
  return top.length === 1 ? top[0] : undefined
}

export function buildNightReports(view: View, events: RoomEvent[]): NightReport[] {
  const rounds = new Set<number>()
  const types = new Set(['wolf_kill', 'seer_check', 'witch_save', 'witch_poison', 'hunter_shoot'])
  for (const ev of events) {
    if (ev.type === 'action_applied' && ev.action && types.has(ev.action.type)) rounds.add(ev.round)
  }
  const reports: NightReport[] = []
  for (const round of [...rounds].sort((a, b) => a - b)) {
    const checks = latestActions(events, round, 'seer_check').map((a) => {
      const target = a.target_id
      const result = roleOf(view, target) === 'wolf' ? '狼人' : '好人'
      return `预言家 ${seatOf(view, a.actor_id)} 查验 ${seatOf(view, target)} → ${result}`
    })
    const killings: string[] = []
    const wolfKills = latestActions(events, round, 'wolf_kill')
    const knifeTarget = uniqueTop(wolfKills)
    const save = latestActions(events, round, 'witch_save')[0]
    const poison = latestActions(events, round, 'witch_poison')[0]
    if (wolfKills.length > 0) {
      if (!knifeTarget) {
        killings.push('狼人刀口：意见分散/空刀，无人出局')
      } else {
        const saved = Boolean(save?.target_id && save.target_id === knifeTarget)
        killings.push(
          saved
            ? `狼人刀口 ${seatOf(view, knifeTarget)} → 被女巫 ${seatOf(view, save?.actor_id)} 解药救下`
            : `狼人刀口 ${seatOf(view, knifeTarget)} → 出局`,
        )
      }
    }
    if (poison?.target_id) {
      killings.push(`女巫 ${seatOf(view, poison.actor_id)} 毒药 ${seatOf(view, poison.target_id)} → 出局`)
    }
    for (const shot of latestActions(events, round, 'hunter_shoot')) {
      if (shot.target_id) killings.push(`猎人 ${seatOf(view, shot.actor_id)} 开枪 ${seatOf(view, shot.target_id)} → 出局`)
    }
    if (checks.length || killings.length) reports.push({ round, checks, killings })
  }
  return reports
}

interface Props {
  view: View
  events: RoomEvent[]
  demoEnded?: boolean
}

export function EndgameReveal({ view, events, demoEnded }: Props) {
  if (!view.finished) return null
  const players = [...view.players].sort((a, b) => a.seat - b.seat)
  const reports = buildNightReports(view, events)
  return (
    <section className="mt-4 overflow-hidden rounded-xl border-2 border-crimson/35 bg-ivory/95 shadow-[0_18px_40px_-30px_rgba(86,58,20,.75)]">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-gold/35 bg-crimson/5 px-4 py-3">
        <div className="flex items-center gap-2">
          <Flag className="h-5 w-5 text-crimson" />
          <h2 className="font-display text-xl tracking-[.12em] text-ink">游戏结束</h2>
          <span className="rounded-full border border-crimson/35 bg-crimson/10 px-2.5 py-0.5 font-code text-[9px] tracking-[.12em] text-crimson">
            {winnerLabel(view.winner) || '对局结束'}
          </span>
          {demoEnded && (
            <span className="rounded-full border border-gold/45 bg-gold/15 px-2.5 py-0.5 font-code text-[9px] tracking-[.12em] text-gold-deep">
              演示结束
            </span>
          )}
        </div>
        <span className="font-code text-[9px] tracking-[.14em] text-mutedink">全部身份已公布</span>
      </header>

      <div className="px-4 py-4">
        <h3 className="font-display text-sm tracking-wide text-ink">所有人身份</h3>
        <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-4 xl:grid-cols-8">
          {players.map((p) => {
            const meta = roleMeta(p.role)
            return (
              <div key={p.id} className={cn('rounded-lg border px-2.5 py-2', p.alive ? 'border-gold/35 bg-ivory/70' : 'border-crimson/25 bg-parchment/60 opacity-85')}>
                <div className="flex items-center justify-between gap-1 font-code text-[9px] text-mutedink">
                  <span>#{String(p.seat + 1).padStart(2, '0')}</span>
                  <span className={p.alive ? 'text-inkblue' : 'text-crimson'}>{p.alive ? '存活' : '出局'}</span>
                </div>
                <div className="mt-1 truncate font-display text-sm text-ink">{meta.label}</div>
                <div className="font-code text-[8px] tracking-[.1em] text-mutedink">{meta.english}</div>
              </div>
            )
          })}
        </div>

        <div className="mt-4 border-t border-gold/25 pt-3">
          <div className="flex items-center gap-2">
            <ShieldAlert className="h-4 w-4 text-gold-deep" />
            <h3 className="font-display text-sm tracking-wide text-ink">每晚验人与击杀结果</h3>
          </div>
          {reports.length === 0 ? (
            <p className="mt-2 text-[11px] text-mutedink">本局没有可整理的夜间记录。</p>
          ) : (
            <div className="mt-2 grid gap-2 lg:grid-cols-2">
              {reports.map((report) => (
                <div key={report.round} className="rounded-lg border border-gold/30 bg-ivory/60 px-3 py-2">
                  <div className="font-code text-[9px] tracking-[.14em] text-gold-deep">ROUND {report.round}</div>
                  <div className="mt-1 space-y-1 text-[11px] leading-5 text-ink">
                    {report.killings.map((line, i) => <div key={`k-${i}`}>{line}</div>)}
                    {report.checks.map((line, i) => <div key={`c-${i}`} className="text-mutedink">{line}</div>)}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </section>
  )
}
