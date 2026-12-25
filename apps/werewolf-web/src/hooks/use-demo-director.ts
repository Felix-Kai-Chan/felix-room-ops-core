import { useEffect, useRef, useState } from 'react'
import * as api from '@/lib/api'
import type { Identity, View } from '@/lib/types'

export interface DemoStoryLine {
  who: string
  text: string
  tone?: 'wolf' | 'good' | 'vote' | 'win' | 'narrator'
}

export interface DemoStory {
  title: string
  outcome: string
  act: string
  lines: DemoStoryLine[]
  done: boolean
}

interface Params {
  enabled: boolean
  roomId: string | null
  identities: Identity[]
}

const SCENARIOS = [
  {
    id: 'wolf-win',
    title: '《狼影压城》',
    outcome: '狼人阵营胜利',
    opening: '月蚀庄园的灯一盏盏熄灭，狼群在钟声里分好了刀口，好人却还在为第一句发言互相猜忌。',
  },
  {
    id: 'village-win',
    title: '《月下翻案》',
    outcome: '好人阵营胜利',
    opening: '预言家把验人结果压在茶杯底下，村民决定用最笨也最狠的办法，把每一匹狼从票线里拖出来。',
  },
] as const

const ROLE_LABEL: Record<string, string> = {
  wolf: '狼人', seer: '预言家', witch: '女巫', hunter: '猎人', idiot: '白痴', villager: '村民',
}

const CAST_SPEECH: Record<string, string[]> = {
  wolf: [
    '今晚先刀 #05，明早我带头投 #08，谁查我，谁就先出局。',
    '我不急着赢，我先让你们每个人都怀疑自己。',
    '好人最大的弱点，就是总想听一个完整的解释。',
  ],
  seer: [
    '我手里有一条验人线，今天谁敢掰我的票，明天就掰自己的遗言。',
    '我验过的人里，有人手是干净的，心却早就黑了。',
    '你们可以不信我，但别把票投给最后一匹狼。',
  ],
  witch: [
    '解药只有一瓶，毒药也只有一瓶，别逼我在你们中间选一个。',
    '我救过的人未必是好人，但我毒过的人一定有问题。',
    '今晚谁先动我的牌，明天就替我试药。',
  ],
  hunter: [
    '投我可以，枪响的时候别躲，我死也要带一个。',
    '我的枪口不看发言，只看最后一张票。',
    '你们最好祈祷我是狼，不然这一枪会很尴尬。',
  ],
  idiot: [
    '我白痴？等我翻牌那天，你们会知道自己有多荒唐。',
    '我不会投错票，我只会假装投错，看谁跟着笑。',
    '你们越想把我推出去，我越觉得这局有鬼。',
  ],
  villager: [
    '我没有技能，但我有一票，还有一肚子没说完的怀疑。',
    '我承认我怕死，可我更怕被你们当成狼替死。',
    '我听不懂你们的高论，我只记得谁在关键时候改口。',
  ],
}

const LAST_WORDS: Record<string, string[]> = {
  wolf: [
    '刀已经递出去了，我死不死都一样，明早你们会听见钟声。',
    '别装得那么伤心，你们中间还有人欠我一刀。',
    '我认，但你们抓错了一个更会演的人。',
  ],
  seer: [
    '我最后一条验人线在……在……（被拖走）',
    '我验过的人是好人，剩下的你们自己看着办。',
    '别投他，他至少今天还在替好人说话。',
  ],
  witch: [
    '毒药还在我袖子里，你们最好别碰我的牌。',
    '我救错过人，但我没毒错过狼。',
    '今晚谁笑，明天谁先试药。',
  ],
  hunter: [
    '我的枪留给下一个投错票的人。',
    '别急着散场，我还没决定带谁走。',
    '我死可以，但你们得替我听完最后一句。',
  ],
  idiot: [
    '我翻牌不是笑话，是你们集体失明。',
    '我胡说八道？好，那你们拿什么面对我的遗言。',
    '我承认我在浑水，但这水里不止我一个。',
  ],
  villager: [
    '我不是狼，但我承认我一直在浑水摸鱼，因为我不想死。',
    '如果你们信我，明天先查那个改票最快的人。',
    '我胡说八道了一整晚，最后这句是真的：狼就在你们中间。',
  ],
}

function pick<T>(list: T[]): T | undefined {
  return list.length ? list[Math.floor(Math.random() * list.length)] : undefined
}

function seatLabel(view: View, id: string): string {
  const p = view.players.find((x) => x.id === id)
  return p ? `#${String(p.seat + 1).padStart(2, '0')}` : id.slice(0, 8)
}

function roleOf(roles: Map<string, string>, id: string): string {
  return roles.get(id) ?? ''
}

function label(roles: Map<string, string>, id: string): string {
  return ROLE_LABEL[roleOf(roles, id)] ?? '神秘人'
}

function castSpeech(role: string, seat: number): string {
  const lines = CAST_SPEECH[role] ?? CAST_SPEECH.villager
  return lines[seat % lines.length]
}

function lastWords(role: string, seat: number): string {
  const lines = LAST_WORDS[role] ?? LAST_WORDS.villager
  return lines[seat % lines.length]
}

function voteSpeech(role: string, targetSeat: string, round: number): string {
  switch (role) {
    case 'seer': return `我的验人线指向 ${targetSeat}，今天不出他，明天就出我。`
    case 'witch': return `我闻到毒味了，${targetSeat} 的发言太干净，干净得不像好人。`
    case 'hunter': return `投 ${targetSeat}，若票错了，我的枪会替我说话。`
    case 'idiot': return `我虽然白痴，但我不瞎，${targetSeat} 的票型有问题。`
    case 'wolf': return `我跟票 ${targetSeat}，别问我为什么，问就是直觉。`
    default: return round > 1 ? `我承认我在发抖，可我再怕也要投 ${targetSeat}。` : `我听不懂高论，我只知道 ${targetSeat} 昨晚改过口。`
  }
}

export function useDemoDirector({ enabled, roomId, identities }: Params) {
  const [story, setStory] = useState<DemoStory | null>(null)
  const startedRef = useRef<string | null>(null)

  useEffect(() => {
    if (!enabled || !roomId || identities.length === 0 || startedRef.current === roomId) return
    const room = roomId
    startedRef.current = room
    let cancelled = false

    const scenario = pick([...SCENARIOS])!
    const tokenById = new Map(identities.map((i) => [i.playerId, i.token]))
    const advanceToken = identities[0]?.token
    if (!advanceToken) return

    function addLines(next: DemoStoryLine[], act?: string) {
      if (cancelled) return
      setStory((prev) => prev ? { ...prev, act: act ?? prev.act, lines: [...prev.lines, ...next].slice(-100) } : prev)
    }

    async function getView(token: string): Promise<View> {
      return api.getView(token, room)
    }

    async function act(token: string, type: string, targetId: string) {
      try {
        await api.submitAction(token, room, { type, target_id: targetId }, crypto.randomUUID())
      } catch {
        // The next view-based step recovers if a phase changed underneath the script.
      }
    }

    async function advance(view: View) {
      const alive = view.players.find((p) => p.alive && tokenById.has(p.id))
      const token = (alive && tokenById.get(alive.id)) || advanceToken
      try {
        await api.advance(token, room)
      } catch {
        // Another timer may have advanced the room; continue from the next view.
      }
    }

    async function run() {
      setStory({ title: scenario.title, outcome: scenario.outcome, act: '序章 · 入席', lines: [{ who: '旁白', text: scenario.opening, tone: 'narrator' }], done: false })
      await new Promise((r) => setTimeout(r, 1200))
      if (cancelled) return

      let view = await getView(advanceToken)
      const roleViews = await Promise.all(identities.map((i) => api.getView(i.token, room).catch(() => null)))
      const roles = new Map<string, string>()
      roleViews.forEach((v) => {
        if (v?.viewer) roles.set(v.viewer.id, String(v.viewer.role ?? ''))
      })
      const wolves = [...roles.entries()].filter(([, r]) => r === 'wolf').map(([id]) => id)
      const good = [...roles.entries()].filter(([, r]) => r !== 'wolf').map(([id]) => id)
      const seer = [...roles.entries()].find(([, r]) => r === 'seer')?.[0]
      const witch = [...roles.entries()].find(([, r]) => r === 'witch')?.[0]
      const hunter = [...roles.entries()].find(([, r]) => r === 'hunter')?.[0]
      const villagerRole = 'villager'
      const deadSeen = new Set<string>()

      const cast = view.players.slice().sort((a, b) => a.seat - b.seat).map((p) => ({
        who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
        text: castSpeech(roleOf(roles, p.id), p.seat),
        tone: roleOf(roles, p.id) === 'wolf' ? 'wolf' as const : 'good' as const,
      }))
      addLines(cast, '第一幕 · 各怀鬼胎')

      for (let step = 0; step < 120 && !cancelled; step++) {
        view = await getView(advanceToken)
        const newlyDead = view.players.filter((p) => !p.alive && !deadSeen.has(p.id))
        if (newlyDead.length) {
          addLines(newlyDead.map((p) => ({
            who: `${seatLabel(view, p.id)} ${label(roles, p.id)} · 遗言`,
            text: lastWords(roleOf(roles, p.id), p.seat),
            tone: roleOf(roles, p.id) === 'wolf' ? 'wolf' as const : 'good' as const,
          })), '遗言 · 浑水与真话')
          newlyDead.forEach((p) => deadSeen.add(p.id))
        }

        if (view.finished || view.winner) {
          if (!cancelled) {
            setStory((prev) => prev ? { ...prev, act: '终局 · 封卷', done: true, lines: [...prev.lines, { who: '旁白', text: `剧本结束：${scenario.outcome}。赢家也付出了席位与谎言，牌桌上没有全身而退的人。`, tone: 'win' as const }].slice(-100) } : prev)
          }
          return
        }

        if (view.phase === 'night') {
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const aliveVillagers = aliveGood.filter((p) => roleOf(roles, p.id) === villagerRole)
          const aliveWolves = view.players.filter((p) => p.alive && wolves.includes(p.id))
          const target = aliveVillagers.length
            ? scenario.id === 'wolf-win'
              ? aliveVillagers[Math.min(Math.max(view.round - 1, 0), aliveVillagers.length - 1)]
              : aliveVillagers[0]
            : pick(aliveGood)
          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const wolfLines = aliveWolves.map((wolf, i) => ({
              who: `${seatLabel(view, wolf.id)} ${label(roles, wolf.id)}`,
              text: i === 0 ? `今晚刀 ${targetSeat}，明早把票推到好人身上。` : `同意，刀 ${targetSeat}。`,
              tone: 'wolf' as const,
            }))
            const witchLine = witch && view.round === 1
              ? [{ who: `${seatLabel(view, witch)} 女巫`, text: `我用解药保住 ${targetSeat}，别急着谢我，明天你们照样会怀疑我。`, tone: 'good' as const }]
              : []
            addLines([
              ...wolfLines,
              ...(seer && wolves[0] ? [{ who: `${seatLabel(view, seer)} 预言家`, text: `我验了 ${seatLabel(view, wolves[0])}，结果是狼人。`, tone: 'good' as const }] : []),
              ...witchLine,
            ], `第 ${view.round} 夜 · 猎杀与救人`)
            for (const wolf of aliveWolves) {
              const token = tokenById.get(wolf.id)
              if (token) await act(token, 'wolf_kill', target.id)
            }
            if (seer && wolves[0]) {
              const seerToken = tokenById.get(seer)
              if (seerToken) await act(seerToken, 'seer_check', wolves[0])
            }
            if (witch && view.round === 1) {
              const witchToken = tokenById.get(witch)
              if (witchToken) await act(witchToken, 'witch_save', target.id)
            }
            if (witch && view.round === 2) {
              const poisonTarget = scenario.id === 'wolf-win'
                ? pick(aliveVillagers.filter((p) => p.id !== target.id))
                : pick(aliveWolves)
              if (poisonTarget) {
                addLines([{ who: `${seatLabel(view, witch)} 女巫`, text: `解药用完了，这瓶毒药给 ${seatLabel(view, poisonTarget.id)}，别怪我手黑。`, tone: 'good' as const }], `第 ${view.round} 夜 · 毒药`)
                const witchToken = tokenById.get(witch)
                if (witchToken) await act(witchToken, 'witch_poison', poisonTarget.id)
              }
            }
          }
          await advance(view)
        } else if (view.phase === 'hunter_shoot') {
          const aliveWolves = view.players.filter((p) => p.alive && wolves.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id) && p.id !== hunter)
          const shotTarget = scenario.id === 'village-win' ? pick(aliveWolves) : pick(aliveGood)
          addLines([
            { who: `${hunter ? seatLabel(view, hunter) : '猎人'} 猎人`, text: shotTarget ? `我死可以，但枪要替我说话。最后一发，送给 ${seatLabel(view, shotTarget.id)}。` : '我的枪口空了，但你们的谎话还没说完。', tone: 'good' as const },
            ...(shotTarget ? [{ who: '旁白', text: `枪声压过遗言，${seatLabel(view, shotTarget.id)} 被猎人带走。`, tone: 'vote' as const }] : []),
          ], '枪响 · 猎人的最后一发')
          if (hunter && shotTarget) {
            const hunterToken = tokenById.get(hunter)
            if (hunterToken) await act(hunterToken, 'hunter_shoot', shotTarget.id)
          }
          await advance(view)
        } else if (view.phase === 'vote' || view.phase === 'vote_pk') {
          const aliveWolves = view.players.filter((p) => p.alive && wolves.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const roleAlive = (role: string) => view.players.find((p) => p.alive && roleOf(roles, p.id) === role)
          let target = undefined as (typeof view.players)[number] | undefined
          if (scenario.id === 'wolf-win') {
            if (view.round === 1) target = roleAlive('idiot')
            else if (view.round === 2) target = pick(aliveWolves)
            else if (view.round === 3) target = roleAlive('hunter')
            else target = pick(aliveGood.filter((p) => !['hunter', 'idiot'].includes(roleOf(roles, p.id)))) ?? pick(aliveGood)
          } else {
            if (view.round === 1) target = roleAlive('idiot')
            else if (view.round === 2) target = aliveWolves[0]
            else if (view.round === 3) target = aliveWolves[1] ?? aliveWolves[0]
            else if (view.round === 4) target = roleAlive('hunter')
            else target = pick(aliveWolves)
          }
          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const speakers = view.players.filter((p) => p.alive && p.id !== target.id).slice(0, 4)
            addLines([
              { who: '旁白', text: `第 ${view.round} 天公投，票线集中向 ${targetSeat}。有人想保，有人想弃，还有人只是想把水搅浑。`, tone: 'vote' },
              ...speakers.map((p) => ({
                who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
                text: voteSpeech(roleOf(roles, p.id), targetSeat, view.round),
                tone: roleOf(roles, p.id) === 'wolf' ? 'wolf' as const : 'good' as const,
              })),
              { who: `${targetSeat} ${label(roles, target.id)} · 申辩`, text: roleOf(roles, target.id) === 'wolf' ? '你们投我，只会让真正的狼在暗处笑。' : roleOf(roles, target.id) === 'idiot' ? '我翻牌！我是白痴，今天你们杀不了我，但你们会记住这一票。' : '我如果是狼，昨晚就不会留活口。你们今天投我，明天一定后悔。', tone: 'good' as const },
            ], `第 ${view.round} 天 · 公投`)
            for (const p of view.players.filter((x) => x.alive && x.id !== target.id)) {
              const token = tokenById.get(p.id)
              if (token) await act(token, 'vote', target.id)
            }
          }
          await advance(view)
        } else {
          await advance(view)
        }
        await new Promise((r) => setTimeout(r, 750))
      }
    }

    void run().catch(() => {
      if (!cancelled) setStory((prev) => prev ? { ...prev, act: '剧本中断', lines: [...prev.lines, { who: '旁白', text: '剧本演示中断，请重新点击一键演示。', tone: 'narrator' }] } : prev)
    })
    return () => { cancelled = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, roomId, identities.length])

  useEffect(() => {
    if (!enabled || !roomId) setStory(null)
  }, [enabled, roomId])

  return story
}
