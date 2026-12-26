import { useCallback, useEffect, useRef, useState } from 'react'

import * as api from '@/lib/api'
import type { RoomEvent, View, WsFrame } from '@/lib/types'
import type { RoomAccess, SourceMode } from '@/hooks/use-ops-console'

export function useRoomProbe(roomId: string | null, access: RoomAccess | null) {
  const [view, setView] = useState<View | null>(null)
  const [events, setEvents] = useState<RoomEvent[]>([])
  const [conn, setConn] = useState<'live' | 'reconnecting' | 'offline'>('live')
  const [missingSeq, setMissingSeq] = useState(0)
  const [source, setSource] = useState<SourceMode>('live')
  const [error, setError] = useState<string | null>(null)
  const [backfilled, setBackfilled] = useState(0)
  const cursorRef = useRef(0)
  const serverSeqRef = useRef(0)
  const wsRef = useRef<WebSocket | null>(null)
  const manualOfflineRef = useRef(false)
  const backfillNextRef = useRef(false)

  const closeSocket = useCallback(() => {
    const ws = wsRef.current
    wsRef.current = null
    if (!ws) return
    ws.onopen = null
    ws.onmessage = null
    ws.onerror = null
    ws.onclose = null
    try {
      ws.close()
    } catch {
      // already closed
    }
  }, [])

  const appendEvents = useCallback((incoming: RoomEvent[], markBackfilled = false) => {
    if (!incoming.length) return
    const maxSeq = incoming.reduce((max, ev) => Math.max(max, ev.seq), 0)
    cursorRef.current = Math.max(cursorRef.current, maxSeq)
    setEvents((prev) => {
      const seen = new Set(prev.map((ev) => ev.seq))
      const next = [...prev]
      for (const ev of incoming) {
        if (seen.has(ev.seq)) continue
        next.push({ ...ev, receivedAt: Date.now(), backfilled: markBackfilled })
      }
      return next.slice(-500)
    })
    if (markBackfilled) setBackfilled((n) => n + incoming.length)
  }, [])

  const openSocket = useCallback((markBackfill: boolean) => {
    if (!roomId || !access || access.source === 'spectate') return
    closeSocket()
    backfillNextRef.current = markBackfill
    let ws: WebSocket
    try {
      ws = new WebSocket(api.wsUrl(roomId, access.token, cursorRef.current))
    } catch (err) {
      setConn('offline')
      setError(api.describeApiError(err))
      return
    }
    wsRef.current = ws
    ws.onopen = () => {
      if (wsRef.current !== ws) return
      setError(null)
    }
    ws.onmessage = (msgEvent) => {
      if (wsRef.current !== ws) return
      let frame: WsFrame
      try {
        frame = JSON.parse(String(msgEvent.data)) as WsFrame
      } catch {
        return
      }
      if (frame.type === 'welcome') {
        if (frame.view) setView(frame.view)
        if (typeof frame.latest_seq === 'number') {
          serverSeqRef.current = frame.latest_seq
          setMissingSeq(Math.max(0, frame.latest_seq - cursorRef.current))
          setConn(frame.latest_seq > cursorRef.current ? 'reconnecting' : 'live')
        } else {
          setConn('live')
        }
        return
      }
      if (frame.type === 'events') {
        const incoming = frame.events ?? []
        if (incoming.length) {
          appendEvents(incoming, backfillNextRef.current)
          backfillNextRef.current = false
          setMissingSeq(Math.max(0, serverSeqRef.current - cursorRef.current))
          void api.getView(access.token, roomId)
            .then((nextView) => {
              if (wsRef.current === ws) setView(nextView)
            })
            .catch(() => undefined)
        }
        setConn(cursorRef.current >= serverSeqRef.current ? 'live' : 'reconnecting')
        return
      }
      if (frame.type === 'error' && frame.error) {
        setError(`${frame.error.message}（${frame.error.code}）`)
      }
    }
    ws.onerror = () => {
      if (wsRef.current !== ws) return
      setConn('offline')
    }
    ws.onclose = () => {
      if (wsRef.current !== ws) return
      wsRef.current = null
      setConn('offline')
    }
  }, [access, appendEvents, closeSocket, roomId])

  useEffect(() => {
    let cancelled = false
    setView(null)
    setEvents([])
    setMissingSeq(0)
    setBackfilled(0)
    setError(null)
    cursorRef.current = 0
    serverSeqRef.current = 0
    backfillNextRef.current = false
    manualOfflineRef.current = false
    closeSocket()
    if (!roomId || !access) return

    if (access.source === 'spectate') {
      setConn('offline')
      setSource('spectate')
      void api.spectateRoom(access.token, roomId)
        .then((projected) => {
          if (cancelled) return
          setView(projected)
          setError(null)
        })
        .catch((err) => {
          if (!cancelled) setError(api.describeApiError(err))
        })
      return () => {
        cancelled = true
        closeSocket()
      }
    }

    setConn('live')
    setSource('live')
    const start = async () => {
      try {
        const [initialView, history] = await Promise.all([
          api.getView(access.token, roomId),
          api.getEvents(access.token, roomId, 0),
        ])
        if (cancelled) return
        setView(initialView)
        appendEvents(history.events, false)
        serverSeqRef.current = history.latest_seq
        setMissingSeq(Math.max(0, history.latest_seq - cursorRef.current))
        setConn('live')
        setError(null)
        openSocket(false)
      } catch (err) {
        if (cancelled) return
        setConn('offline')
        setError(api.describeApiError(err))
      }
    }
    void start()

    return () => {
      cancelled = true
      manualOfflineRef.current = true
      closeSocket()
    }
  }, [access, appendEvents, closeSocket, openSocket, roomId])

  const disconnect = useCallback(() => {
    manualOfflineRef.current = true
    closeSocket()
    setConn('offline')
  }, [closeSocket])

  const reconnect = useCallback(() => {
    if (!roomId || !access || access.source === 'spectate') return
    manualOfflineRef.current = false
    setConn('reconnecting')
    setError(null)
    openSocket(true)
  }, [access, openSocket, roomId])

  const tick = useCallback(async (markBackfilled = false) => {
    if (!roomId || !access || access.source === 'spectate') return
    try {
      const [currentView, history] = await Promise.all([
        api.getView(access.token, roomId),
        api.getEvents(access.token, roomId, cursorRef.current),
      ])
      setView(currentView)
      const lastSeq = history.events.at(-1)?.seq ?? cursorRef.current
      appendEvents(history.events, markBackfilled)
      serverSeqRef.current = history.latest_seq
      setMissingSeq(Math.max(0, history.latest_seq - lastSeq))
      setConn('live')
      setError(null)
    } catch (err) {
      setError(api.describeApiError(err))
    }
  }, [access, appendEvents, roomId])

  return { view, events, conn, missingSeq, source, error, backfilled, disconnect, reconnect, tick }
}
