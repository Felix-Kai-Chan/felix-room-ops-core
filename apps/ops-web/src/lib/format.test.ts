import { describe, expect, it } from 'vitest'

import {
  actionTargets,
  availableActions,
  channelOfEvent,
  formatEvent,
  phaseLabel,
  roleMeta,
  type ViewerActionSpec,
} from './format'
import type { PlayerView, RoomEvent, View } from './types'

const players: PlayerView[] = [
  { id: 'p0', seat: 0, alive: true, role: 'killer' },
  { id: 'p1', seat: 1, alive: true, role: 'killer' },
  { id: 'p2', seat: 2, alive: true },
  { id: 'p3', seat: 3, alive: false },
]

function makeView(patch: Partial<View> = {}): View {
  return {
    room_id: 'room-1',
    rule_set: 'killer3',
    phase: 'night',
    round: 1,
    finished: false,
    viewer_id: 'p0',
    viewer: { id: 'p0', seat: 0, alive: true, role: 'killer' },
    players,
    channel: 'mafia',
    info: {},
    private: {},
    ...patch,
  }
}

describe('event channels', () => {
  it('routes phase and vote events to public', () => {
    expect(channelOfEvent({ type: 'phase_advanced' })).toBe('public')
    expect(channelOfEvent({ type: 'game_started' })).toBe('public')
    expect(channelOfEvent({ type: 'action_applied', action: { actor_id: 'p0', type: 'vote', target_id: 'p1' } })).toBe('public')
    expect(
      channelOfEvent({ type: 'action_applied', action: { actor_id: 'p0', type: 'hunter_shoot', target_id: 'p1' } }),
    ).toBe('public')
  })

  it('routes investigation actions to police and night actions to mafia', () => {
    expect(channelOfEvent({ type: 'action_applied', action: { actor_id: 'p0', type: 'police_check', target_id: 'p1' } })).toBe('police')
    expect(channelOfEvent({ type: 'action_applied', action: { actor_id: 'p0', type: 'seer_check', target_id: 'p1' } })).toBe('police')
    for (const type of ['night_kill', 'wolf_kill', 'doctor_heal', 'sniper_shoot', 'witch_save', 'witch_poison']) {
      expect(channelOfEvent({ type: 'action_applied', action: { actor_id: 'p0', type, target_id: 'p1' } })).toBe('mafia')
    }
  })
})

describe('labels and formatting', () => {
  it('maps phases and roles with fallbacks', () => {
    expect(phaseLabel('night')).toBe('夜晚')
    expect(phaseLabel('vote_pk')).toBe('平票 PK')
    expect(phaseLabel('custom_phase')).toBe('custom_phase')
    expect(roleMeta(undefined)).toEqual({ label: '身份隐藏', variant: 'outline' })
    expect(roleMeta('seer')).toEqual({ label: '预言家', variant: 'info' })
  })

  it('formats action events with seat tags from the current roster', () => {
    const ev: RoomEvent = {
      seq: 4,
      type: 'action_applied',
      round: 1,
      phase: 'night',
      action: { actor_id: 'p0', type: 'night_kill', target_id: 'p2' },
    }
    const f = formatEvent(ev, players)
    expect(f.title).toBe('杀手击杀')
    expect(f.detail).toBe('#01 → #03')
    expect(f.actionType).toBe('night_kill')
  })

  it('formats finish events with winner info', () => {
    const ev: RoomEvent = {
      seq: 9,
      type: 'phase_advanced',
      from: 'vote',
      phase: 'finished',
      round: 2,
      finished: true,
      winner: 'killer',
    }
    const f = formatEvent(ev, players)
    expect(f.title).toBe('阶段推进 投票 → 结束')
    expect(f.detail).toContain('杀手阵营获胜')
  })
})

describe('availableActions', () => {
  it('gates killer3 night actions by role and alive state', () => {
    expect(availableActions(makeView()).map((a) => a.type)).toEqual(['night_kill'])
    const deadViewer = makeView({ viewer: { id: 'p0', seat: 0, alive: false, role: 'killer' } })
    expect(availableActions(deadViewer)).toEqual([])
    const police = makeView({
      viewer_id: 'p2',
      viewer: { id: 'p2', seat: 2, alive: true, role: 'police' },
    })
    expect(availableActions(police).map((a) => a.type)).toEqual(['police_check'])
  })

  it('offers vote actions during vote phases for alive viewers', () => {
    const voteView = makeView({
      phase: 'vote',
      viewer_id: 'p2',
      viewer: { id: 'p2', seat: 2, alive: true, role: 'civilian' },
    })
    expect(availableActions(voteView).map((a) => a.type)).toEqual(['vote'])
    const pkView = makeView({ ...voteView, phase: 'vote_pk' })
    expect(availableActions(pkView)[0].targetMode).toBe('pk')
  })

  it('handles werewolf with private info (witch save target, hunter shoot)', () => {
    const witchView = makeView({
      rule_set: 'werewolf',
      viewer_id: 'p2',
      viewer: { id: 'p2', seat: 2, alive: true, role: 'witch' },
      private: { antidote_left: true, poison_left: true, wolf_target: 'p1' },
    })
    expect(availableActions(witchView).map((a) => a.type)).toEqual(['witch_save', 'witch_poison'])

    const noWolfTarget = makeView({ ...witchView, private: { antidote_left: true, poison_left: false } })
    expect(availableActions(noWolfTarget)).toEqual([])

    const hunterView = makeView({
      rule_set: 'werewolf',
      phase: 'hunter_shoot',
      viewer_id: 'p3',
      viewer: { id: 'p3', seat: 3, alive: false, role: 'hunter' },
      private: { can_shoot: true },
    })
    expect(availableActions(hunterView).map((a) => a.type)).toEqual(['hunter_shoot'])
  })
})

describe('actionTargets', () => {
  const spec = (targetMode: ViewerActionSpec['targetMode']): ViewerActionSpec => ({
    type: 'vote',
    label: '投票',
    hint: '',
    targetMode,
  })

  it('excludes self and dead players for alive-other', () => {
    const view = makeView({
      viewer_id: 'p2',
      viewer: { id: 'p2', seat: 2, alive: true, role: 'civilian' },
    })
    const ids = actionTargets(view, 2, spec('alive-other')).map((p) => p.id)
    expect(ids).toEqual(['p0', 'p1'])
  })

  it('restricts pk candidates and wolf target', () => {
    const pkView = makeView({ info: { pk_candidates: ['p0', 'p1'] }, viewer_id: 'p2' })
    expect(actionTargets(pkView, 2, spec('pk')).map((p) => p.id)).toEqual(['p0', 'p1'])

    const saveView = makeView({ private: { wolf_target: 'p1' } })
    expect(actionTargets(saveView, 0, spec('wolf-target')).map((p) => p.id)).toEqual(['p1'])
  })
})
