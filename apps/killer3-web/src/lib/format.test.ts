import { describe, expect, it } from 'vitest'
import { actionTargets, availableActions } from './format'
import type { View } from './types'

function view(overrides: Partial<View> = {}): View {
  return {
    room_id: 'r1',
    rule_set: 'killer3',
    phase: 'night',
    round: 1,
    finished: false,
    viewer_id: 'p1',
    viewer: { id: 'p1', seat: 0, alive: true, role: 'killer' },
    players: [
      { id: 'p1', seat: 0, alive: true, role: 'killer' },
      { id: 'p2', seat: 1, alive: true },
      { id: 'p3', seat: 2, alive: false },
    ],
    channel: 'public',
    info: {},
    private: {},
    ...overrides,
  }
}

describe('killer3 availableActions', () => {
  it('maps killer and police night actions', () => {
    expect(availableActions(view())).toMatchObject([{ type: 'night_kill', targetMode: 'alive' }])
    const police = view({ viewer: { id: 'p1', seat: 0, alive: true, role: 'police' } })
    expect(availableActions(police)).toMatchObject([{ type: 'police_check', targetMode: 'alive-other' }])
  })

  it('maps doctor, sniper and vote', () => {
    const doctor = view({ viewer: { id: 'p1', seat: 0, alive: true, role: 'doctor' } })
    expect(availableActions(doctor)).toMatchObject([{ type: 'doctor_heal', targetMode: 'alive' }])
    const sniper = view({ viewer: { id: 'p1', seat: 0, alive: true, role: 'sniper' }, private: { bullets_left: 1 } })
    expect(availableActions(sniper)).toMatchObject([{ type: 'sniper_shoot' }])
    expect(availableActions({ ...sniper, private: { bullets_left: 0 } })).toEqual([])
    expect(availableActions({ ...doctor, phase: 'vote' })).toMatchObject([{ type: 'vote' }])
  })

  it('blocks dead and finished viewers', () => {
    expect(availableActions(view({ viewer: { id: 'p1', seat: 0, alive: false, role: 'killer' } }))).toEqual([])
    expect(availableActions(view({ finished: true }))).toEqual([])
  })
})

describe('killer3 actionTargets', () => {
  it('filters dead, self and PK candidates', () => {
    const v = view()
    expect(actionTargets(v, 0, { type: 'night_kill', label: '', hint: '', targetMode: 'alive' }).map((p) => p.id)).toEqual(['p1', 'p2'])
    expect(actionTargets(v, 0, { type: 'police_check', label: '', hint: '', targetMode: 'alive-other' }).map((p) => p.id)).toEqual(['p2'])
    expect(actionTargets({ ...v, info: { pk_candidates: ['p2'] } }, 0, { type: 'vote', label: '', hint: '', targetMode: 'pk' }).map((p) => p.id)).toEqual(['p2'])
  })
})
