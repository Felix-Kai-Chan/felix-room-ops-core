import { useEffect, useMemo, useState } from 'react'
import {
  Coins,
  Crown,
  Feather,
  Home,
  LogOut,
  Moon,
  RefreshCw,
  Users,
  Wifi,
  WifiOff,
} from 'lucide-react'

import { AdRewardDialog } from '@/components/AdRewardDialog'
import { ActionBar } from '@/components/ActionBar'
import { CommentaryScroll } from '@/components/CommentaryScroll'
import { EventFeed } from '@/components/EventFeed'
import { DemoStoryPanel } from '@/components/DemoStoryPanel'
import { EndgameReveal } from '@/components/EndgameReveal'
import { Landing } from '@/components/Landing'
import { MatchmakingDialog } from '@/components/MatchmakingDialog'
import { PhaseBanner } from '@/components/PhaseBanner'
import { PrivateIntel } from '@/components/PrivateIntel'
import { SeatBoard } from '@/components/SeatBoard'
import { SpectateScreen } from '@/components/SpectateScreen'
import { useCommentary } from '@/hooks/use-commentary'
import { useDemoDirector } from '@/hooks/use-demo-director'
import { useRoomSession } from '@/hooks/use-room-session'
import * as api from '@/lib/api'
import { APP_CONFIG } from '@/lib/config'
import type { Guest, Wallet } from '@/lib/types'
import type { ViewerActionSpec } from '@/lib/format'
import { cn } from '@/lib/utils'
import { phaseMeta } from '@/lib/werewolf'

export default function App() {
  const session = useRoomSession()
  const [demoRequested, setDemoRequested] = useState(() => new URLSearchParams(window.location.search).get(APP_CONFIG.demoFlag) === APP_CONFIG.demoValue)
  const demoStory = useDemoDirector({ enabled: demoRequested, roomId: session.roomId, identities: session.identities })
  const [pending, setPending] = useState<ViewerActionSpec | null>(null)
  const [matchOpen, setMatchOpen] = useState(false)
  const [adOpen, setAdOpen] = useState(false)
  const [spectateRoom, setSpectateRoom] = useState<string | null>(null)
  const [wallet, setWallet] = useState<Wallet | null>(null)
  const [adToken, setAdToken] = useState<string | null>(null)

  const isNight = session.view?.phase === 'night'

  useEffect(() => {
    const root = document.documentElement
    root.classList.toggle('night', isNight)
    return () => root.classList.remove('night')
  }, [isNight])

  const activeToken = session.activeIdentity?.token ?? null
  const commentary = useCommentary(activeToken, session.roomId, session.cursorSeq)

  useEffect(() => {
    if (!activeToken) {
      setWallet(null)
      return
    }
    void api.getWallet(activeToken).then(setWallet).catch(() => undefined)
  }, [activeToken])

  useEffect(() => {
    setPending(null)
  }, [session.view?.phase, session.view?.round, session.view?.finished])

  const targetIds = useMemo(
    () => new Set(session.view?.players.map((p) => p.id) ?? []),
    [session.view],
  )

  async function onTarget(playerId: string) {
    if (!pending || !targetIds.has(playerId)) return
    const spec = pending
    setPending(null)
    await session.submitAction(spec.type, playerId).catch(() => undefined)
  }

  async function onMatched(guest: Guest, roomId: string) {
    await session.adoptMatched(roomId, guest)
  }

  async function ensureAdToken(): Promise<string> {
    if (activeToken) return activeToken
    if (adToken) return adToken
    const guest = await api.issueGuest()
    setAdToken(guest.token)
    const w = await api.getWallet(guest.token)
    setWallet(w)
    return guest.token
  }

  if (spectateRoom) {
    return <SpectateScreen roomId={spectateRoom} onExit={() => setSpectateRoom(null)} />
  }

  if (session.booting) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <div className="paper-card rounded-xl px-8 py-6 text-center">
          <Moon className="mx-auto h-8 w-8 animate-pulse text-gold-deep" />
          <p className="mt-3 font-display text-lg tracking-wide">正在点亮牌桌烛火…</p>
        </div>
      </div>
    )
  }

  if (!session.meta) {
    return (
      <>
        <Landing busy={session.creating} onCreate={(seats) => { setDemoRequested(false); void session.createRoom({ ruleSet: APP_CONFIG.ruleset, seats }) }} onDemo={() => { setDemoRequested(true); void session.createRoom({ ruleSet: APP_CONFIG.ruleset, seats: 16 }) }} onMatch={() => setMatchOpen(true)} onSpectate={setSpectateRoom} />
        <MatchmakingDialog open={matchOpen} onClose={() => setMatchOpen(false)} onMatched={(g, roomId) => void onMatched(g, roomId)} />
      </>
    )
  }

  if (!session.view) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <div className="paper-card rounded-xl px-8 py-6 text-center">
          <Moon className="mx-auto h-8 w-8 animate-pulse text-gold-deep" />
          <p className="mt-3 font-display text-lg tracking-wide">正在铺开牌桌…</p>
        </div>
      </div>
    )
  }

  const view = session.view
  const connLive = session.conn === 'live'
  const viewerMeta = phaseMeta(view.phase)

  return (
    <div className="mx-auto min-h-screen w-full max-w-[1380px] px-4 pb-8 pt-5 lg:px-8">
      <header className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 items-center justify-center rounded-full border border-gold-deep/45 bg-ivory/65 text-gold-deep shadow-sm"><Moon className="h-5 w-5" /></span>
          <div>
            <div className="font-display text-xl tracking-[.12em]">月蚀庄园</div>
            <div className="font-code text-[9px] tracking-[.22em] text-mutedink">WEREWOLF · {view.room_id}</div>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <span className={cn('inline-flex items-center gap-1 rounded-full border px-3 py-1.5 text-[10px]', connLive ? 'border-inkblue/30 bg-inkblue/5 text-inkblue' : 'border-crimson/30 bg-crimson/5 text-crimson')}>
            {connLive ? <Wifi className="h-3 w-3" /> : <WifiOff className="h-3 w-3" />}
            {session.conn === 'live' ? 'LIVE' : session.conn === 'reconnecting' ? 'BACKFILL' : 'OFFLINE'}
          </span>
          <span className="rounded-full border border-gold/40 bg-ivory/55 px-3 py-1.5 font-code text-[10px] text-mutedink">
            seq {session.cursorSeq}/{session.serverSeq}{session.missingSeq ? ` · 缺 ${session.missingSeq}` : ''}
          </span>
          <a href={APP_CONFIG.portalUrl} className="inline-flex items-center gap-1.5 rounded-full border border-gold/40 bg-ivory/60 px-3 py-1.5 text-[10px] text-inkblue hover:bg-ivory">
            <Home className="h-3 w-3" /> 返回首页
          </a>
          <button type="button" onClick={() => setAdOpen(true)} className="inline-flex items-center gap-1.5 rounded-full border border-gold/45 bg-ivory/65 px-3 py-1.5 text-[10px] text-gold-deep hover:bg-ivory">
            <Coins className="h-3 w-3" /> {wallet ? `${wallet.points} 积分` : '看广告领积分'}
          </button>
          <button type="button" onClick={session.leaveSession} className="inline-flex items-center gap-1.5 rounded-full border border-gold/35 bg-ivory/55 px-3 py-1.5 text-[10px] text-mutedink hover:text-ink">
            <LogOut className="h-3 w-3" /> 离席
          </button>
        </div>
      </header>

      <div className="mb-4 flex flex-wrap items-center justify-between gap-2 text-[10px] text-mutedink">
        <div className="flex items-center gap-2">
          <Crown className="h-3.5 w-3.5 text-gold-deep" />
          <span className="font-display text-sm tracking-wide">预女猎白 · {view.players.length} 人经典板</span>
          <span className="rounded-full border border-gold/35 px-2 py-0.5 font-code">专属牌桌</span>
        </div>
        <div className="flex items-center gap-1">
          <Users className="h-3 w-3" />
          <span>演示视角</span>
          <select
            value={session.activeSeat}
            onChange={(e) => void session.switchViewer(Number(e.target.value))}
            disabled={session.identities.length <= 1}
            className="rounded border border-gold/35 bg-ivory/70 px-2 py-1 font-code text-[10px] text-ink outline-none"
          >
            {session.identities.map((identity, i) => (
              <option key={identity.playerId} value={i}>Seat {String(i + 1).padStart(2, '0')}</option>
            ))}
          </select>
          {view.finished && <span className="ml-2 text-crimson">终局</span>}
        </div>
      </div>

      <PhaseBanner view={view} />

      {demoStory && <DemoStoryPanel story={demoStory} />}
      <EndgameReveal view={view} events={session.events} demoEnded={Boolean(demoStory?.done)} />

      <div className="mt-4 grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
        <main className="min-w-0 space-y-4">
          <ActionBar view={view} pending={pending} busy={session.busy} onPick={setPending} onAdvance={() => void session.advancePhase()} />
          <div className="paper-card rounded-2xl p-3 sm:p-4">
            <SeatBoard view={view} pending={pending} onTarget={(id) => void onTarget(id)} />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <PrivateIntel view={view} />
            <section className="paper-card rounded-xl px-4 py-3">
              <div className="flex items-center gap-2"><Feather className="h-4 w-4 text-gold-deep" /><h2 className="font-display text-base tracking-wide">当前节令</h2></div>
              <p className="mt-2 font-display text-xl text-ink">{viewerMeta.title}</p>
              <p className="mt-1 text-[11px] leading-5 text-mutedink">{viewerMeta.hint}</p>
              <div className="mt-3 flex items-center justify-between border-t border-gold/25 pt-2 font-code text-[10px] text-mutedink">
                <span>PHASE {view.phase}</span>
                <span>ROUND {view.round}</span>
              </div>
            </section>
          </div>
        </main>

        <aside className="grid min-h-[560px] gap-4 lg:h-[calc(100vh-170px)] lg:grid-rows-2">
          <CommentaryScroll entries={commentary.entries} storyLines={demoStory?.lines ?? []} loading={commentary.loading} error={commentary.error} onRefresh={() => void commentary.refresh()} />
          <EventFeed view={view} events={session.events} />
        </aside>
      </div>

      <MatchmakingDialog open={matchOpen} onClose={() => setMatchOpen(false)} onMatched={(g, roomId) => void onMatched(g, roomId)} />
      <AdRewardDialog open={adOpen} token={activeToken} onClose={() => setAdOpen(false)} onWallet={setWallet} ensureToken={ensureAdToken} />
      <div className="mt-6 flex items-center justify-center gap-2 font-code text-[9px] tracking-[.16em] text-mutedink/60">
        <RefreshCw className="h-3 w-3" /> PRIVATE PROJECTION ONLY · WEREWOLF PLAYER CLIENT
      </div>
    </div>
  )
}
