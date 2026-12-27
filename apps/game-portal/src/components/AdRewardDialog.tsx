import { useEffect, useRef, useState } from 'react'
import { Check, Coins, Loader2, Play, Timer, X } from 'lucide-react'

import * as api from '@/lib/api'
import type { RewardConfig, Wallet } from '@/lib/api'
import { cn } from '@/lib/utils'

interface AdRewardDialogProps {
  open: boolean
  token: string | null
  onClose: () => void
  onWallet: (wallet: Wallet) => void
  ensureToken: () => Promise<string>
}

type Stage = 'idle' | 'playing' | 'claiming' | 'done' | 'error'

export function AdRewardDialog({ open, token, onClose, onWallet, ensureToken }: AdRewardDialogProps) {
  const [cfg, setCfg] = useState<RewardConfig | null>(null)
  const [remaining, setRemaining] = useState(0)
  const [stage, setStage] = useState<Stage>('idle')
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const nonceRef = useRef('')
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null)

  useEffect(() => {
    if (!open) {
      if (timerRef.current) clearInterval(timerRef.current)
      timerRef.current = null
      setStage('idle')
      setRemaining(0)
      setError(null)
      setNotice(null)
      return
    }
    setStage('idle')
    setError(null)
    setNotice(null)
    void api.rewardConfig().then(setCfg).catch((err) => setError(api.describeApiError(err)))
  }, [open])

  useEffect(() => () => { if (timerRef.current) clearInterval(timerRef.current) }, [])

  function start() {
    if (!cfg) return
    setStage('playing')
    setRemaining(cfg.duration_seconds)
    nonceRef.current = crypto.randomUUID()
    if (timerRef.current) clearInterval(timerRef.current)
    timerRef.current = setInterval(() => {
      setRemaining((prev) => {
        if (prev <= 1) {
          if (timerRef.current) clearInterval(timerRef.current)
          timerRef.current = null
          return 0
        }
        return prev - 1
      })
    }, 1000)
  }

  async function claim() {
    setStage('claiming')
    try {
      const auth = token ?? (await ensureToken())
      const wallet = await api.claimMockSSV(auth, 'mock-rewarded-ad', nonceRef.current)
      onWallet(wallet)
      setStage('done')
      setNotice(`积分到账 +${cfg?.points ?? 0} · 当前 ${wallet.points}`)
    } catch (err) {
      setError(api.describeApiError(err))
      setStage('error')
    }
  }

  useEffect(() => {
    if (open && stage === 'playing' && remaining === 0) void claim()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, stage, remaining])

  if (!open) return null
  const steps = cfg?.sequence ?? ['播放广告', 'Mock SSV 回调', '积分到账']
  const stepIndex = stage === 'idle' || stage === 'playing' ? 0 : stage === 'claiming' ? 1 : 2
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/30 p-4 backdrop-blur-sm">
      <div className="cartoon-card w-full max-w-md rounded-[1.75rem] p-6">
        <div className="flex items-start justify-between">
          <div className="flex items-center gap-3">
            <span className="cartoon-button flex h-11 w-11 items-center justify-center rounded-2xl bg-sun text-ink"><Coins className="h-5 w-5" /></span>
            <div>
              <h2 className="font-display text-2xl text-ink">看广告领积分</h2>
              <p className="text-xs text-muted">月光游戏厅 · Mock 播放器</p>
            </div>
          </div>
          <button type="button" onClick={onClose} className="text-muted hover:text-ink" aria-label="关闭"><X className="h-4 w-4" /></button>
        </div>

        <div className="mt-5 aspect-video overflow-hidden rounded-2xl border-2 border-ink/20 bg-gradient-to-br from-[#2c2a3a] via-[#4a4560] to-[#151320] p-5 text-white">
          <div className="flex h-full flex-col items-center justify-center text-center">
            <div className="font-mono text-[10px] tracking-[.3em] text-sun/90">MOCK REWARDED AD</div>
            <div className="mt-2 font-display text-2xl tracking-[.12em]">月光游戏厅 · 特约</div>
            <div className="mt-3 font-mono text-4xl text-sun">{stage === 'playing' ? String(remaining).padStart(2, '0') : stage === 'done' ? '✓' : '—'}</div>
            <p className="mt-2 text-xs text-white/70">{stage === 'playing' ? '请保持页面开启' : stage === 'done' ? `已领取 ${cfg?.points ?? 0} 积分` : '点击下方按钮播放广告'}</p>
          </div>
        </div>

        <ol className="mt-4 grid grid-cols-3 gap-2">
          {steps.map((step, i) => (
            <li key={step} className={cn('rounded-xl border-2 px-2 py-2 text-center text-[10px]', i <= stepIndex ? 'border-ink/70 bg-sun/40 text-ink' : 'border-ink/15 bg-cream text-muted')}>
              <span className="mx-auto mb-1 flex h-5 w-5 items-center justify-center rounded-full border border-current font-mono text-[9px]">{i < stepIndex ? <Check className="h-3 w-3" /> : i + 1}</span>
              {step}
            </li>
          ))}
        </ol>

        {notice && <p className="mt-3 rounded-xl border-2 border-ink/20 bg-sun/30 px-2 py-1.5 text-[10px] font-semibold text-ink">{notice}</p>}
        {error && <p className="mt-3 rounded-xl border-2 border-wolf/30 bg-wolf/10 px-2 py-1.5 text-[10px] text-wolf">{error}</p>}

        <div className="mt-5 flex items-center justify-between gap-2">
          <div className="flex items-center gap-1 font-mono text-[10px] text-muted"><Timer className="h-3 w-3" /> {cfg ? `${cfg.duration_seconds}s · +${cfg.points}` : '加载配置…'}</div>
          <button
            type="button"
            disabled={!cfg || stage === 'playing' || stage === 'claiming' || stage === 'done'}
            onClick={start}
            className="cartoon-button inline-flex items-center gap-2 rounded-xl bg-ink px-4 py-2 text-xs font-semibold text-white disabled:opacity-50"
          >
            {stage === 'playing' || stage === 'claiming' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
            {stage === 'playing' ? '播放中…' : stage === 'claiming' ? 'SSV 校验中…' : stage === 'done' ? '已领取' : '播放广告'}
          </button>
        </div>
        <p className="mt-3 text-center text-[9px] text-muted/70">倒计时与奖励由后台配置下发；当前为 Mock SSV，不产生真实广告收益。</p>
      </div>
    </div>
  )
}
