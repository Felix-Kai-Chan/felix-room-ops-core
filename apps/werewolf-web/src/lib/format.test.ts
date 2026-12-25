import { describe, expect, it } from 'vitest'
import { actionTargets, availableActions } from './format'
import type { View } from './types'

function view(overrides: Partial<View> = {}): View {
  return {
    room_id: 'r1',
    rule_set: 'werewolf',
    phase: 'night',
    round: 1,
    finished: false,
    viewer_id: 'p1',
    viewer: { id: 'p1', seat: 0, alive: true, role: 'wolf' },
    players: [
      { id: 'p1', seat: 0, alive: true, role: 'wolf' },
      { id: 'p2', seat: 1, alive: true },
      { id: 'p3', seat: 2, alive: false },
    ],
    channel: 'public',
    info: {},
    private: {},
    ...overrides,
  }
}

describe('availableActions', () => {
  it('maps wolf night action', () => {
    expect(availableActions(view())).toMatchObject([{ type: 'wolf_kill', targetMode: 'alive' }])
  })

  it('maps seer and vote actions', () => {
    const seer = view({ viewer: { id: 'p1', seat: 0, alive: true, role: 'seer' } })
    expect(availableActions(seer)).toMatchObject([{ type: 'seer_check' }])
    expect(availableActions({ ...seer, phase: 'vote' })).toMatchObject([{ type: 'vote' }])
  })

  it('only exposes witch save when a wolf target exists', () => {
    const witch = view({ viewer: { id: 'p1', seat: 0, alive: true, role: 'witch' }, private: { antidote_left: true, poison_left: true } })
    expect(availableActions(witch).map((a) => a.type)).toEqual(['witch_poison'])
    expect(availableActions({ ...witch, private: { ...witch.private, wolf_target: 'p2' } }).map((a) => a.type)).toEqual([
      'witch_save',
      'witch_poison',
    ])
  })

  it('respects hunter can_shoot and finished state', () => {
    const hunter = view({ phase: 'hunter_shoot', viewer: { id: 'p1', seat: 0, alive: false, role: 'hunter' }, private: { can_shoot: true } })
    expect(availableActions(hunter)).toMatchObject([{ type: 'hunter_shoot' }])
    expect(availableActions({ ...hunter, finished: true })).toEqual([])
  })
})

describe('actionTargets', () => {
  it('filters dead players, self and wolf target', () => {
    const v = view()
    expect(actionTargets(v, 0, { type: 'wolf_kill', label: '', hint: '', targetMode: 'alive' }).map((p) => p.id)).toEqual(['p1', 'p2'])
    expect(actionTargets(v, 0, { type: 'vote', label: '', hint: '', targetMode: 'alive-other' }).map((p) => p.id)).toEqual(['p2'])
    expect(actionTargets({ ...v, private: { wolf_target: 'p2' } }, 0, { type: 'witch_save', label: '', hint: '', targetMode: 'wolf-target' }).map((p) => p.id)).toEqual(['p2'])
  })
})
