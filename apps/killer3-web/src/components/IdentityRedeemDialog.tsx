import { useEffect, useState } from 'react'
import { Check, Coins, Loader2, Play, Sparkles, X } from 'lucide-react'
import { toast } from 'sonner'

import { AdRewardDialog } from '@/components/AdRewardDialog'
import * as api from '@/lib/api'
import { APP_CONFIG } from '@/lib/config'
import { ensurePlayerGuest } from '@/lib/player'
import type { RewardConfig, Wallet } from '@/lib/types'
import { ROLES } from '@/lib/killer3'
import { cn } from '@/lib/utils'

interface IdentityRedeemDialogProps {
  open: boolean
  onClose: () => void
  onRedeemed: (role: string) => void
}

const ROLE_ORDER = ['killer', 'police', 'doctor', 'sniper', 'civilian']
const FACTION_LABEL: Record<string, string> = {
  killer: '杀手阵营',
  special: '特殊职业 · 好人阵营',
  village: '平民 · 好人阵营',
  unknown: '未知',
}

export function IdentityRedeemDialog({ open, onClose, onRedeemed }: IdentityRedeemDialogProps) {
  const [token, setToken] = useState<string | null>(null)
  const [wallet, setWallet] = useState<Wallet | null>(null)
  const [cfg, setCfg] = useState<RewardConfig | null>(null)
  const [selected, setSelected] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [redeemed, setRedeemed] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [adOpen, setAdOpen] = useState(false)

  const cost = cfg?.identity_cost ?? 20
  const adPoints = cfg?.points ?? 20

  useEffect(() => {
    if (!open) {
      setSelected(null)
      setRedeemed(null)
      setError(null)
      setAdOpen(false)
      setBusy(false)
      return
    }
    let cancelled = false
    setError(null)
    setSelected(null)
    setRedeemed(null)
    ;(async () => {
      try {
        const guest = await ensurePlayerGuest()
        const [config, current] = await Promise.all([api.rewardConfig(), api.getWallet(guest.token)])
        if (cancelled) return
        setToken(guest.token)
        setCfg(config)
        setWallet(current)
      } catch (err) {
        if (!cancelled) setError(api.describeApiError(err))
      }
    })()
    return () => {
      cancelled = true
    }
  }, [open])

  async function redeem() {
    if (!token || !selected || busy) return
    setBusy(true)
    setError(null)
    try {
      const res = await api.redeemIdentity(token, APP_CONFIG.ruleset, selected)
      setWallet(res.wallet)
      setRedeemed(res.role)
      onRedeemed(res.role)
      toast.success('身份牌已兑换', {
        description: `${ROLES[res.role]?.label ?? res.role} · 下一局自动生效`,
      })
    } catch (err) {
      setError(api.describeApiError(err))
    } finally {
      setBusy(false)
    }
  }

  if (!open) return null

  const insufficient = Boolean(wallet && wallet.points < cost)

  return (
    <>
      <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/25 p-4 backdrop-blur-sm">
        <div className="paper-card relative flex max-h-[92vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl p-6">
          <button type="button" onClick={onClose} className="absolute right-4 top-4 text-mutedink hover:text-ink" aria-label="关闭">
            <X className="h-4 w-4" />
          </button>

          <div className="flex flex-wrap items-start justify-between gap-3 pr-8">
            <div className="flex items-center gap-3">
              <span className="flex h-11 w-11 items-center justify-center rounded-full border border-gold-deep/40 bg-gold/10 text-gold-deep"><Coins className="h-5 w-5" /></span>
              <div>
                <h2 className="font-display text-2xl tracking-wide">积分兑换身份牌</h2>
                <p className="text-xs text-mutedink">选择一张身份牌，下一局入场时自动生效</p>
              </div>
            </div>
            <div className="flex items-center gap-2 rounded-full border border-gold/40 bg-ivory/70 px-3 py-1.5 text-[11px] text-gold-deep">
              <Coins className="h-3.5 w-3.5" />
              <span className="font-code">{wallet ? wallet.points : '…'}</span>
              <span>积分</span>
            </div>
          </div>

          <div className="mt-4 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-gold/30 bg-parchment/60 px-4 py-2.5 text-[11px] text-mutedink">
            <span>每张身份牌消耗 <b className="text-gold-deep">{cost}</b> 积分，所有身份牌均可选择。</span>
            <button
              type="button"
              disabled={!token}
              onClick={() => setAdOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-full border border-gold-deep/45 bg-gold/10 px-3 py-1.5 text-[11px] text-gold-deep hover:bg-gold/20 disabled:opacity-50"
            >
              <Play className="h-3 w-3" /> 看广告 +{adPoints} 积分
            </button>
          </div>

          {error && <p className="mt-3 rounded border border-crimson/25 bg-crimson/5 px-2 py-1.5 text-[10px] text-crimson">{error}</p>}
          {redeemed && (
            <p className="mt-3 flex items-center gap-1.5 rounded border border-gold-deep/35 bg-gold/10 px-3 py-2 text-xs text-gold-deep">
              <Check className="h-3.5 w-3.5" /> 已兑换「{ROLES[redeemed]?.label ?? redeemed}」，下一局入场自动生效。
            </p>
          )}

          <div className="mt-4 grid flex-1 gap-3 overflow-y-auto pr-1 sm:grid-cols-2 lg:grid-cols-3">
            {ROLE_ORDER.map((roleId) => {
              const meta = ROLES[roleId]
              if (!meta) return null
              const active = selected === roleId
              return (
                <button
                  key={roleId}
                  type="button"
                  onClick={() => {
                    setSelected(roleId)
                    setRedeemed(null)
                    setError(null)
                  }}
                  className={cn(
                    'relative flex flex-col items-start gap-2 rounded-xl border-2 px-4 py-3 text-left transition',
                    active ? 'border-gold-deep bg-gold/10 shadow-[0_8px_20px_-14px_rgba(184,134,11,.8)]' : 'border-gold/30 bg-ivory/60 hover:border-gold-deep/50',
                  )}
                >
                  <div className="flex w-full items-center justify-between gap-2">
                    <span className="flex h-11 w-11 items-center justify-center rounded-full font-display text-xl text-white shadow-sm" style={{ background: meta.accent }}>
                      {meta.glyph}
                    </span>
                    {active && <span className="rounded-full border border-gold-deep/50 bg-gold/15 px-2 py-0.5 font-code text-[9px] text-gold-deep">已选择</span>}
                  </div>
                  <div>
                    <div className="font-display text-lg tracking-wide text-ink">{meta.label}</div>
                    <div className="font-code text-[9px] tracking-[.16em] text-mutedink">{meta.english}</div>
                  </div>
                  <div className="rounded-full border border-gold/30 bg-white/70 px-2 py-0.5 font-code text-[9px] text-mutedink">{FACTION_LABEL[meta.faction] ?? meta.faction}</div>
                  <p className="text-[11px] leading-5 text-mutedink">{meta.blurb}</p>
                  <div className="mt-auto flex w-full items-center justify-between border-t border-gold/25 pt-2 font-code text-[10px] text-gold-deep">
                    <span>{roleId}</span>
                    <span>{cost} 积分</span>
                  </div>
                </button>
              )
            })}
          </div>

          <div className="mt-5 flex flex-wrap items-center justify-between gap-3">
            <div className="text-[10px] text-mutedink">
              {insufficient ? '积分不足，先看广告领取积分。' : '兑换后身份牌将在下一局生效，若该身份席位已满则自动顺延为随机补位。'}
            </div>
            <div className="flex items-center gap-2">
              <button type="button" onClick={onClose} className="rounded-md px-3 py-2 text-xs text-mutedink hover:text-ink">取消</button>
              <button
                type="button"
                disabled={!selected || !token || busy}
                onClick={() => void redeem()}
                className="inline-flex items-center gap-2 rounded-md border border-gold-deep/50 bg-gold-deep px-4 py-2 text-xs tracking-wide text-ivory hover:bg-gold-deep/90 disabled:opacity-50"
              >
                {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
                {busy ? '兑换中…' : `兑换身份牌（${cost} 积分）`}
              </button>
            </div>
          </div>
        </div>
      </div>

      <AdRewardDialog
        open={adOpen}
        token={token}
        onClose={() => {
          setAdOpen(false)
          if (token) void api.getWallet(token).then(setWallet).catch(() => undefined)
        }}
        onWallet={(next) => setWallet(next)}
        ensureToken={async () => {
          if (token) return token
          const guest = await ensurePlayerGuest()
          setToken(guest.token)
          return guest.token
        }}
      />
    </>
  )
}
