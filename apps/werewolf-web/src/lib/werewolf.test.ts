import { describe, expect, it } from 'vitest'
import { phaseHeadline, roleMeta, winnerLabel } from './werewolf'

describe('werewolf metadata', () => {
  it('builds classical night/day headlines', () => {
    expect(phaseHeadline({ phase: 'night', round: 2, finished: false })).toBe('第 2 夜 · 天黑请闭眼')
    expect(phaseHeadline({ phase: 'vote', round: 2, finished: false })).toBe('第 2 日 · 公投')
    expect(phaseHeadline({ phase: 'finished', round: 3, finished: true })).toBe('终局 · 真相大白')
  })

  it('maps roles and winners without leaking unknown roles', () => {
    expect(roleMeta('seer').label).toBe('预言家')
    expect(roleMeta(undefined).label).toBe('未明身份')
    expect(winnerLabel('wolf')).toBe('狼人阵营胜利')
    expect(winnerLabel('good')).toBe('好人阵营胜利')
  })
})
