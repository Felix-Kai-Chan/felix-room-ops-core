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
    title: '《十六席 · 残狼惨胜》',
    outcome: '狼人阵营惨胜 · 仅余一狼',
    opening: '月蚀庄园摆开十六把椅子：五匹狼、四位神职、七位村民。这一局没有碾压，只有互相放血——预言家验到最后一夜，女巫两瓶药全部打空，猎人响枪带走一匹狼，白痴翻牌自保，而狼队也只剩最后一匹狼拖着残局走进终局。',
  },
  {
    id: 'village-win',
    title: '《十六席 · 残月翻案》',
    outcome: '好人阵营惨胜 · 仅余两人',
    opening: '十六人局里，预言家把验人线压在茶杯下，女巫握紧两瓶药，猎人守着一发子弹，白痴藏着一张翻牌底牌。神职会把技能全部交出来，好人也几乎流干最后一滴血，最后能站着的只剩两个人。',
  },
] as const

const ROLE_LABEL: Record<string, string> = {
  wolf: '狼人', seer: '预言家', witch: '女巫', hunter: '猎人', idiot: '白痴', villager: '村民',
}

const CAST_SPEECH: Record<string, string[]> = {
  wolf: [
    '十六个人里，我最不怕的就是你们互相查身份。今晚先定刀口，明早我带头推一个好人。',
    '别急着找我，我要是狼，怎么敢第一个把票型摆到桌面上？',
    '预言家的验人线未必是真的，但我的票一定跟得上狼队的节奏。',
    '我建议今天先出个话多的，话多的人最容易留下把柄。',
    '你们越想把五匹狼分清楚，我越容易混在你们的吵架声里。',
  ],
  seer: [
    '我是预言家，手里有一条验人线。今天谁想掰我的票，先听完我的验人结果。',
    '十六人局狼多，我的验人不能浪费在废话上，昨晚我盯的是最会藏的那一匹。',
    '你们可以怀疑我的身份，但别把票投给已经验明的好人。',
    '我把验人顺序摆在这里：先出狼，再查跟票的人，谁改口谁上票台。',
    '我不求你们立刻信我，只求今天出一匹狼，晚上我继续验。',
  ],
  witch: [
    '解药和毒药都在我手里，别逼我在十六个人里猜谁该活、谁该走。',
    '昨晚的刀口我看见了，药也已经交出去；今天你们要投的人，最好对得起我的药。',
    '我能救一次，也能毒一次。你们要是把票投错，下一瓶药不会问你们意见。',
    '别盯着我的药瓶看，先解释一下你们昨天为什么集体改票。',
    '好人的轮次很贵，我的两瓶药只够替你们兜底两次。',
  ],
  hunter: [
    '投我可以，枪响的时候别躲。我死也要带一个走，这就是猎人的底牌。',
    '我的枪口不看谁的嗓门大，只看最后一张票投给了谁。',
    '你们最好祈祷我是狼，不然这一枪落在好人身上，你们得自己背锅。',
    '十六人局里我不怕被推，怕的是我死后你们连狼的方向都找不到。',
    '我今天先不上头，谁把票线搅浑，我的枪就替好人点名。',
  ],
  idiot: [
    '我白痴？等我翻牌那天，你们会知道自己今天有多荒唐。',
    '我不会投错票，我只会假装投错，看看谁跟着我一起笑。',
    '你们越想把我推出去，我越觉得票台下面藏着狼。',
    '我是白痴，但我不是瞎；谁在关键时候改口，我记得清清楚楚。',
    '今天推我没关系，牌翻出来以后，你们得重新排一遍狼坑。',
  ],
  villager: [
    '我没有技能，但我有一票，还有一肚子没说完的怀疑；十六个人里，票就是我的刀。',
    '我承认我怕死，可我更怕被你们当成狼替死。',
    '我听不懂你们的高论，我只记得谁在关键时候改口、谁在跟票。',
    '七张村民票不是摆设，狼人越想控场，我们越要把票投在同一个人身上。',
    '我不是神职，也没有夜间信息，但我会把每一轮的公投票型记到最后。',
    '如果今天一定要出人，我宁愿出一匹狼，也不想再听一遍空话。',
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
    '毒药已经交出去了，你们最好别碰我的牌。',
    '我救错过人，但我没毒错过狼。',
    '今晚谁笑，明天谁先替我的药试味。',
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

function voteSpeech(role: string, targetSeat: string, round: number, scenarioId: string): string {
  const goodPush = scenarioId === 'village-win'
  switch (role) {
    case 'seer':
      return goodPush
        ? `我的验人线落到 ${targetSeat} 身上，今天不出他，我这轮验人就白费了。`
        : `我的验人线本来指向别处，但票台已经推到 ${targetSeat}，我跟票，不过我会记住谁在带节奏。`
    case 'witch':
      return round === 2
        ? `我的药已经用过，${targetSeat} 的票型太干净，干净得不像好人。`
        : `我闻到毒味了，${targetSeat} 的发言太圆滑，今天把票压给他。`
    case 'hunter':
      return `投 ${targetSeat}。如果票错了，我的枪会替我补第二票。`
    case 'idiot':
      return `我虽然白痴，但我不瞎，${targetSeat} 的票型和发言对不上。`
    case 'wolf':
      return goodPush
        ? `我跟票 ${targetSeat}，别问我为什么，问就是他的发言最像狼。`
        : `我跟票 ${targetSeat}，先把好人的票集中起来，明天再解释。`
    default:
      return round > 1
        ? `我承认我在发抖，可我再怕也要投 ${targetSeat}；昨天已经错一次，今天不能再散票。`
        : `我听不懂高论，我只知道 ${targetSeat} 昨晚改过口，这一票我先给他。`
  }
}

function defenseSpeech(role: string, targetSeat: string, scenarioId: string, alreadyRevealed: boolean): string {
  switch (role) {
    case 'idiot':
      return alreadyRevealed
        ? '我昨天已经翻过白痴牌了，今天再推我，我挡不住这一票；但你们真的要把白天交给狼人吗？'
        : '我翻牌！我是白痴，今天你们杀不了我，但你们会记住这一票。'
    case 'hunter':
      return '投我可以，但枪响之后，你们最好已经想好下一个投谁。'
    case 'witch':
      return '我的药已经交出去了，但我的票和我的遗言还在；投我，下一晚谁给你们兜底？'
    case 'seer':
      return '我的验人记录都在台上，你们今天投掉我，明天就替狼人读验人。'
    case 'wolf':
      return scenarioId === 'village-win'
        ? `你们投 ${targetSeat}，只会让真正的狼在暗处笑；我如果是狼，昨晚就不会把票线留得这么干净。`
        : '你们投我，只会让真正的狼在暗处笑。'
    default:
      return '我如果是狼，昨晚就不会留活口。你们今天投我，明天一定后悔。'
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

    const scenario = pickScenario(SCENARIOS, 'felix.demo.last-scenario.werewolf')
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
      const deadSeen = new Set<string>()
      let idiotRevealed = false

      const cast = view.players.slice().sort((a, b) => a.seat - b.seat).map((p) => ({
        who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
        text: castSpeech(roleOf(roles, p.id), p.seat),
        tone: roleOf(roles, p.id) === 'wolf' ? 'wolf' as const : 'good' as const,
      }))
      addLines(cast, '第一幕 · 十六人入席')

      for (let step = 0; step < 140 && !cancelled; step++) {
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

        if (view.finished) {
          if (!cancelled) {
            const survivors = view.players.filter((p) => p.alive).length
            setStory((prev) => prev ? { ...prev, act: '终局 · 封卷', done: true, lines: [...prev.lines, { who: '旁白', text: `游戏结束 · 演示结束：${scenario.outcome}。终局清点，十六席只剩 ${survivors} 人还站着；预言家验人、女巫双药、猎人开枪、白痴翻牌全部用尽——这不是碾压，是从血里爬出来的惨胜。`, tone: 'win' as const }] } : prev)
          }
          return
        }

        if (view.phase === 'night') {
          const aliveWolves = view.players.filter((p) => p.alive && wolves.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const aliveVillagers = aliveGood.filter((p) => roleOf(roles, p.id) === 'villager')
          const roleAlive = (role: string) => view.players.find((p) => p.alive && roleOf(roles, p.id) === role)
          const seerP = roleAlive('seer')
          const witchP = roleAlive('witch')

          let target: View['players'][number] | undefined
          let seerTarget: View['players'][number] | undefined
          let saveTarget: View['players'][number] | undefined
          let poisonTarget: View['players'][number] | undefined

          if (scenario.id === 'wolf-win') {
            if (view.round === 1) {
              target = aliveVillagers[0] ?? aliveGood[0]
              saveTarget = target
              seerTarget = aliveWolves[0]
            } else if (view.round === 2) {
              target = seerP ?? aliveVillagers[0] ?? aliveGood[0]
              seerTarget = aliveWolves[0]
              poisonTarget = aliveWolves[0]
            } else if (view.round === 7) {
              target = roleAlive('idiot') ?? aliveVillagers[0] ?? aliveGood[0]
            } else {
              target = aliveVillagers[0] ?? aliveGood[0]
            }
          } else {
            if (view.round === 1) {
              target = aliveVillagers[0] ?? aliveGood[0]
              saveTarget = target
              seerTarget = aliveWolves[0]
            } else if (view.round === 2) {
              target = seerP ?? aliveVillagers[0] ?? aliveGood[0]
              seerTarget = aliveWolves[0]
              poisonTarget = aliveWolves[0]
              if (poisonTarget && poisonTarget.id === target?.id) {
                poisonTarget = aliveWolves[1] ?? aliveGood.find((p) => p.id !== target?.id)
              }
            } else if (view.round === 4) {
              target = roleAlive('hunter') ?? aliveVillagers[0] ?? aliveGood[0]
            } else {
              target = aliveVillagers[0] ?? aliveGood[0]
            }
          }

          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const lines: DemoStoryLine[] = aliveWolves.map((wolf, i) => ({
              who: `${seatLabel(view, wolf.id)} 狼人`,
              text: i === 0
                ? `今晚刀 ${targetSeat}。我们也没剩多少人了，先把神职和村民的轮次一口气打乱。`
                : `同意，刀 ${targetSeat}，这一刀下去谁都不好过。`,
              tone: 'wolf' as const,
            }))
            if (seerP && seerTarget) {
              lines.push({
                who: `${seatLabel(view, seerP.id)} 预言家`,
                text: `我验了 ${seatLabel(view, seerTarget.id)}，结果是狼人。就算今晚我倒下，这条验人线也要留在场上。`,
                tone: 'good' as const,
              })
            }
            if (witchP && saveTarget) {
              lines.push({
                who: `${seatLabel(view, witchP.id)} 女巫`,
                text: `解药交给 ${seatLabel(view, saveTarget.id)}。狼刀和药瓶对着耗，这一晚先不让他们得手。`,
                tone: 'good' as const,
              })
            }
            if (witchP && poisonTarget) {
              lines.push({
                who: `${seatLabel(view, witchP.id)} 女巫`,
                text: `解药已经见底，这瓶毒药给 ${seatLabel(view, poisonTarget.id)}。两瓶药都打出去，剩下就交给你们投票了。`,
                tone: 'good' as const,
              })
            }
            addLines(lines, `第 ${view.round} 夜 · 技能全开与残局刀口`)

            for (const wolf of aliveWolves) {
              const token = tokenById.get(wolf.id)
              if (token) await act(token, 'wolf_kill', target.id)
            }
            if (seerP && seerTarget) {
              const seerToken = tokenById.get(seerP.id)
              if (seerToken) await act(seerToken, 'seer_check', seerTarget.id)
            }
            if (witchP && saveTarget) {
              const witchToken = tokenById.get(witchP.id)
              if (witchToken) await act(witchToken, 'witch_save', saveTarget.id)
            }
            if (witchP && poisonTarget) {
              const witchToken = tokenById.get(witchP.id)
              if (witchToken) await act(witchToken, 'witch_poison', poisonTarget.id)
            }
          }
          await advance(view)
        } else if (view.phase === 'hunter_shoot') {
          const aliveWolves = view.players.filter((p) => p.alive && wolves.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const hunter = [...roles.entries()].find(([, r]) => r === 'hunter')?.[0]
          const shotTarget = aliveWolves[0] ?? pick(aliveGood.filter((p) => p.id !== hunter))
          addLines([
            { who: `${hunter ? seatLabel(view, hunter) : '猎人'} 猎人`, text: shotTarget ? `我死可以，枪必须响。最后一发，送给 ${seatLabel(view, shotTarget.id)}——就算走也要拖一匹狼垫背。` : '我的枪口空了，但你们的谎话还没说完。', tone: 'good' as const },
            ...(shotTarget ? [{ who: '旁白', text: `枪声压过十六人的议论，${seatLabel(view, shotTarget.id)} 被猎人带走；赢家也在流血。`, tone: 'vote' as const }] : []),
          ], '枪响 · 猎人的最后一发')
          if (hunter && shotTarget) {
            const hunterToken = tokenById.get(hunter)
            if (hunterToken) await act(hunterToken, 'hunter_shoot', shotTarget.id)
          }
          await advance(view)
        } else if (view.phase === 'vote' || view.phase === 'vote_pk') {
          const aliveWolves = view.players.filter((p) => p.alive && wolves.includes(p.id))
          const aliveGood = view.players.filter((p) => p.alive && good.includes(p.id))
          const aliveVillagers = aliveGood.filter((p) => roleOf(roles, p.id) === 'villager')
          const roleAlive = (role: string) => view.players.find((p) => p.alive && roleOf(roles, p.id) === role)
          let target: View['players'][number] | undefined
          if (scenario.id === 'wolf-win') {
            if (view.round === 1) target = roleAlive('hunter')
            else if (view.round === 2) target = roleAlive('idiot')
            else if (view.round === 3) target = roleAlive('witch')
            else if (view.round === 6 || view.round === 7) target = aliveVillagers[0] ?? aliveGood[0]
            else target = aliveWolves[0] ?? aliveGood[0]
          } else {
            if (view.round === 1 || view.round === 3 || view.round === 7) target = aliveWolves[0] ?? aliveVillagers[0] ?? aliveGood[0]
            else if (view.round === 2) target = roleAlive('idiot') ?? aliveVillagers[0] ?? aliveGood[0]
            else if (view.round === 4) target = roleAlive('witch') ?? aliveVillagers[0] ?? aliveGood[0]
            else target = aliveVillagers[0] ?? aliveGood[0]
          }
          if (target) {
            const targetSeat = seatLabel(view, target.id)
            const targetRole = roleOf(roles, target.id)
            const wasRevealed = targetRole === 'idiot' && idiotRevealed
            const speakers = view.players.filter((p) => p.alive && p.id !== target.id)
            addLines([
              { who: '旁白', text: `第 ${view.round} 天，十六人公投开始，票线集中向 ${targetSeat}。两边都只剩最后一口气，谁也不敢再投错。`, tone: 'vote' },
              ...speakers.map((p) => ({
                who: `${seatLabel(view, p.id)} ${label(roles, p.id)}`,
                text: voteSpeech(roleOf(roles, p.id), targetSeat, view.round, scenario.id),
                tone: roleOf(roles, p.id) === 'wolf' ? 'wolf' as const : 'good' as const,
              })),
              { who: `${targetSeat} ${label(roles, target.id)} · 申辩`, text: defenseSpeech(targetRole, targetSeat, scenario.id, wasRevealed), tone: targetRole === 'wolf' ? 'wolf' as const : 'good' as const },
              ...(targetRole === 'idiot' && !idiotRevealed
                ? [{ who: '旁白', text: `${targetSeat} 翻开白痴牌，本轮免死但从此失去投票权；好人被迫再熬一夜。`, tone: 'vote' as const }]
                : []),
            ], `第 ${view.round} 天 · 十六人公投`)
            if (targetRole === 'idiot' && !idiotRevealed) idiotRevealed = true
            for (const p of view.players.filter((x) => x.alive && x.id !== target.id)) {
              if (roleOf(roles, p.id) === 'idiot' && idiotRevealed && p.id !== target.id) continue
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
