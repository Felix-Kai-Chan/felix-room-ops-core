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
    id: 'killer-win',
    title: '《暗档追凶》',
    outcome: '杀手阵营胜利',
    opening: '第三档案室的灯管闪了三下，杀手在结案章落下之前就改好了口供，警察却还在追一份被调包的名单。',
  },
  {
    id: 'village-win',
    title: '《警徽翻案》',
    outcome: '好人阵营胜利',
    opening: '警察把三段互相矛盾的证词钉在墙上，医生保下最后一名证人，狙击手则把枪口对准了档案室的门。',
  },
] as const

const ROLE_LABEL: Record<string, string> = {
  killer: '杀手', police: '警察', doctor: '医生', sniper: '狙击手', civilian: '平民',
}

const CAST_SPEECH: Record<string, string[]> = {
  killer: [
    '档案可以伪造，尸体不会撒谎，可惜今晚没人能活着做证。',
    '我先投自己人，明天你们就会相信我是清白的。',
    '你们查得越深，越会发现那份签名属于你们自己。',
  ],
  police: [
    '我查过一份档案，你的不在场证明有一个洞。',
    '我今晚查谁，谁就最好祈祷自己不是杀手。',
    '警徽不会说谎，但你们每个人的口供都在说不同的故事。',
  ],
  doctor: [
    '我救人不看立场，只看谁还值得活到明天。',
    '你们吵归吵，别把最后一瓶药打碎。',
    '我能救人，也能看着一个谎言慢慢失血。',
  ],
  sniper: [
    '我只有一颗子弹，但足够改写整份结案报告。',
    '我的枪口不追声音，只追最后一个改口的人。',
    '谁让我上膛，谁就先想好自己的遗言。',
  ],
  civilian: [
    '我只是平民，但我记得每个人说过的话。',
    '我没有夜间技能，我只有一票和一条不想白死的命。',
    '你们说的都对，可你们的票为什么总投给最像好人的那个？',
  ],
}

const LAST_WORDS: Record<string, string[]> = {
  killer: [
    '你们抓错人了，真正的主谋还在档案室。',
    '我承认我改过口供，但那份原档不是我烧的。',
    '我死了，案子也不会结，明天会有人替我签字。',
  ],
  police: [
    '我的查验记录在……在……（被撕掉）',
    '我查到一半就被人卖了，警徽不该落在这个人手里。',
    '别信那份名单，最后一行是后补的。',
  ],
  doctor: [
    '我救过的人里，有人不该活。',
    '药箱底下还有一张处方，签名不是我的。',
    '我救不了自己，但我留下了证据。',
  ],
  sniper: [
    '子弹……还没打完……',
    '枪口对着谁不重要，重要的是谁先眨眼。',
    '我瞄过一个不该瞄的人，可惜没扣扳机。',
  ],
  civilian: [
    '我早就说过，那晚的脚步声不对。',
    '我没有证据，但我胡说八道的时候，真凶笑了。',
    '如果我死了，请查那个一直劝你们冷静的人。',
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
  return ROLE_LABEL[roleOf(roles, id)] ?? '未知档案'
}

function castSpeech(role: string, seat: number): string {
  const lines = CAST_SPEECH[role] ?? CAST_SPEECH.civilian
  return lines[seat % lines.length]
}

function lastWords(role: string, seat: number): string {
  const lines = LAST_WORDS[role] ?? LAST_WORDS.civilian
  return lines[seat % lines.length]
}

function voteSpeech(role: string, targetSeat: string, round: number): string {
  switch (role) {
    case 'police': return `我的档案指向 ${targetSeat}，今天不出他，警徽就白亮了。`
    case 'doctor': return `我救过 ${targetSeat}，但救人不等于担保，我也在怀疑他。`
    case 'sniper': return `我可以先不开枪，但今天必须把 ${targetSeat} 推上票台。`
    case 'killer': return `我跟票 ${targetSeat}，别问我为什么，问就是直觉。`
    default: return round > 1 ? `我承认我在发抖，可我再怕也要投 ${targetSeat}。` : `我记不清细节了，但我记得 ${targetSeat} 那晚改过口供。`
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
      setStory({ title: scenario.title, outcome: scenario.outcome, act: '序章 · 接案', lines: [{ who: '旁白', text: scenario.opening, tone: 'narrator' }], done: false })
      await new Promise((r) => setTimeout(r, 1200))
      if (cancelled) return

      let view = await getView(advanceToken)
      const roleViews = await Promise.all(identities.map((i) => api.getView(i.token, room).catch(() => null)))
      const roles = new Map<string, string>()
      roleViews.forEach((v) => {
        if (v?.viewer) roles.set(v.viewer.id, String(v.viewer.role ?? ''))
      })
      const killers = [...roles.entries()].filter(([, r]) => r === 'killer').map(([id]) => id)
      const good = [...roles.entries()].filter(([, r]) => r !== 'killer').map(([id]) => id)
      const polices = [...roles.entries()].filter(([, r]) => r === 'police').map(([id]) => id)
      const doctor = [...roles.entries()].find(([, r]) => r === 'doctor')?.[0]
      const sniper = [...roles.entries()].find(([, r]) => r === 'sniper')?.[0]
      const civilianRole = 'civilian'
      const deadSeen = new Set<string>()

      const cast = view.players.slice().sort((a, b) => a.seat - b.seat).map((p) => ({
        who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
        text: castSpeech(roleOf(roles, p.id), p.seat),
        tone: roleOf(roles, p.id) === 'killer' ? 'wolf' as const : 'good' as const,
      }))
      addLines(cast, '第一幕 · 各自作证')

      for (let step = 0; step < 140 && !cancelled; step++) {
        view = await getView(advanceToken)
        const newlyDead = view.players.filter((p) => !p.alive && !deadSeen.has(p.id))
        if (newlyDead.length) {
          addLines(newlyDead.map((p) => ({
            who: `${seatLabel(view, p.id)} ${label(roles, p.id)} · 遗言`,
            text: lastWords(roleOf(roles, p.id), p.seat),
            tone: roleOf(roles, p.id) === 'killer' ? 'wolf' as const : 'good' as const,
          })), '遗言 · 口供与谎话')
          newlyDead.forEach((p) => deadSeen.add(p.id))
        }

        if (view.finished || view.winner) {
          if (!cancelled) {
            setStory((prev) => prev ? { ...prev, act: '终局 · 结案', done: true, lines: [...prev.lines, { who: '旁白', text: `剧本结束：${scenario.outcome}。赢家也丢了档案、证人和同伙，结案章盖下去时，没有一份口供是干净的。`, tone: 'win' as const }].slice(-100) } : prev)
          }
          return
        }

        if (view.phase === 'night') {
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const alivePolices = view.players.filter((p) => p.alive && polices.includes(p.id))
          const aliveKillers = view.players.filter((p) => p.alive && killers.includes(p.id))
          const aliveCivilians = aliveGood.filter((p) => roleOf(roles, p.id) === civilianRole)
          const target = scenario.id === 'village-win' && view.round === 2
            ? pick(alivePolices) ?? pick(aliveCivilians) ?? pick(aliveGood)
            : pick(aliveCivilians) ?? pick(aliveGood)
          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const checkTarget = view.players.find((p) => p.alive && !polices.includes(p.id))
            const killerLines = aliveKillers.map((killer, i) => ({
              who: `${seatLabel(view, killer.id)} ${label(roles, killer.id)}`,
              text: i === 0 ? `今晚处理 ${targetSeat}，明天把嫌疑引到别人的档案上。` : `同意，处理 ${targetSeat}。`,
              tone: 'wolf' as const,
            }))
            const policeLines = checkTarget ? alivePolices.map((police, i) => ({
              who: `${seatLabel(view, police.id)} 警察`,
              text: i === 0 ? `今晚查 ${seatLabel(view, checkTarget.id)} 的档案。` : `同意，查 ${seatLabel(view, checkTarget.id)}。`,
              tone: 'good' as const,
            })) : []
            const healTargetId = scenario.id === 'village-win' && view.round === 2 ? (alivePolices[0]?.id ?? doctor) : doctor
            const healLine = doctor && healTargetId ? [{ who: `${seatLabel(view, doctor)} 医生`, text: healTargetId === doctor ? '今晚先给自己扎一针，活人才能继续救人。' : `我把最后一针留给 ${seatLabel(view, healTargetId)}，谁都不许死在今晚。`, tone: 'good' as const }] : []
            const shootTarget = scenario.id === 'village-win'
              ? view.round === 1
                ? aliveKillers[0]
                : aliveKillers[0]
              : view.round === 1
                ? aliveCivilians.find((p) => p.id !== target.id)
                : undefined
            const shootLine = sniper && shootTarget ? [{ who: `${seatLabel(view, sniper)} 狙击手`, text: `子弹上膛，目标 ${seatLabel(view, shootTarget.id)}。这一枪要么救人，要么毁掉整份口供。`, tone: 'good' as const }] : []
            addLines([...killerLines, ...policeLines, ...healLine, ...shootLine], `第 ${view.round} 夜 · 行动`)
            for (const killer of aliveKillers) {
              const token = tokenById.get(killer.id)
              if (token) await act(token, 'night_kill', target.id)
            }
            if (checkTarget) {
              for (const police of alivePolices) {
                const token = tokenById.get(police.id)
                if (token) await act(token, 'police_check', checkTarget.id)
              }
            }
            if (doctor && healTargetId) {
              const doctorToken = tokenById.get(doctor)
              if (doctorToken) await act(doctorToken, 'doctor_heal', healTargetId)
            }
            if (sniper && shootTarget) {
              const sniperToken = tokenById.get(sniper)
              if (sniperToken) await act(sniperToken, 'sniper_shoot', shootTarget.id)
            }
          }
          await advance(view)
        } else if (view.phase === 'vote' || view.phase === 'vote_pk') {
          const aliveKillers = view.players.filter((p) => p.alive && killers.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const roleAlive = (role: string) => view.players.find((p) => p.alive && roleOf(roles, p.id) === role)
          const target = scenario.id === 'village-win'
            ? view.round === 1
              ? roleAlive('killer')
              : pick(aliveKillers)
            : view.round === 1
              ? roleAlive('killer')
              : pick(aliveGood.filter((p) => roleOf(roles, p.id) === civilianRole)) ?? pick(aliveGood)
          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const speakers = view.players.filter((p) => p.alive && p.id !== target.id).slice(0, 4)
            addLines([
              { who: '旁白', text: `第 ${view.round} 天公投，票线集中向 ${targetSeat}。有人在保，有人在弃，还有人只想把卷宗搅浑。`, tone: 'vote' },
              ...speakers.map((p) => ({
                who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
                text: voteSpeech(roleOf(roles, p.id), targetSeat, view.round),
                tone: roleOf(roles, p.id) === 'killer' ? 'wolf' as const : 'good' as const,
              })),
              { who: `${targetSeat} ${label(roles, target.id)} · 申辩`, text: roleOf(roles, target.id) === 'killer' ? '你们抓我，只会让真正改口供的人躲在警徽后面笑。' : '我承认我改过口供，但我没有杀人，你们今天投我，明天就没人敢作证。', tone: 'good' as const },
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
      if (!cancelled) setStory((prev) => prev ? { ...prev, act: '剧本中断', lines: [...prev.lines, { who: '旁白', text: '剧本放映中断，请重新点击一键演示。', tone: 'narrator' }] } : prev)
    })
    return () => { cancelled = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, roomId, identities.length])

  useEffect(() => {
    if (!enabled || !roomId) setStory(null)
  }, [enabled, roomId])

  return story
}
