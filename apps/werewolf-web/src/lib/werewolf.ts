import type { View } from './types'
import { APP_CONFIG } from './config'

export const WEREWOLF_RULESET = APP_CONFIG.ruleset
export const WEREWOLF_NAME = '狼人杀 · 预女猎白'

export type Faction = 'wolf' | 'good' | 'special' | 'unknown'

export interface RoleMeta {
  label: string
  english: string
  faction: Faction
  accent: string
  glyph: string
  blurb: string
}

export const ROLES: Record<string, RoleMeta> = {
  wolf: { label: '狼人', english: 'WEREWOLF', faction: 'wolf', accent: '#A63A3A', glyph: '狼', blurb: '夜幕中睁眼，选择今夜的猎物。' },
  seer: { label: '预言家', english: 'SEER', faction: 'special', accent: '#2B4C7E', glyph: '眼', blurb: '每夜查验一人，辨别善恶。' },
  witch: { label: '女巫', english: 'WITCH', faction: 'special', accent: '#2B4C7E', glyph: '药', blurb: '一瓶解药，一瓶毒药，只此一生。' },
  hunter: { label: '猎人', english: 'HUNTER', faction: 'special', accent: '#2B4C7E', glyph: '枪', blurb: '倒下之时，可带走一人。' },
  idiot: { label: '白痴', english: 'IDIOT', faction: 'special', accent: '#2B4C7E', glyph: '牌', blurb: '被放逐时翻牌免死，但失去投票权。' },
  villager: { label: '平民', english: 'VILLAGER', faction: 'good', accent: '#8A6A32', glyph: '民', blurb: '没有技能，只有一双看透谎言的眼睛。' },
}

export const UNKNOWN_ROLE: RoleMeta = {
  label: '未明身份',
  english: 'UNKNOWN',
  faction: 'unknown',
  accent: '#8A7A63',
  glyph: '？',
  blurb: '身份尚未公开。',
}

export function roleMeta(role?: string | null): RoleMeta {
  return (role && ROLES[role]) || UNKNOWN_ROLE
}

export const PHASES: Record<string, { title: string; hint: string; night: boolean }> = {
  night: { title: '天黑请闭眼', hint: '夜幕降临，各角色依次行动', night: true },
  announce: { title: '天亮了', hint: '公布昨夜的结果', night: false },
  hunter_shoot: { title: '猎人开枪', hint: '猎人倒下前最后的抉择', night: false },
  last_words: { title: '遗言', hint: '留下最后的线索', night: false },
  speech: { title: '发言', hint: '依次陈述，辨明真伪', night: false },
  vote: { title: '公投', hint: '投出你怀疑的人', night: false },
  vote_pk: { title: '平票对决', hint: '平票候选人再次发言后投票', night: false },
  check_winner: { title: '结算', hint: '判定阵营胜负', night: false },
  finished: { title: '终局', hint: '故事已经落幕', night: false },
}

export function phaseMeta(phase?: string | null) {
  return (phase && PHASES[phase]) || { title: phase ?? '准备中', hint: '', night: false }
}

export function phaseHeadline(view: Pick<View, 'phase' | 'round' | 'finished'>): string {
  if (view.finished) return '终局 · 真相大白'
  const night = view.phase === 'night' ? '第 ' + view.round + ' 夜' : '第 ' + view.round + ' 日'
  return night + ' · ' + phaseMeta(view.phase).title
}

export function winnerLabel(winner?: string | null): string {
  if (!winner) return ''
  if (winner === 'wolf') return '狼人阵营胜利'
  if (winner === 'good' || winner === 'village') return '好人阵营胜利'
  return winner
}
