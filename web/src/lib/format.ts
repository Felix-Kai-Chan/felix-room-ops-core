import type { RoomEvent, View } from './types'

export type BadgeVariant =
  | 'default'
  | 'secondary'
  | 'outline'
  | 'destructive'
  | 'success'
  | 'warning'
  | 'info'
  | 'muted'
  | 'violet'
  | 'orange'

export interface ViewerActionSpec {
  type: string
  label: string
  hint: string
  /** Candidate filter for the target picker. */
  targetMode: 'alive' | 'alive-other' | 'pk' | 'wolf-target'
  variant?: 'default' | 'destructive' | 'outline' | 'secondary'
}

export const RULESETS = [
  {
    id: 'killer3',
    name: '杀手 3.0',
    tagline: '杀手 · 警察 · 医生 · 狙击手',
    detail: '夜间多角色行动，白天投票放逐；支持自刀、空针与狙击子弹。',
    minSeats: 4,
  },
  {
    id: 'werewolf',
    name: '狼人杀 · 预女猎白',
    tagline: '狼人 · 预言家 · 女巫 · 猎人 · 白痴',
    detail: '经典 12 人板子，人数不足时按默认配额自动补齐村民。',
    minSeats: 6,
  },
] as const

const PHASE_LABELS: Record<string, string> = {
  night: '夜晚',
  announce: '公布',
  last_words: '遗言',
  speech: '发言',
  vote: '投票',
  vote_pk: '平票 PK',
  check_winner: '结算',
  hunter_shoot: '猎人开枪',
  finished: '结束',
}

const ROLE_META: Record<string, { label: string; variant: BadgeVariant }> = {
  killer: { label: '杀手', variant: 'destructive' },
  wolf: { label: '狼人', variant: 'destructive' },
  police: { label: '警察', variant: 'info' },
  seer: { label: '预言家', variant: 'info' },
  doctor: { label: '医生', variant: 'success' },
  witch: { label: '女巫', variant: 'success' },
  sniper: { label: '狙击手', variant: 'violet' },
  hunter: { label: '猎人', variant: 'orange' },
  idiot: { label: '白痴', variant: 'warning' },
  civilian: { label: '平民', variant: 'muted' },
  villager: { label: '村民', variant: 'muted' },
}

const ACTION_LABELS: Record<string, string> = {
  night_kill: '杀手击杀',
  police_check: '警察查验',
  doctor_heal: '医生救治',
  sniper_shoot: '狙击开枪',
  vote: '投票',
  wolf_kill: '狼人袭击',
  seer_check: '预言家查验',
  witch_save: '女巫使用解药',
  witch_poison: '女巫使用毒药',
  hunter_shoot: '猎人开枪',
}

const FACTION_LABELS: Record<string, string> = {
  killer: '杀手阵营',
  village: '好人阵营',
  wolf: '狼人阵营',
  good: '好人阵营',
}

const CHANNEL_META: Record<string, { label: string; variant: BadgeVariant }> = {
  public: { label: 'PUBLIC', variant: 'muted' },
  mafia: { label: 'MAFIA', variant: 'destructive' },
  police: { label: 'POLICE', variant: 'info' },
}

export function phaseLabel(phase: string | undefined | null): string {
  if (!phase) return '—'
  return PHASE_LABELS[phase] ?? phase
}

export function ruleSetLabel(id: string | undefined | null): string {
  return RULESETS.find((r) => r.id === id)?.name ?? (id ?? '—')
}

export function roleMeta(role: string | undefined | null): { label: string; variant: BadgeVariant } {
  if (!role) return { label: '身份隐藏', variant: 'outline' }
  return ROLE_META[role] ?? { label: role, variant: 'muted' }
}

export function actionLabel(type: string | undefined | null): string {
  if (!type) return '未知动作'
  return ACTION_LABELS[type] ?? type
}

export function factionLabel(faction: string | undefined | null): string {
  if (!faction) return '—'
  return FACTION_LABELS[faction] ?? faction
}

export function channelMeta(channel: string | undefined | null): { label: string; variant: BadgeVariant } {
  return CHANNEL_META[channel ?? 'public'] ?? { label: String(channel).toUpperCase(), variant: 'muted' }
}

/** Which event-stream tab an event belongs to. */
export function channelOfEvent(ev: Pick<RoomEvent, 'type' | 'action'>): 'public' | 'mafia' | 'police' {
  if (ev.type !== 'action_applied' || !ev.action) return 'public'
  switch (ev.action.type) {
    case 'police_check':
    case 'seer_check':
      return 'police'
    case 'night_kill':
    case 'wolf_kill':
    case 'doctor_heal':
    case 'sniper_shoot':
    case 'witch_save':
    case 'witch_poison':
      return 'mafia'
    case 'vote':
    case 'hunter_shoot':
    default:
      return 'public'
  }
}

/** Seat tag like "#03" for an id, using the current roster for seat lookup. */
export function seatTag(players: { id: string; seat: number }[] | undefined, id: string | undefined): string {
  if (!id) return '—'
  const p = players?.find((x) => x.id === id)
  return p ? `#${String(p.seat + 1).padStart(2, '0')}` : id.slice(0, 10)
}

export interface FormattedEvent {
  title: string
  detail: string
  actor?: string
  target?: string
  actionType?: string
  tone: BadgeVariant
}

export function formatEvent(ev: RoomEvent, players?: { id: string; seat: number }[]): FormattedEvent {
  if (ev.type === 'game_started') {
    return { title: '对局开始', detail: `进入第 ${ev.round} 轮 · ${phaseLabel(ev.phase)}`, tone: 'muted' }
  }
  if (ev.type === 'phase_advanced') {
    const from = phaseLabel(ev.from)
    const to = phaseLabel(ev.phase)
    const finish = ev.finished ? ` · ${factionLabel(ev.winner)}获胜` : ''
    return {
      title: ev.from ? `阶段推进 ${from} → ${to}` : `阶段推进 → ${to}`,
      detail: `R${ev.round}${finish}`,
      tone: ev.finished ? 'success' : 'muted',
    }
  }
  if (ev.type === 'action_applied' && ev.action) {
    const actor = seatTag(players, ev.action.actor_id)
    const target = seatTag(players, ev.action.target_id)
    const tone: BadgeVariant =
      ev.action.type === 'night_kill' || ev.action.type === 'wolf_kill' || ev.action.type === 'witch_poison'
        ? 'destructive'
        : ev.action.type === 'police_check' || ev.action.type === 'seer_check'
          ? 'info'
          : ev.action.type === 'vote'
            ? 'warning'
            : 'muted'
    return {
      title: actionLabel(ev.action.type),
      detail: `${actor} → ${target}`,
      actor,
      target,
      actionType: ev.action.type,
      tone,
    }
  }
  return { title: ev.type, detail: `R${ev.round} · ${phaseLabel(ev.phase)}`, tone: 'muted' }
}

/** Actions the active viewer can perform in the current phase (server still validates). */
export function availableActions(view: View | null): ViewerActionSpec[] {
  if (!view || view.finished) return []
  const role = view.viewer?.role
  const phase = view.phase

  if (view.rule_set === 'killer3') {
    if (!view.viewer?.alive) return []
    if (phase === 'night') {
      switch (role) {
        case 'killer':
          return [{ type: 'night_kill', label: '击杀', hint: '选择今晚的击杀目标（允许自刀）', targetMode: 'alive', variant: 'destructive' }]
        case 'police':
          return [{ type: 'police_check', label: '查验', hint: '查验一名其他玩家的阵营', targetMode: 'alive-other', variant: 'outline' }]
        case 'doctor':
          return [{ type: 'doctor_heal', label: '救治', hint: '选择今晚的救治目标', targetMode: 'alive', variant: 'outline' }]
        case 'sniper':
          return [{ type: 'sniper_shoot', label: '狙击', hint: '消耗子弹狙击一名其他玩家', targetMode: 'alive-other', variant: 'outline' }]
      }
    }
    if (phase === 'vote' || phase === 'vote_pk') {
      return [
        {
          type: 'vote',
          label: phase === 'vote_pk' ? 'PK 投票' : '投票',
          hint: phase === 'vote_pk' ? '只能在 PK 候选中投票' : '选择要放逐的玩家',
          targetMode: phase === 'vote_pk' ? 'pk' : 'alive-other',
          variant: 'secondary',
        },
      ]
    }
    return []
  }

  if (view.rule_set === 'werewolf') {
    if (phase === 'hunter_shoot') {
      if (role === 'hunter' && view.private?.can_shoot === true) {
        return [
          {
            type: 'hunter_shoot',
            label: '猎人开枪',
            hint: '选择一名其他玩家带走',
            targetMode: 'alive-other',
            variant: 'destructive',
          },
        ]
      }
      return []
    }
    if (!view.viewer?.alive) return []
    if (phase === 'night') {
      switch (role) {
        case 'wolf':
          return [{ type: 'wolf_kill', label: '狼刀', hint: '选择今晚的袭击目标', targetMode: 'alive', variant: 'destructive' }]
        case 'seer':
          return [{ type: 'seer_check', label: '查验', hint: '查验一名其他玩家的阵营', targetMode: 'alive-other', variant: 'outline' }]
        case 'witch': {
          const acts: ViewerActionSpec[] = []
          const antidoteLeft = view.private?.antidote_left !== false
          const poisonLeft = view.private?.poison_left !== false
          if (antidoteLeft && typeof view.private?.wolf_target === 'string' && view.private.wolf_target) {
            acts.push({ type: 'witch_save', label: '使用解药', hint: '只能对今晚被袭击的玩家使用解药', targetMode: 'wolf-target', variant: 'outline' })
          }
          if (poisonLeft) {
            acts.push({ type: 'witch_poison', label: '使用毒药', hint: '选择一名玩家下毒（不能毒自己）', targetMode: 'alive-other', variant: 'destructive' })
          }
          return acts
        }
      }
      return []
    }
    if (phase === 'vote' || phase === 'vote_pk') {
      return [
        {
          type: 'vote',
          label: phase === 'vote_pk' ? 'PK 投票' : '投票',
          hint: phase === 'vote_pk' ? '只能在 PK 候选中投票' : '选择要放逐的玩家',
          targetMode: phase === 'vote_pk' ? 'pk' : 'alive-other',
          variant: 'secondary',
        },
      ]
    }
  }
  return []
}

/** Candidate targets for a viewer action, using only info present in the viewer's projection. */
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
    case 'wolf-target': {
      const target = typeof view.private?.wolf_target === 'string' ? view.private.wolf_target : ''
      return players.filter((p) => p.id === target)
    }
    default:
      return []
  }
}

export function viewerTag(view: View | null): string {
  if (!view?.viewer) return '—'
  return `Seat ${view.viewer.seat + 1}`
}
