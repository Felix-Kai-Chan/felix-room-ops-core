import { useCallback, useEffect, useRef, useState } from 'react'

import * as api from '@/lib/api'
import type { RoomEvent, View } from '@/lib/types'
import type { RoomAccess, SourceMode } from '@/hooks/use-ops-console'

const POLL_MS = 2200

export function useRoomProbe(roomId: string | null, access: RoomAccess | null) {
  const [view, setView] = useState<View | null>(null)
  const [events, setEvents] = useState<RoomEvent[]>([])
  const [conn, setConn] = useState<'live' | 'reconnecting' | 'offline'>('live')
  const [missingSeq, setMissingSeq] = useState(0)
  const [source, setSource] = useState<SourceMode>('live')
  const [error, setError] = useState<string | null>(null)
  const [backfilled, setBackfilled] = useState(0)
  const cursorRef = useRef(0)
  const timerRef = useRef<number | null>(null)
  const connRef = useRef(conn)
  connRef.current = conn

  const appendEvents = useCallback((incoming: RoomEvent[], markBackfilled = false) => {
    if (!incoming.length) return
    setEvents((prev) => {
      const seen = new Set(prev.map((ev) => ev.seq))
      const next = [...prev]
      for (const ev of incoming) {
        if (seen.has(ev.seq)) continue
        next.push({ ...ev, receivedAt: Date.now(), backfilled: markBackfilled })
        cursorRef.current = Math.max(cursorRef.current, ev.seq)
      }
      return next.slice(-500)
    })
    if (markBackfilled) setBackfilled((n) => n + incoming.length)
  }, [])

  const tick = useCallback(async (markBackfilled = false) => {
    if (!roomId || !access || connRef.current === 'offline') return
    try {
      const currentView = await api.getView(access.token, roomId)
      setView(currentView)
      const history = await api.getEvents(access.token, roomId, cursorRef.current)
      const lastSeq = history.events.at(-1)?.seq ?? cursorRef.current
      appendEvents(history.events, markBackfilled)
      setMissingSeq(Math.max(0, history.latest_seq - lastSeq))
      setSource('live')
      setError(null)
    } catch (err) {
      setError(api.describeApiError(err))
    }
  }, [access, appendEvents, roomId])

  useEffect(() => {
    setView(null)
    setEvents([])
    setMissingSeq(0)
    setBackfilled(0)
    setError(null)
    cursorRef.current = 0
    if (!roomId || !access) return
    if (access.source === 'spectate') {
      setConn('offline')
      setSource('spectate')
      void api.spectateRoom(access.token, roomId)
        .then((projected) => {
          setView(projected)
          setError(null)
        })
        .catch((err) => setError(api.describeApiError(err)))
      return
    }
    setConn('live')
    setSource('live')
    void tick(false)
    const timer = window.setInterval(() => {
      if (connRef.current === 'live') void tick(false)
    }, POLL_MS)
    timerRef.current = timer
    return () => {
      window.clearInterval(timer)
      timerRef.current = null
    }
  }, [access, roomId, tick])

  const disconnect = useCallback(() => {
    setConn('offline')
    if (timerRef.current) {
      window.clearInterval(timerRef.current)
      timerRef.current = null
    }
  }, [])

  const reconnect = useCallback(async () => {
    if (!roomId || !access) return
    setConn('reconnecting')
    try {
      const history = await api.getEvents(access.token, roomId, cursorRef.current)
      const lastSeq = history.events.at(-1)?.seq ?? cursorRef.current
      appendEvents(history.events, true)
      const currentView = await api.getView(access.token, roomId)
      setView(currentView)
      setMissingSeq(Math.max(0, history.latest_seq - lastSeq))
      setConn('live')
      setSource('live')
      setError(null)
    } catch (err) {
      setConn('offline')
      setError(api.describeApiError(err))
    }
  }, [access, appendEvents, roomId])

  return { view, events, conn, missingSeq, source, error, backfilled, disconnect, reconnect, tick }
}
