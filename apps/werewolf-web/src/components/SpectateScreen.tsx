import { useEffect, useRef, useState } from 'react'
import { ArrowLeft, Eye, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'

import * as api from '@/lib/api'
import type { Guest, View } from '@/lib/types'
import { PhaseBanner } from './PhaseBanner'
import { SeatBoard } from './SeatBoard'

export function SpectateScreen({ roomId, onExit }: { roomId: string; onExit: () => void }) {
  const guestRef = useRef<Guest | null>(null)
  const [view, setView] = useState<View | null>(null)
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const isNight = view?.phase === 'night'

  useEffect(() => {
    document.documentElement.classList.toggle('night', isNight)
    return () => document.documentElement.classList.remove('night')
  }, [isNight])


  useEffect(() => {
    let cancelled = false
    let timer: ReturnType<typeof setTimeout> | null = null
    async function tick() {
      try {
        const g = guestRef.current ?? (await api.issueGuest())
        if (cancelled) return
        if (!guestRef.current) guestRef.current = g
        const v = await api.spectate(g.token, roomId)
        if (cancelled) return
        setView(v)
        setError(null)
        setBusy(false)
      } catch (err) {
        if (cancelled) return
        setError(api.describeApiError(err))
        setBusy(false)
      } finally {
        if (!cancelled) timer = setTimeout(tick, 3000)
      }
    }
    void tick()
    return () => {
      cancelled = true
      if (timer) clearTimeout(timer)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [roomId])

  async function manualRefresh() {
    try {
      const g = guestRef.current ?? (await api.issueGuest())
      if (!guestRef.current) guestRef.current = g
      setView(await api.spectate(g.token, roomId))
      setError(null)
    } catch (err) {
      toast.error('观战刷新失败', { description: api.describeApiError(err) })
    }
  }

  return (
    <div className="mx-auto min-h-screen w-full max-w-6xl px-5 py-6">
      <header className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <button type="button" onClick={onExit} className="flex h-9 w-9 items-center justify-center rounded-full border border-gold/40 bg-ivory/60 text-mutedink hover:text-ink" aria-label="返回"><ArrowLeft className="h-4 w-4" /></button>
          <div>
            <div className="font-display text-xl tracking-wide">观战席 · {roomId}</div>
            <div className="font-code text-[9px] tracking-[.2em] text-mutedink">SPECTATOR · READ ONLY</div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <span className="inline-flex items-center gap-1 rounded-full border border-inkblue/30 bg-inkblue/5 px-3 py-1.5 text-[10px] text-inkblue"><Eye className="h-3 w-3" /> 只读投影</span>
          <button type="button" onClick={() => void manualRefresh()} className="inline-flex items-center gap-1 rounded-full border border-gold/40 bg-ivory/60 px-3 py-1.5 text-[10px] text-mutedink hover:text-ink"><RefreshCw className="h-3 w-3" /> 刷新</button>
        </div>
      </header>
      {error && <p className="mb-4 rounded-lg border border-crimson/25 bg-crimson/5 px-3 py-2 text-xs text-crimson">{error}</p>}
      {busy && !view && <p className="py-24 text-center text-sm text-mutedink">正在进入观战席…</p>}
      {view && (
        <div className="space-y-5">
          <PhaseBanner view={view} />
          <div className="paper-card rounded-xl px-4 py-3">
            <SeatBoard view={view} pending={null} onTarget={() => undefined} spectating />
          </div>
          <div className="paper-card rounded-xl px-4 py-3">
            <h2 className="font-display text-lg tracking-wide">公开牌桌信息</h2>
            <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-3">
              {Object.entries(view.info ?? {}).slice(0, 12).map(([k, v]) => (
                <div key={k} className="rounded-md border border-gold/25 bg-ivory/50 px-2 py-1.5">
                  <div className="font-code text-[9px] text-mutedink">{k}</div>
                  <div className="mt-0.5 truncate text-[11px] text-ink">{typeof v === 'string' ? v : JSON.stringify(v)}</div>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
