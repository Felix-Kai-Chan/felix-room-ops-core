import { useEffect, useRef, useState } from 'react'
import { Dices, Loader2, Users, X } from 'lucide-react'
import { toast } from 'sonner'

import * as api from '@/lib/api'
import { APP_CONFIG } from '@/lib/config'
import { ensurePlayerGuest } from '@/lib/player'
import type { Guest, MatchResponse } from '@/lib/types'
import { cn } from '@/lib/utils'

interface MatchmakingDialogProps {
  open: boolean
  onClose: () => void
  onMatched: (guest: Guest, roomId: string) => void
}

export function MatchmakingDialog({ open, onClose, onMatched }: MatchmakingDialogProps) {
  const [seats, setSeats] = useState(APP_CONFIG.defaultSeats)
  const [guest, setGuest] = useState<Guest | null>(null)
  const [state, setState] = useState<MatchResponse | null>(null)
  const [busy, setBusy] = useState(false)
  const [fillDemo, setFillDemo] = useState(true)
  const matchedRef = useRef(false)
  const botTokensRef = useRef<string[]>([])
  const matchedCbRef = useRef(onMatched)
  const closeCbRef = useRef(onClose)

  useEffect(() => { matchedCbRef.current = onMatched }, [onMatched])
  useEffect(() => { closeCbRef.current = onClose }, [onClose])

  useEffect(() => {
    if (!open) {
      matchedRef.current = false
      setGuest(null)
      setState(null)
      setBusy(false)
      botTokensRef.current = []
      return
    }
    setState({ status: 'idle' })
  }, [open])

  useEffect(() => {
    if (!open || !guest || !state || state.status !== 'queued') return
    let cancelled = false
    const tick = async () => {
      try {
        const next = await api.matchmakingStatus(guest.token)
        if (cancelled) return
        setState(next)
        if (next.status === 'matched' && next.room_id && !matchedRef.current) {
          matchedRef.current = true
          toast.success('匹配成功', { description: `进入房间 ${next.room_id}` })
          matchedCbRef.current(guest, next.room_id)
          closeCbRef.current()
        }
        if (next.status === 'idle') {
          setState({ status: 'idle' })
        }
      } catch {
        // transient; next poll retries
      }
    }
    const id = setInterval(tick, 2000)
    return () => {
      cancelled = true
      clearInterval(id)
    }
  }, [open, guest, state?.status])

  useEffect(() => () => {
    // Avoid leaving demo bots in the queue if the dialog unmounts mid-flight.
    void Promise.all(botTokensRef.current.map((token) => api.leaveMatchmaking(token).catch(() => undefined)))
  }, [])

  async function start() {
    setBusy(true)
    try {
      const me = await ensurePlayerGuest()
      setGuest(me)
      if (fillDemo) {
        for (let i = 1; i < seats; i++) {
          const bot = await api.issueGuest()
          botTokensRef.current.push(bot.token)
          await api.joinMatchmaking(bot.token, { rule_set: APP_CONFIG.ruleset, seats })
        }
      }
      const res = await api.joinMatchmaking(me.token, { rule_set: APP_CONFIG.ruleset, seats })
      setState(res)
      if (res.status === 'matched' && res.room_id && !matchedRef.current) {
        matchedRef.current = true
        matchedCbRef.current(me, res.room_id)
        closeCbRef.current()
      }
    } catch (err) {
      toast.error('加入匹配失败', { description: api.describeApiError(err) })
    } finally {
      setBusy(false)
    }
  }

  async function cancel() {
    if (guest && state?.status === 'queued') {
      await api.leaveMatchmaking(guest.token).catch(() => undefined)
    }
    await Promise.all(botTokensRef.current.map((token) => api.leaveMatchmaking(token).catch(() => undefined)))
    botTokensRef.current = []
    onClose()
  }

  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/25 p-4 backdrop-blur-sm">
      <div className="paper-card relative w-full max-w-lg rounded-2xl p-6">
        <button type="button" onClick={() => void cancel()} className="absolute right-4 top-4 text-mutedink hover:text-ink" aria-label="关闭">
          <X className="h-4 w-4" />
        </button>
        <div className="flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-full border border-gold-deep/40 bg-gold/10 text-gold-deep"><Dices className="h-5 w-5" /></span>
          <div>
            <h2 className="font-display text-2xl tracking-wide">案件候审室</h2>
            <p className="text-xs text-mutedink">匹配队列 · 仅限杀手 3.0 档案桌</p>
          </div>
        </div>

        <div className="mt-5 rounded-xl border border-gold/35 bg-ivory/60 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs text-mutedink">入座人数</span>
            <div className="flex gap-2">
              {[6, 9, 12, 16].map((n) => (
                <button
                  key={n}
                  type="button"
                  disabled={Boolean(guest)}
                  onClick={() => setSeats(n)}
                  className={cn('rounded-md border px-3 py-1.5 font-code text-xs', seats === n ? 'border-gold-deep bg-gold/20 text-ink' : 'border-gold/30 bg-ivory text-mutedink')}
                >
                  {n} 人
                </button>
              ))}
            </div>
          </div>
          <label className="mt-4 flex cursor-pointer items-center gap-2 text-xs text-mutedink">
            <input type="checkbox" checked={fillDemo} disabled={Boolean(guest)} onChange={(e) => setFillDemo(e.target.checked)} className="accent-gold-deep" />
            演示模式：自动补齐其余席位（仅用于本地演示）
          </label>
        </div>

        <div className="mt-4 rounded-xl border border-gold/30 bg-parchment/50 px-4 py-3 font-code text-xs text-mutedink">
          <div className="flex justify-between"><span>STATUS</span><span>{state?.status ?? 'idle'}</span></div>
          {state?.position ? <div className="mt-1 flex justify-between"><span>POSITION</span><span>#{state.position}</span></div> : null}
          {state?.ticket?.ticket_id ? <div className="mt-1 flex justify-between gap-4"><span>TICKET</span><span className="truncate">{state.ticket.ticket_id}</span></div> : null}
          {state?.room_id ? <div className="mt-1 flex justify-between gap-4"><span>ROOM</span><span className="truncate">{state.room_id}</span></div> : null}
        </div>

        <div className="mt-5 flex items-center justify-end gap-2">
          <button type="button" onClick={() => void cancel()} className="rounded-md px-3 py-2 text-xs text-mutedink hover:text-ink">取消</button>
          {state?.status === 'queued' ? (
            <span className="inline-flex items-center gap-2 rounded-md border border-gold/40 bg-gold/10 px-4 py-2 text-xs text-gold-deep"><Loader2 className="h-3.5 w-3.5 animate-spin" /> 候客中…</span>
          ) : (
            <button type="button" disabled={busy} onClick={() => void start()} className="inline-flex items-center gap-2 rounded-md border border-gold-deep/50 bg-gold-deep px-4 py-2 text-xs tracking-wide text-ivory hover:bg-gold-deep/90 disabled:opacity-60">
              <Users className="h-3.5 w-3.5" /> {busy ? '入座中…' : '开始匹配'}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
