import type { RoomEvent, View } from './types'
import { APP_CONFIG } from './config'
import { PHASES } from './killer3'

export type BadgeVariant = 'default' | 'secondary' | 'outline' | 'destructive' | 'success' | 'warning' | 'info' | 'muted' | 'violet' | 'orange'

export interface ViewerActionSpec {
  type: string
  label: string
  hint: string
  targetMode: 'alive' | 'alive-other' | 'pk'
  variant?: 'default' | 'destructive' | 'outline' | 'secondary'
}

const ACTION_LABELS: Record<string, string> = {
  night_kill: '杀手行动',
  police_check: '警察查验',
  doctor_heal: '医生救治',
  sniper_shoot: '狙击开枪',
  vote: '投票',
}

const FACTION_LABELS: Record<string, string> = {
  killer: '杀手阵营',
  village: '好人阵营',
}

export function phaseLabel(phase: string | undefined | null): string {
  if (!phase) return '—'
  return PHASES[phase]?.title ?? phase
}

export function actionLabel(type: string | undefined | null): string {
  if (!type) return '未知动作'
  return ACTION_LABELS[type] ?? type
}

export function factionLabel(faction: string | undefined | null): string {
  if (!faction) return '—'
  return FACTION_LABELS[faction] ?? faction
}

export function seatTag(players: { id: string; seat: number }[] | undefined, id: string | undefined): string {
  if (!id) return '—'
  const p = players?.find((x) => x.id === id)
  return p ? `#${String(p.seat + 1).padStart(2, '0')}` : id.slice(0, 10)
}

export interface FormattedEvent {
  title: string
  detail: string
  tone: BadgeVariant
}

export function formatEvent(ev: RoomEvent, players?: { id: string; seat: number }[]): FormattedEvent {
  if (ev.type === 'game_started') {
    return { title: '案件建档', detail: `进入第 ${ev.round} 轮 · ${phaseLabel(ev.phase)}`, tone: 'muted' }
  }
  if (ev.type === 'phase_advanced') {
    const from = phaseLabel(ev.from)
    const to = phaseLabel(ev.phase)
    const finish = ev.finished ? ` · ${factionLabel(ev.winner)}获胜` : ''
    return { title: ev.from ? `${from} → ${to}` : `进入 ${to}`, detail: `R${ev.round}${finish}`, tone: ev.finished ? 'success' : 'muted' }
  }
  if (ev.type === 'action_applied' && ev.action) {
    const type = ev.action.type
    const tone: BadgeVariant = type === 'night_kill' ? 'destructive' : type === 'police_check' ? 'info' : type === 'vote' ? 'warning' : 'muted'
    return {
      title: actionLabel(type),
      detail: `${seatTag(players, ev.action.actor_id)} → ${seatTag(players, ev.action.target_id)}`,
      tone,
    }
  }
  return { title: ev.type, detail: `R${ev.round} · ${phaseLabel(ev.phase)}`, tone: 'muted' }
}

/** Actions the current viewer can perform; the server remains authoritative. */
export function availableActions(view: View | null): ViewerActionSpec[] {
  if (!view || view.finished) return []
  if (view.rule_set !== APP_CONFIG.ruleset) return []
  if (!view.viewer?.alive) return []
  const role = view.viewer.role
  const phase = view.phase

  if (phase === 'night') {
    switch (role) {
      case 'killer':
        return [{ type: 'night_kill', label: '选择目标', hint: '选择今晚要抹去的档案（允许自刀）', targetMode: 'alive', variant: 'destructive' }]
      case 'police':
        return [{ type: 'police_check', label: '查验档案', hint: '确认一名其他玩家是否为杀手', targetMode: 'alive-other', variant: 'outline' }]
      case 'doctor':
        return [{ type: 'doctor_heal', label: '执行救治', hint: '选择今晚的救治目标', targetMode: 'alive', variant: 'outline' }]
      case 'sniper':
        if (view.private?.bullets_left === 0) return []
        return [{ type: 'sniper_shoot', label: '狙击', hint: '消耗子弹狙击一名其他玩家', targetMode: 'alive-other', variant: 'destructive' }]
      default:
        return []
    }
  }

  if (phase === 'vote' || phase === 'vote_pk') {
    return [
      {
        type: 'vote',
        label: phase === 'vote_pk' ? '加时投票' : '投票',
        hint: phase === 'vote_pk' ? '只能在平票候选中投票' : '选择要淘汰的嫌疑人',
        targetMode: phase === 'vote_pk' ? 'pk' : 'alive-other',
        variant: 'secondary',
      },
    ]
  }
  return []
}

export function actionTargets(view: View, actorSeat: number, spec: ViewerActionSpec): { id: string; seat: number; alive: boolean }[] {
  const players = view.players ?? []
  const me = players.find((p) => p.seat === actorSeat)
  switch (spec.targetMode) {
    case 'alive':
      return players.filter((p) => p.alive)
    case 'alive-other':
      return players.filter((p) => p.alive && p.id !== me?.id)
    case 'pk': {
      const cands = Array.isArray(view.info?.pk_candidates) ? (view.info.pk_candidates as string[]) : []
      const pool = players.filter((p) => p.alive && p.id !== me?.id)
      if (!cands.length) return pool
      return pool.filter((p) => cands.includes(p.id))
    }
    default:
      return []
  }
}
