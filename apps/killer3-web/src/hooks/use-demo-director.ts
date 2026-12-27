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
    title: '《十六卷 · 血色结案》',
    outcome: '杀手阵营惨胜 · 仅余一名杀手',
    opening: '第三档案室摊开十六份档案：四名杀手、四名警察、一名医生、一名狙击手和六名平民。这不是一边倒的案子——警察把查验线铺满全夜，医生成功挡下刀口，狙击手打光两颗子弹带走两名杀手，而杀手阵营也只剩最后一人，靠着与最后一名平民形成均势才把卷宗合上。',
  },
  {
    id: 'village-win',
    title: '《十六卷 · 残档翻案》',
    outcome: '好人阵营惨胜 · 仅余两名幸存者',
    opening: '十六份档案里，四名警察把互相矛盾的证词钉在墙上，医生连续两夜保下证人，狙击手把两颗子弹都留给了杀手。可好人也在投票里一次次误伤同伴，最后只剩两个人还站在档案室里，才把最后一名杀手拖出卷宗。',
  },
] as const

const ROLE_LABEL: Record<string, string> = {
  killer: '杀手', police: '警察', doctor: '医生', sniper: '狙击手', civilian: '平民',
}

const CAST_SPEECH: Record<string, string[]> = {
  killer: [
    '档案可以伪造，尸体不会撒谎，可惜今晚没人能活着做证。',
    '十六个人里，我最不怕你们查档案，查得越深，越会发现签名属于你们自己。',
    '我先跟票投自己人，明天你们就会相信我是清白的。',
    '警察的查验记录可以改，狙击手的子弹可以躲，我的口供永远比你们快一步。',
    '你们今天把票投给谁，明天那份档案就会少一页。',
  ],
  police: [
    '我是警察，我的查验记录不会说谎，但你们每个人的口供都在讲不同的故事。',
    '十六人局里四名警察必须把查验线拼起来，今晚我会把最可疑的那份档案翻到底。',
    '我查过一份档案，你的不在场证明有一个洞。',
    '警徽不是摆设，谁在白天带错票，晚上就最好祈祷自己不是杀手。',
    '我不需要你们立刻信我，我只需要你们今天跟住我查出来的那条线。',
  ],
  doctor: [
    '我救人不看立场，只看谁还值得活到明天。',
    '十六个人里，我的针只有一双手，别逼我在你们中间选一个放弃。',
    '你们吵归吵，别把最后一瓶药打碎；我能救人，也能看着一个谎言慢慢失血。',
    '我今晚会盯着刀口下针，谁被救下来，谁就得在白天替好人把票投对。',
    '我救过的人未必干净，但我没救过的人一定有人想让他闭嘴。',
  ],
  sniper: [
    '我只有两颗子弹，但足够改写整份十六人结案报告。',
    '我的枪口不追声音，只追最后一个改口的人。',
    '谁让我上膛，谁就先想好自己的遗言。',
    '白天你们用票找人，晚上我用准星确认；别让我的子弹落在好人身上。',
    '我可以先不开枪，但今天必须把最像杀手的人推上票台。',
  ],
  civilian: [
    '我只是平民，但我记得每个人说过的话；十六个人的票，每一张都有重量。',
    '我没有夜间技能，我只有一票和一条不想白死的命。',
    '你们说的都对，可你们的票为什么总投给最像好人的那个？',
    '六名平民不是背景板，谁在票台上改口，谁就在我的名单里。',
    '我承认我怕死，可我更怕被杀手伪造成下一个替罪羊。',
    '档案室里的灯会灭，但票不会凭空消失，我会把票投给最可疑的人。',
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

function pickScenario<T extends { id: string }>(list: readonly T[], storageKey: string): T {
  let last: string | null = null
  try {
    last = window.localStorage.getItem(storageKey)
  } catch {
    last = null
  }
  const pool = last && list.length > 1 ? list.filter((item) => item.id !== last) : list
  const chosen = pick([...pool]) ?? list[0]
  try {
    window.localStorage.setItem(storageKey, chosen.id)
  } catch {
    // Storage can be unavailable in private browsing; random choice still works.
  }
  return chosen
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

function voteSpeech(role: string, targetSeat: string, round: number, scenarioId: string): string {
  const goodPush = scenarioId === 'village-win'
  switch (role) {
    case 'police':
      return goodPush
        ? `我的查验档案指向 ${targetSeat}，今天不出他，四名警察的查验线就断了。`
        : `我的档案只能证明一部分事，但 ${targetSeat} 的票太散，先把票集中起来。`
    case 'doctor':
      return `我救过 ${targetSeat}，但救人不等于担保；我今天把票投给他，晚上再决定救不救。`
    case 'sniper':
      return `我可以先留着子弹，但今天必须把 ${targetSeat} 推上票台，别让他在夜里继续改口供。`
    case 'killer':
      return goodPush
        ? `我跟票 ${targetSeat}，别问我为什么，问就是他的档案最干净得可疑。`
        : `我跟票 ${targetSeat}，先把好人的票打散，晚上再处理下一份档案。`
    default:
      return round > 1
        ? `我承认我在发抖，可我再怕也要投 ${targetSeat}；上一轮已经有人改口，这一票不能再散。`
        : `我记不清细节了，但我记得 ${targetSeat} 那晚改过口供，这一票先给他。`
  }
}

function defenseSpeech(role: string, targetSeat: string, scenarioId: string): string {
  switch (role) {
    case 'killer':
      return scenarioId === 'village-win'
        ? `你们抓 ${targetSeat}，只会让真正改口供的人躲在警徽后面笑。`
        : '你们抓我，只会让真正改口供的人躲在警徽后面笑。'
    case 'police':
      return '我的查验记录还没念完，你们今天投我，明天就没人替你们拆下一份假档案。'
    case 'doctor':
      return '我救过谁你们心里清楚，今天把我推出去，晚上谁替你们挡刀？'
    case 'sniper':
      return '我的子弹还剩几颗不重要，重要的是你们今天投错人，明天枪口该对谁。'
    default:
      return '我承认我改过口供，但我没有杀人；你们今天投我，明天就没人敢作证。'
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

    const scenario = pickScenario(SCENARIOS, 'felix.demo.last-scenario.killer3')
    const tokenById = new Map(identities.map((i) => [i.playerId, i.token]))
    const advanceToken = identities[0]?.token
    if (!advanceToken) return

    function addLines(next: DemoStoryLine[], act?: string) {
      if (cancelled) return
      setStory((prev) => prev ? { ...prev, act: act ?? prev.act, lines: [...prev.lines, ...next] } : prev)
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
      const deadSeen = new Set<string>()
      let sniperShotsUsed = 0

      const cast = view.players.slice().sort((a, b) => a.seat - b.seat).map((p) => ({
        who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
        text: castSpeech(roleOf(roles, p.id), p.seat),
        tone: roleOf(roles, p.id) === 'killer' ? 'wolf' as const : 'good' as const,
      }))
      addLines(cast, '第一幕 · 十六份口供')

      for (let step = 0; step < 160 && !cancelled; step++) {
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

        if (view.finished) {
          if (!cancelled) {
            const survivors = view.players.filter((p) => p.alive).length
            setStory((prev) => prev ? { ...prev, act: '终局 · 结案', done: true, lines: [...prev.lines, { who: '旁白', text: `游戏结束 · 演示结束：${scenario.outcome}。终局清点，十六份档案只剩 ${survivors} 人幸存；警察查验、医生救治、狙击手两颗子弹全部用完——这不是碾压，是从血泊里签下的惨胜结案。`, tone: 'win' as const }] } : prev)
          }
          return
        }

        if (view.phase === 'night') {
          const aliveKillers = view.players.filter((p) => p.alive && killers.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const alivePolices = view.players.filter((p) => p.alive && roleOf(roles, p.id) === 'police')
          const aliveCivilians = aliveGood.filter((p) => roleOf(roles, p.id) === 'civilian')
          const doctorP = view.players.find((p) => p.alive && roleOf(roles, p.id) === 'doctor')
          const sniperP = view.players.find((p) => p.alive && roleOf(roles, p.id) === 'sniper')

          let target: View['players'][number] | undefined
          let checkTarget: View['players'][number] | undefined
          let healTarget: View['players'][number] | undefined
          let shootTarget: View['players'][number] | undefined

          if (scenario.id === 'killer-win') {
            if (view.round === 1) {
              target = aliveCivilians[0] ?? aliveGood[0]
              healTarget = target
              checkTarget = aliveKillers[0] ?? aliveGood[0]
              shootTarget = aliveKillers[0]
            } else if (view.round === 2) {
              target = aliveCivilians[0] ?? aliveGood[0]
              checkTarget = aliveKillers[0] ?? aliveGood[0]
              shootTarget = aliveKillers[0]
            } else if (view.round <= 6) {
              target = alivePolices[0] ?? aliveCivilians[0] ?? aliveGood[0]
              checkTarget = aliveKillers[0] ?? aliveGood[0]
            } else {
              target = aliveCivilians[0] ?? aliveGood[0]
              checkTarget = aliveKillers[0] ?? aliveGood[0]
            }
          } else {
            if (view.round === 1) {
              target = aliveCivilians[0] ?? aliveGood[0]
              healTarget = target
              checkTarget = aliveKillers[0] ?? aliveGood[0]
              shootTarget = aliveKillers[1] ?? aliveKillers[0]
            } else if (view.round === 2) {
              target = aliveCivilians[0] ?? aliveGood[0]
              healTarget = target
              checkTarget = aliveKillers[0] ?? aliveGood[0]
              shootTarget = aliveKillers[0]
            } else if (view.round <= 6) {
              target = alivePolices[0] ?? aliveCivilians[0] ?? aliveGood[0]
              checkTarget = aliveKillers[0] ?? aliveGood[0]
            } else {
              target = aliveCivilians[0] ?? aliveGood[0]
              checkTarget = aliveKillers[0] ?? aliveGood[0]
            }
          }

          const willShoot = sniperP && shootTarget && sniperShotsUsed < 2 ? shootTarget : undefined

          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const lines: DemoStoryLine[] = aliveKillers.map((killer, i) => ({
              who: `${seatLabel(view, killer.id)} 杀手`,
              text: i === 0
                ? `今晚处理 ${targetSeat}。我们也快被打光了，先把还能作证的人划掉，能拖一轮是一轮。`
                : `同意，处理 ${targetSeat}，白天我们把票咬紧。`,
              tone: 'wolf' as const,
            }))
            if (checkTarget && alivePolices.length) {
              lines.push(...alivePolices.map((police, i) => ({
                who: `${seatLabel(view, police.id)} 警察`,
                text: i === 0
                  ? `今晚查 ${seatLabel(view, checkTarget.id)} 的档案。四名警察必须把查验线并到一起，不能再各查各的。`
                  : `同意，查 ${seatLabel(view, checkTarget.id)}，我这边同步记录。`,
                tone: 'good' as const,
              })))
            }
            if (doctorP && healTarget) {
              lines.push({
                who: `${seatLabel(view, doctorP.id)} 医生`,
                text: `今晚我把针留给 ${seatLabel(view, healTarget.id)}。刀口落在哪里我不管，这一针必须把档案室的门再撑一夜。`,
                tone: 'good' as const,
              })
            }
            if (willShoot) {
              lines.push({
                who: `${seatLabel(view, sniperP!.id)} 狙击手`,
                text: `第 ${sniperShotsUsed + 1} 颗子弹上膛，目标 ${seatLabel(view, willShoot.id)}。两颗子弹打光之前，我得替好人带走一个真正的杀手。`,
                tone: 'good' as const,
              })
            }
            addLines(lines, `第 ${view.round} 夜 · 技能齐发与残局行动`)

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
            if (doctorP && healTarget) {
              const doctorToken = tokenById.get(doctorP.id)
              if (doctorToken) await act(doctorToken, 'doctor_heal', healTarget.id)
            }
            if (sniperP && willShoot) {
              const sniperToken = tokenById.get(sniperP.id)
              if (sniperToken) {
                await act(sniperToken, 'sniper_shoot', willShoot.id)
                sniperShotsUsed += 1
              }
            }
          }
          await advance(view)
        } else if (view.phase === 'vote' || view.phase === 'vote_pk') {
          const aliveKillers = view.players.filter((p) => p.alive && killers.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const aliveCivilians = aliveGood.filter((p) => roleOf(roles, p.id) === 'civilian')
          const roleAlive = (role: string) => view.players.find((p) => p.alive && roleOf(roles, p.id) === role)
          let target: View['players'][number] | undefined
          if (scenario.id === 'village-win') {
            if (view.round === 1 || view.round === 7) target = aliveKillers[0] ?? aliveCivilians[0] ?? aliveGood[0]
            else if (view.round === 2) target = roleAlive('doctor') ?? aliveCivilians[0] ?? aliveGood[0]
            else target = aliveCivilians[0] ?? aliveGood[0]
          } else {
            if (view.round === 1 || view.round === 3 || view.round === 4) target = aliveCivilians[0] ?? aliveGood[0]
            else if (view.round === 2) target = aliveKillers[0] ?? aliveCivilians[0] ?? aliveGood[0]
            else if (view.round === 5) target = roleAlive('doctor') ?? aliveCivilians[0] ?? aliveGood[0]
            else if (view.round === 6) target = roleAlive('sniper') ?? aliveCivilians[0] ?? aliveGood[0]
            else target = undefined
          }
          if (scenario.id === 'killer-win' && view.round === 7) {
            addLines([
              { who: '旁白', text: '第 7 天，档案室里只剩最后一名杀手与最后一名平民。投票僵持，没人再能打破均势——刀口与票数各占一半，卷宗在血泊里合上。', tone: 'vote' as const },
            ], '第 7 天 · 均势结案')
          } else if (target) {
            const targetSeat = seatLabel(view, target.id)
            const targetRole = roleOf(roles, target.id)
            const speakers = view.players.filter((p) => p.alive && p.id !== target.id)
            addLines([
              { who: '旁白', text: `第 ${view.round} 天，十六份档案进入公投，票线集中向 ${targetSeat}。两边都只剩最后一口气，谁也不敢再让票散开。`, tone: 'vote' },
              ...speakers.map((p) => ({
                who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
                text: voteSpeech(roleOf(roles, p.id), targetSeat, view.round, scenario.id),
                tone: roleOf(roles, p.id) === 'killer' ? 'wolf' as const : 'good' as const,
              })),
              { who: `${targetSeat} ${label(roles, target.id)} · 申辩`, text: defenseSpeech(targetRole, targetSeat, scenario.id), tone: targetRole === 'killer' ? 'wolf' as const : 'good' as const },
            ], `第 ${view.round} 天 · 十六人公投`)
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
