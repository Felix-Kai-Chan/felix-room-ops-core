import { describe, expect, it } from 'vitest'
import { phaseHeadline, roleMeta, timelineIndex, winnerLabel } from './killer3'

describe('killer3 metadata', () => {
  it('builds case timeline headlines', () => {
    expect(phaseHeadline({ phase: 'night', round: 2, finished: false })).toBe('NIGHT 02 · 杀手 / 警察 / 医生 / 狙击手依次行动')
    expect(phaseHeadline({ phase: 'finished', round: 3, finished: true })).toBe('CASE CLOSED · 档案已封存')
  })

  it('maps roles, timeline and winners', () => {
    expect(roleMeta('police').label).toBe('警察')
    expect(roleMeta(undefined).label).toBe('未公开')
    expect(timelineIndex('vote')).toBe(3)
    expect(winnerLabel('killer')).toBe('杀手阵营胜利')
  })
})
