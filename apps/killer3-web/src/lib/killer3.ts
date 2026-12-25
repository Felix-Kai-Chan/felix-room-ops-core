import type { View } from './types'
import { APP_CONFIG } from './config'

export const KILLER3_RULESET = APP_CONFIG.ruleset
export const KILLER3_NAME = '杀手 3.0 · 警匪档案'

export type Faction = 'killer' | 'village' | 'special' | 'unknown'

export interface RoleMeta {
  label: string
  english: string
  faction: Faction
  accent: string
  glyph: string
  blurb: string
}

export const ROLES: Record<string, RoleMeta> = {
  killer: { label: '杀手', english: 'KILLER', faction: 'killer', accent: '#9B2226', glyph: '刃', blurb: '夜间行动，抹去档案上的名字。' },
  police: { label: '警察', english: 'POLICE', faction: 'special', accent: '#1D4E89', glyph: '徽', blurb: '每夜查验一人，确认其是否为杀手。' },
  doctor: { label: '医生', english: 'DOCTOR', faction: 'special', accent: '#2E7D6B', glyph: '医', blurb: '选择一人救治，也可对自己使用。' },
  sniper: { label: '狙击手', english: 'SNIPER', faction: 'special', accent: '#A67C52', glyph: '镜', blurb: '有限子弹，远程清除目标。' },
  civilian: { label: '平民', english: 'CIVILIAN', faction: 'village', accent: '#6B6258', glyph: '民', blurb: '没有夜间能力，只有投票与判断。' },
}

export const UNKNOWN_ROLE: RoleMeta = {
  label: '未公开',
  english: 'SEALED',
  faction: 'unknown',
  accent: '#857B6E',
  glyph: '？',
  blurb: '档案尚未解密。',
}

export function roleMeta(role?: string | null): RoleMeta {
  return (role && ROLES[role]) || UNKNOWN_ROLE
}

export const PHASES: Record<string, { title: string; hint: string; night: boolean; short: string }> = {
  night: { title: '夜间行动', hint: '杀手 / 警察 / 医生 / 狙击手依次行动', night: true, short: 'NIGHT' },
  announce: { title: '天亮通报', hint: '公布昨夜档案变动', night: false, short: 'ANNOUNCE' },
  last_words: { title: '遗言', hint: '留下最后一份口供', night: false, short: 'STATEMENT' },
  speech: { title: '发言', hint: '依次陈述，交叉比对证词', night: false, short: 'SPEECH' },
  vote: { title: '投票', hint: '投出你怀疑的嫌疑人', night: false, short: 'VOTE' },
  vote_pk: { title: '加时投票', hint: '平票候选人再次对决', night: false, short: 'RUNOFF' },
  check_winner: { title: '结案', hint: '统计阵营胜负', night: false, short: 'VERDICT' },
  finished: { title: '结案', hint: '档案已经封存', night: false, short: 'CLOSED' },
}

export function phaseMeta(phase?: string | null) {
  return (phase && PHASES[phase]) || { title: phase ?? '准备中', hint: '', night: false, short: 'OPEN' }
}

export function phaseHeadline(view: Pick<View, 'phase' | 'round' | 'finished'>): string {
  if (view.finished) return 'CASE CLOSED · 档案已封存'
  const prefix = view.phase === 'night' ? 'NIGHT' : 'DAY'
  return `${prefix} ${String(view.round).padStart(2, '0')} · ${phaseMeta(view.phase).hint}`
}

export function winnerLabel(winner?: string | null): string {
  if (!winner) return ''
  if (winner === 'killer') return '杀手阵营胜利'
  if (winner === 'village' || winner === 'good') return '好人阵营胜利'
  return winner
}

export const TIMELINE = ['night', 'announce', 'speech', 'vote', 'check_winner']

export function timelineIndex(phase?: string | null): number {
  if (phase === 'vote_pk') return 3
  if (phase === 'last_words') return phase === 'last_words' ? 2 : 0
  const index = TIMELINE.indexOf(phase ?? '')
  return index < 0 ? 0 : index
}
