import { useEffect, useState } from 'react'
import { ArrowUpRight, BookOpen, BriefcaseBusiness, Clapperboard, Coins, Gamepad2, Moon, Play, Sparkles, Users } from 'lucide-react'
import { AdRewardDialog } from '@/components/AdRewardDialog'
import * as api from '@/lib/api'
import type { Wallet } from '@/lib/api'
import { gameUrl, PORTAL_CONFIG } from '@/lib/config'
import { ensurePortalGuest } from '@/lib/player'

interface GameEntry {
  id: string
  title: string
  subtitle: string
  tag: string
  description: string
  image: string
  base: string
  accent: string
  soft: string
  icon: typeof Moon
}

const GAMES: GameEntry[] = [
  {
    id: 'werewolf',
    title: '狼人杀',
    subtitle: 'WEREWOLF PARLOR',
    tag: '12 人 · 预女猎白',
    description: '羊皮纸牌桌、月下庄园、说书人旁白。找狼、站边、投票，在暖光里演一场推理戏。',
    image: '/cover-werewolf.jpg',
    base: PORTAL_CONFIG.werewolfUrl,
    accent: '#9B4D3D',
    soft: '#FFF0E7',
    icon: Moon,
  },
  {
    id: 'killer3',
    title: '杀手 3.0',
    subtitle: '天黑请闭眼',
    tag: '12 人 · 警匪档案',
    description: '做旧卷宗、警徽蓝、红色结案章。杀手、警察、医生、狙击手在同一份档案里交错行动。',
    image: '/cover-killer3.jpg',
    base: PORTAL_CONFIG.killer3Url,
    accent: '#1D4E89',
    soft: '#E9F3FF',
    icon: BriefcaseBusiness,
  },
]

export default function App() {
  const [adOpen, setAdOpen] = useState(false)
  const [wallet, setWallet] = useState<Wallet | null>(null)
  const [pointsHover, setPointsHover] = useState(false)
  const [portalToken, setPortalToken] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    ensurePortalGuest()
      .then(async (guest) => {
        if (cancelled) return
        setPortalToken(guest.token)
        const current = await api.getWallet(guest.token)
        if (!cancelled) setWallet(current)
      })
      .catch(() => undefined)
    return () => {
      cancelled = true
    }
  }, [])

  async function ensurePortalToken(): Promise<string> {
    if (portalToken) return portalToken
    const guest = await ensurePortalGuest()
    setPortalToken(guest.token)
    return guest.token
  }

  return (
    <div className="relative mx-auto min-h-screen w-full max-w-6xl px-5 py-7">
      <div className="pointer-events-none absolute left-[-4rem] top-20 h-32 w-64 cloud-blob" />
      <div className="pointer-events-none absolute right-[-3rem] top-6 h-24 w-48 cloud-blob" />
      <div className="pointer-events-none absolute bottom-24 right-10 h-20 w-20 rounded-full bg-sun/70 blur-sm" />

      <header className="relative flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="cartoon-button flex h-12 w-12 items-center justify-center rounded-2xl bg-sun text-ink"><Gamepad2 className="h-6 w-6" /></span>
          <div>
            <div className="font-display text-xl text-ink">月光游戏厅</div>
            <div className="font-mono text-[10px] tracking-[.18em] text-muted">MOONLIGHT PLAYROOM</div>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div
            className="relative"
            onMouseEnter={() => setPointsHover(true)}
            onMouseLeave={() => setPointsHover(false)}
          >
            <button
              type="button"
              onClick={() => setAdOpen(true)}
              aria-describedby="portal-points-tip"
              className="cartoon-button flex items-center gap-1.5 rounded-full border-2 border-ink/70 bg-white/85 px-3 py-1.5 text-[11px] font-semibold text-ink"
            >
              <Coins className="h-3.5 w-3.5 text-sun" />
              <span>积分</span>
              {wallet && <span className="rounded-full bg-sun/80 px-1.5 py-0.5 font-mono text-[9px] text-ink">{wallet.points}</span>}
            </button>
            {pointsHover && (
              <div
                id="portal-points-tip"
                role="tooltip"
                className="pointer-events-none absolute right-0 top-[calc(100%+9px)] z-20 w-max rounded-xl border-2 border-ink/75 bg-ink px-3 py-2 text-[11px] font-semibold text-white shadow-lg"
              >
                看广告可获得积分
                <span className="absolute -top-1.5 right-6 h-3 w-3 rotate-45 border-l-2 border-t-2 border-ink/75 bg-ink" />
              </div>
            )}
          </div>
          <div className="sticker flex items-center gap-1.5 rounded-full border-2 border-ink/70 bg-white/80 px-3 py-1.5 text-[10px] text-muted">
            <Sparkles className="h-3 w-3 text-sun" /> 卡通牌桌 · 随便坐
          </div>
        </div>
      </header>

      <main className="relative">
        <section className="mt-10 text-center">
          <div className="inline-flex items-center gap-2 rounded-full border-2 border-ink/15 bg-white/75 px-4 py-1.5 font-mono text-[10px] tracking-[.15em] text-muted">
            <Clapperboard className="h-3.5 w-3.5 text-wolf" /> 两间房，两种夜晚
          </div>
          <h1 className="mx-auto mt-5 max-w-3xl font-display text-4xl leading-tight text-ink sm:text-6xl">
            今晚，<span className="text-wolf">你想演谁？</span>
          </h1>
          <p className="mx-auto mt-4 max-w-xl text-sm leading-7 text-muted">
            选一张牌桌推门进去。狼人杀在月下庄园，杀手 3.0 在天黑请闭眼。
            每个客户端都能一键演示，不用注册。
          </p>
        </section>

        <section className="mt-10 grid gap-6 md:grid-cols-2">
          {GAMES.map((game) => {
            const Icon = game.icon
            return (
              <article key={game.id} className="cartoon-card group relative overflow-hidden rounded-[2rem] p-5 sm:p-6" style={{ background: game.soft }}>
                <div className="absolute -right-8 -top-8 h-28 w-28 rounded-full opacity-20" style={{ background: game.accent }} />
                <div className="relative flex items-start justify-between gap-3">
                  <div>
                    <div className="inline-flex items-center gap-1.5 rounded-full border-2 border-ink/20 bg-white/70 px-2.5 py-1 font-mono text-[9px] tracking-[.12em] text-muted"><Icon className="h-3 w-3" style={{ color: game.accent }} /> {game.subtitle}</div>
                    <h2 className="mt-3 font-display text-3xl text-ink">{game.title}</h2>
                    <div className="mt-1 font-mono text-[10px] text-muted">{game.tag}</div>
                  </div>
                  <span className="hidden rounded-xl border-2 border-ink/15 bg-white/60 px-2 py-1 font-mono text-[9px] text-muted sm:block">0{game.id === 'werewolf' ? '1' : '2'}</span>
                </div>

                <div className="relative mt-4 aspect-[16/9] overflow-hidden rounded-[1.5rem] border-2 border-ink/15 bg-white/45">
                  <img src={game.image} alt={`${game.title} 首页封面`} className="h-full w-full object-cover transition duration-500 group-hover:scale-[1.035]" />
                  <div className="absolute inset-0 bg-gradient-to-t from-ink/20 via-transparent to-transparent" />
                  <span className="absolute bottom-2.5 left-3 rounded-full border border-white/40 bg-ink/55 px-2.5 py-1 font-mono text-[8px] tracking-[.16em] text-white/90 backdrop-blur-sm">COVER / {game.tag}</span>
                </div>

                <p className="relative mt-4 min-h-12 text-xs leading-6 text-muted">{game.description}</p>

                <div className="relative mt-5 flex flex-wrap gap-2.5">
                  <a href={gameUrl(game.base)} className="cartoon-button inline-flex items-center gap-2 rounded-xl bg-ink px-4 py-2.5 text-xs font-semibold text-white">
                    <Play className="h-3.5 w-3.5" /> 进入牌桌 <ArrowUpRight className="h-3.5 w-3.5" />
                  </a>
                  <a href={gameUrl(game.base, true)} className="cartoon-button inline-flex items-center gap-2 rounded-xl border-ink bg-white px-4 py-2.5 text-xs font-semibold text-ink">
                    <Sparkles className="h-3.5 w-3.5" style={{ color: game.accent }} /> 一键演示
                  </a>
                  <a href={gameUrl(game.base)} className="ml-auto inline-flex items-center gap-1 self-center text-[10px] text-muted hover:text-ink">
                    <Users className="h-3 w-3" /> 邀请朋友
                  </a>
                </div>
              </article>
            )
          })}
        </section>

        <section className="cartoon-card relative mt-8 flex flex-wrap items-center justify-between gap-3 rounded-[1.75rem] bg-gradient-to-r from-cream to-white px-5 py-4">
          <div className="flex items-center gap-3">
            <span className="cartoon-button flex h-11 w-11 items-center justify-center rounded-2xl bg-sun text-ink"><Coins className="h-5 w-5" /></span>
            <div>
              <div className="font-display text-lg text-ink">看广告 · 得积分</div>
              <div className="text-[11px] leading-5 text-muted">首页即可看广告攒积分；积分可在狼人杀 / 杀手 3.0 里兑换任意身份牌。</div>
            </div>
          </div>
          <button type="button" onClick={() => setAdOpen(true)} className="cartoon-button inline-flex items-center gap-2 rounded-xl bg-ink px-4 py-2.5 text-xs font-semibold text-white">
            <Play className="h-3.5 w-3.5" /> 看广告领积分
          </button>
        </section>

        <section className="cartoon-card relative mt-8 rounded-[1.75rem] bg-white/80 px-5 py-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <BookOpen className="h-4 w-4 text-case" />
              <span className="font-display text-sm">第一次来？</span>
              <span className="text-[11px] text-muted">点「一键演示」，系统会自动登录并开一桌。</span>
            </div>
            <span className="rounded-full border border-ink/15 bg-cream px-3 py-1 font-mono text-[9px] text-muted">NO SIGN-UP · QUICK START</span>
          </div>
        </section>
      </main>

      <AdRewardDialog
        open={adOpen}
        token={portalToken}
        onClose={() => setAdOpen(false)}
        onWallet={setWallet}
        ensureToken={ensurePortalToken}
      />

      <footer className="relative mt-8 flex flex-wrap items-center justify-between gap-2 border-t-2 border-ink/10 pt-4 font-mono text-[9px] tracking-[.12em] text-muted/70">
        <span>MOONLIGHT PLAYROOM · TWO TABLES</span>
        <span>WEREWOLF / KILLER 3.0</span>
      </footer>
    </div>
  )
}
