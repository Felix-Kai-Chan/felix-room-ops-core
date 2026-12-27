import { useState } from 'react'
import { BookOpen, Coins, Crown, Dices, DoorOpen, Eye, Home, LogIn, Moon, Sparkles, Users } from 'lucide-react'
import { IdentityRedeemDialog } from '@/components/IdentityRedeemDialog'
import { APP_CONFIG } from '@/lib/config'
import { ROLES } from '@/lib/werewolf'
import { cn } from '@/lib/utils'

const REDEEM_KEY = 'felix.werewolf.redeemed-role.v1'

function loadRedeemedRole(): string | null {
  try {
    return localStorage.getItem(REDEEM_KEY)
  } catch {
    return null
  }
}

function saveRedeemedRole(role: string | null) {
  try {
    if (role) localStorage.setItem(REDEEM_KEY, role)
    else localStorage.removeItem(REDEEM_KEY)
  } catch {
    // Storage may be unavailable; the in-memory state still works.
  }
}

interface LandingProps {
  busy: boolean
  onCreate: (seats: number) => void
  onMatch: () => void
  onDemo: () => void
  onSpectate: (roomId: string) => void
}

export function Landing({ busy, onCreate, onMatch, onDemo, onSpectate }: LandingProps) {
  const [seats, setSeats] = useState(12)
  const [roomId, setRoomId] = useState('')
  const [redeemOpen, setRedeemOpen] = useState(false)
  const [redeemedRole, setRedeemedRole] = useState<string | null>(() => loadRedeemedRole())

  function clearRedeemedRole() {
    saveRedeemedRole(null)
    setRedeemedRole(null)
  }

  function handleCreate() {
    clearRedeemedRole()
    onCreate(seats)
  }

  function handleMatch() {
    clearRedeemedRole()
    onMatch()
  }

  function handleDemo() {
    clearRedeemedRole()
    onDemo()
  }
  return (
    <div className="mx-auto flex min-h-screen w-full max-w-6xl flex-col px-5 py-8">
      <header className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-full border border-gold-deep/50 bg-ivory/70 text-gold-deep shadow-sm"><Moon className="h-5 w-5" /></span>
          <div>
            <div className="font-display text-xl tracking-[.16em]">月蚀庄园</div>
            <div className="font-code text-[9px] tracking-[.28em] text-mutedink">WEREWOLF · CLASSIC</div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <a href={APP_CONFIG.portalUrl} className="inline-flex items-center gap-1 rounded-full border border-gold/40 bg-ivory/60 px-3 py-1.5 text-[10px] text-gold-deep hover:bg-ivory">
            <Home className="h-3 w-3" /> 返回首页
          </a>
          <div className="hidden items-center gap-1 rounded-full border border-gold/40 bg-ivory/50 px-3 py-1.5 text-[10px] text-mutedink sm:flex">
            <Sparkles className="h-3 w-3 text-gold-deep" /> 暖光古典 · 羊皮纸牌桌
          </div>
        </div>
      </header>

      <main className="grid flex-1 items-center gap-8 py-10 lg:grid-cols-[1.05fr_.95fr]">
        <section>
          <div className="inline-flex items-center gap-2 rounded-full border border-gold/45 bg-ivory/55 px-3 py-1 font-code text-[10px] tracking-[.18em] text-gold-deep">
            <Crown className="h-3 w-3" /> CLASSIC 6–16 · 预女猎白
          </div>
          <h1 className="mt-5 font-display text-5xl leading-[1.15] tracking-wide text-ink sm:text-6xl">
            月升之后，<br /><span className="text-crimson">无人可以沉默。</span>
          </h1>
          <p className="mt-5 max-w-xl text-sm leading-7 text-mutedink">
            一张牌桌，六到十六个座位。狼人在夜色里睁眼，神职在烛光下交换眼神。
            这是专属于《狼人杀》的玩家桌——从入席到终局，只讲一个故事。
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <button type="button" disabled={busy} onClick={handleCreate} className="inline-flex items-center gap-2 rounded-md border border-gold-deep/60 bg-gold-deep px-5 py-3 text-sm tracking-wide text-ivory shadow-[0_12px_24px_-14px_rgba(184,134,11,.8)] hover:bg-gold-deep/90 disabled:opacity-60">
              <DoorOpen className="h-4 w-4" /> {busy ? '布置牌桌…' : `创建 ${seats} 人房间`}
            </button>
            <button type="button" disabled={busy} onClick={handleMatch} className="inline-flex items-center gap-2 rounded-md border border-gold/60 bg-ivory/70 px-5 py-3 text-sm tracking-wide text-ink hover:bg-ivory disabled:opacity-60">
              <Dices className="h-4 w-4 text-gold-deep" /> 匹配队列
            </button>
            <button type="button" disabled={busy} onClick={() => setRedeemOpen(true)} className="inline-flex items-center gap-2 rounded-md border border-gold-deep/45 bg-gold/10 px-4 py-3 text-sm text-gold-deep hover:bg-gold/20 disabled:opacity-50">
              <Coins className="h-4 w-4" /> 积分兑换身份
              {redeemedRole && <span className="rounded-full border border-gold-deep/40 bg-ivory/80 px-2 py-0.5 font-code text-[10px]">{ROLES[redeemedRole]?.label ?? redeemedRole}</span>}
            </button>
            <button type="button" disabled={busy} onClick={handleDemo} className="inline-flex items-center gap-2 rounded-md border border-inkblue/35 bg-inkblue/5 px-4 py-3 text-sm text-inkblue hover:bg-inkblue/10 disabled:opacity-50">
              <LogIn className="h-4 w-4" /> 演示模式
            </button>
          </div>
          <div className="mt-5 flex items-center gap-2 text-[11px] text-mutedink">
            <span>入座人数</span>
            {[6, 9, 12, 16].map((n) => (
              <button key={n} type="button" onClick={() => setSeats(n)} className={cn('rounded-full border px-2.5 py-1 font-code', seats === n ? 'border-gold-deep bg-gold/15 text-gold-deep' : 'border-gold/35 bg-ivory/50')}>{n}</button>
            ))}
            <span className="ml-1 text-mutedink/70">默认 12 人标准板 · 支持 16 人局</span>
          </div>
        </section>

        <section className="paper-card relative overflow-hidden rounded-2xl p-6">
          <div className="pointer-events-none absolute inset-0 texture-grain opacity-40" />
          <div className="relative">
            <div className="flex items-center justify-between">
              <h2 className="font-display text-2xl tracking-wide">入席方式</h2>
              <span className="font-code text-[9px] tracking-[.2em] text-mutedink">THE PARLOR</span>
            </div>
            <div className="mt-5 space-y-3">
              <button type="button" onClick={handleCreate} disabled={busy} className="flex w-full items-center gap-3 rounded-xl border border-gold/35 bg-ivory/65 px-4 py-3 text-left hover:border-gold-deep/60 disabled:opacity-50">
                <span className="flex h-9 w-9 items-center justify-center rounded-full border border-gold/40 text-gold-deep"><Users className="h-4 w-4" /></span>
                <span><span className="block font-display text-sm">开一间新牌桌</span><span className="block text-[10px] text-mutedink">{seats} 个座位 · 本地自动补齐游客</span></span>
              </button>
              <button type="button" onClick={handleMatch} className="flex w-full items-center gap-3 rounded-xl border border-gold/35 bg-ivory/65 px-4 py-3 text-left hover:border-gold-deep/60">
                <span className="flex h-9 w-9 items-center justify-center rounded-full border border-gold/40 text-gold-deep"><Dices className="h-4 w-4" /></span>
                <span><span className="block font-display text-sm">加入匹配队列</span><span className="block text-[10px] text-mutedink">满员自动开局 · 专属牌桌</span></span>
              </button>
              <div className="rounded-xl border border-gold/35 bg-ivory/45 px-4 py-3">
                <div className="flex items-center gap-2 text-xs text-mutedink"><Eye className="h-3.5 w-3.5 text-inkblue" /> 观战只读</div>
                <div className="mt-2 flex gap-2">
                  <input value={roomId} onChange={(e) => setRoomId(e.target.value.trim())} placeholder="输入房间 ID" className="min-w-0 flex-1 rounded-md border border-gold/35 bg-ivory px-2.5 py-2 font-code text-xs outline-none focus:border-gold-deep" />
                  <button type="button" disabled={!roomId} onClick={() => onSpectate(roomId)} className="rounded-md border border-inkblue/35 bg-inkblue/5 px-3 py-2 text-xs text-inkblue disabled:opacity-40">观战</button>
                </div>
              </div>
            </div>
            <div className="mt-5 flex items-start gap-2 rounded-lg border border-gold/25 bg-parchment/55 px-3 py-2 text-[10px] leading-5 text-mutedink">
              <BookOpen className="mt-0.5 h-3.5 w-3.5 shrink-0 text-gold-deep" />
              <span>全部身份、夜间情报与事件严格来自当前 PlayerView 投影；观战视角不会泄露隐藏身份。</span>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-gold/30 pt-4 text-center font-code text-[9px] tracking-[.16em] text-mutedink/70">
        NOCTURNE MANOR · WEREWOLF PLAYER CLIENT
      </footer>

      <IdentityRedeemDialog
        open={redeemOpen}
        onClose={() => setRedeemOpen(false)}
        onRedeemed={(role) => {
          saveRedeemedRole(role)
          setRedeemedRole(role)
        }}
      />
    </div>
  )
}
