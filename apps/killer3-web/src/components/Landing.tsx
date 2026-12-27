import { useState } from 'react'
import { Archive, BriefcaseBusiness, Coins, Dices, Eye, FileSearch, Fingerprint, Home, LogIn, Shield, Stamp } from 'lucide-react'
import { IdentityRedeemDialog } from '@/components/IdentityRedeemDialog'
import { APP_CONFIG } from '@/lib/config'
import { ROLES } from '@/lib/killer3'
import { cn } from '@/lib/utils'

const REDEEM_KEY = 'felix.killer3.redeemed-role.v1'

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
      <header className="flex items-center justify-between border-b border-mutedink/40 pb-4">
        <div className="flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center border-2 border-mutedink bg-ink text-ivory"><BriefcaseBusiness className="h-5 w-5" /></span>
          <div>
            <div className="font-display text-xl tracking-[.12em]">第三档案室</div>
            <div className="font-code text-[9px] tracking-[.26em] text-mutedink">KILLER 3.0 / CASE ARCHIVE</div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <a href={APP_CONFIG.portalUrl} className="inline-flex items-center gap-1 border border-mutedink/40 bg-ivory/70 px-3 py-1.5 font-code text-[9px] text-inkblue hover:bg-ivory">
            <Home className="h-3 w-3" /> 返回首页
          </a>
          <div className="hidden items-center gap-1 border border-mutedink/40 bg-ivory/60 px-3 py-1.5 font-code text-[9px] text-mutedink sm:flex">
            <Shield className="h-3 w-3 text-inkblue" /> 警匪档案 · 机密级
          </div>
        </div>
      </header>

      <main className="grid flex-1 items-center gap-8 py-10 lg:grid-cols-[1.08fr_.92fr]">
        <section>
          <div className="inline-flex items-center gap-2 border border-crimson/50 bg-crimson/5 px-3 py-1 font-code text-[10px] tracking-[.2em] text-crimson">
            <FileSearch className="h-3 w-3" /> CASE FILE 03 · TOP SECRET
          </div>
          <h1 className="mt-5 font-display text-5xl leading-[1.12] text-ink sm:text-6xl">
            档案已经开封，<br /><span className="text-crimson">凶手就在名单里。</span>
          </h1>
          <p className="mt-5 max-w-xl text-sm leading-7 text-mutedink">
            杀手、警察、医生、狙击手与平民，六到十六个身份写进同一份卷宗。
            夜间行动、交叉证词、投票结案——这里只服务《杀手 3.0》档案桌。
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <button type="button" disabled={busy} onClick={handleCreate} className="inline-flex items-center gap-2 border-2 border-mutedink bg-ink px-5 py-3 text-sm tracking-wide text-ivory shadow-[4px_5px_0_rgba(37,34,32,.18)] hover:bg-ink/90 disabled:opacity-60">
              <Archive className="h-4 w-4" /> {busy ? '整理档案…' : `建立 ${seats} 人档案`}
            </button>
            <button type="button" disabled={busy} onClick={handleMatch} className="inline-flex items-center gap-2 border border-mutedink/70 bg-ivory px-5 py-3 text-sm tracking-wide text-ink hover:bg-parchment disabled:opacity-60">
              <Dices className="h-4 w-4 text-inkblue" /> 匹配队列
            </button>
            <button type="button" disabled={busy} onClick={() => setRedeemOpen(true)} className="inline-flex items-center gap-2 border border-inkblue/60 bg-inkblue/5 px-4 py-3 text-sm text-inkblue hover:bg-inkblue/10 disabled:opacity-50">
              <Coins className="h-4 w-4" /> 积分兑换身份
              {redeemedRole && <span className="border border-inkblue/40 bg-ivory px-2 py-0.5 font-code text-[10px]">{ROLES[redeemedRole]?.label ?? redeemedRole}</span>}
            </button>
            <button type="button" disabled={busy} onClick={handleDemo} className="inline-flex items-center gap-2 border border-inkblue/50 bg-inkblue/5 px-4 py-3 text-sm text-inkblue hover:bg-inkblue/10 disabled:opacity-50">
              <LogIn className="h-4 w-4" /> 演示模式
            </button>
          </div>
          <div className="mt-5 flex items-center gap-2 font-code text-[10px] text-mutedink">
            <span>档案人数</span>
            {[6, 9, 12, 16].map((n) => (
              <button key={n} type="button" onClick={() => setSeats(n)} className={cn('border px-2.5 py-1', seats === n ? 'border-inkblue bg-inkblue text-ivory' : 'border-mutedink/40 bg-ivory text-mutedink')}>{n}</button>
            ))}
            <span className="ml-1 text-mutedink/65">默认 12 人标准档案 · 支持 16 人局</span>
          </div>
        </section>

        <section className="paper-card relative overflow-hidden p-6">
          <div className="pointer-events-none absolute inset-0 texture-grain opacity-35" />
          <div className="absolute -right-4 -top-4 h-20 w-20 rotate-12 border-4 border-crimson/60 text-center font-display text-[10px] leading-[5rem] text-crimson/70">CONFIDENTIAL</div>
          <div className="relative">
            <div className="flex items-center justify-between border-b border-mutedink/30 pb-3">
              <h2 className="font-display text-lg tracking-wide">入档登记</h2>
              <span className="font-code text-[8px] tracking-[.2em] text-mutedink">FORM 03-A</span>
            </div>
            <div className="mt-4 space-y-3">
              <button type="button" onClick={handleCreate} disabled={busy} className="flex w-full items-center gap-3 border border-mutedink/50 bg-ivory/70 px-4 py-3 text-left hover:border-inkblue disabled:opacity-50">
                <span className="flex h-9 w-9 items-center justify-center border border-mutedink/40 text-inkblue"><Fingerprint className="h-4 w-4" /></span>
                <span><span className="block font-display text-sm">新建案件档案</span><span className="block text-[10px] text-mutedink">{seats} 个席位 · 自动补齐本地游客</span></span>
              </button>
              <button type="button" onClick={handleMatch} className="flex w-full items-center gap-3 border border-mutedink/50 bg-ivory/70 px-4 py-3 text-left hover:border-inkblue">
                <span className="flex h-9 w-9 items-center justify-center border border-mutedink/40 text-inkblue"><Dices className="h-4 w-4" /></span>
                <span><span className="block font-display text-sm">进入匹配队列</span><span className="block text-[10px] text-mutedink">满员自动建档 · 仅限杀手 3.0</span></span>
              </button>
              <div className="border border-mutedink/50 bg-ivory/50 px-4 py-3">
                <div className="flex items-center gap-2 font-code text-[10px] text-mutedink"><Eye className="h-3.5 w-3.5 text-inkblue" /> 旁听 / 观战只读</div>
                <div className="mt-2 flex gap-2">
                  <input value={roomId} onChange={(e) => setRoomId(e.target.value.trim())} placeholder="输入案件编号" className="min-w-0 flex-1 border border-mutedink/40 bg-ivory px-2.5 py-2 font-code text-xs outline-none focus:border-inkblue" />
                  <button type="button" disabled={!roomId} onClick={() => onSpectate(roomId)} className="border border-inkblue/50 bg-inkblue/5 px-3 py-2 text-xs text-inkblue disabled:opacity-40">旁听</button>
                </div>
              </div>
            </div>
            <div className="mt-5 flex items-start gap-2 border border-mutedink/30 bg-parchment/60 px-3 py-2 font-code text-[9px] leading-5 text-mutedink">
              <Stamp className="mt-0.5 h-3.5 w-3.5 shrink-0 text-crimson" />
              <span>身份、验人结果、空针记录与狙击子弹只读取当前 PlayerView；其他档案默认封存。</span>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-mutedink/30 pt-4 text-center font-code text-[9px] tracking-[.16em] text-mutedink/70">
        ARCHIVE 03 · KILLER 3.0 PLAYER CLIENT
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
