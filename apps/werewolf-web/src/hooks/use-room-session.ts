import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import * as api from '@/lib/api'
import { APP_CONFIG } from '@/lib/config'
import type { ConnState, Identity, RoomEvent, SessionMeta, View, WsFrame } from '@/lib/types'

const STORAGE_KEY = 'felix-werewolf.session.v1'

export interface CreateRoomParams {
  ruleSet: string
  seats: number
  seed?: number
}

function loadPersisted(): SessionMeta | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<SessionMeta>
    if (
      typeof parsed.roomId !== 'string' ||
      !Array.isArray(parsed.identities) ||
      parsed.identities.length === 0 ||
      parsed.identities.some((i) => !i || typeof i.playerId !== 'string' || typeof i.token !== 'string')
    ) {
      return null
    }
    if (parsed.ruleSet !== APP_CONFIG.ruleset) return null
    const activeSeat = Math.min(Math.max(0, Number(parsed.activeSeat) || 0), parsed.identities.length - 1)
    return {
      roomId: parsed.roomId,
      ruleSet: typeof parsed.ruleSet === 'string' ? parsed.ruleSet : APP_CONFIG.ruleset,
      identities: parsed.identities.map((i, idx) => ({
        seat: typeof i.seat === 'number' ? i.seat : idx,
        playerId: i.playerId,
        token: i.token,
      })),
      activeSeat,
    }
  } catch {
    return null
  }
}

function persist(meta: SessionMeta) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(meta))
  } catch {
    // Storage may be unavailable (private mode); session still works in memory.
  }
}

function clearPersisted() {
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch {
    // ignore
  }
}

export function useRoomSession() {
  const [booting, setBooting] = useState(true)
  const [creating, setCreating] = useState(false)
  const [meta, setMeta] = useState<SessionMeta | null>(null)
  const [activeSeat, setActiveSeat] = useState(0)
  const [view, setView] = useState<View | null>(null)
  const [events, setEvents] = useState<RoomEvent[]>([])
  const [conn, setConn] = useState<ConnState>('offline')
  const [cursorSeq, setCursorSeq] = useState(0)
  const [serverSeq, setServerSeq] = useState(0)
  const [lastEventAt, setLastEventAt] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)

  const metaRef = useRef<SessionMeta | null>(null)
  const seatRef = useRef(0)
  const wsRef = useRef<WebSocket | null>(null)
  const cursorRef = useRef(0)
  const serverSeqRef = useRef(0)
  const pendingBackfillUntilRef = useRef(0)
  const viewReqRef = useRef(0)
  const switchReqRef = useRef(0)
  const mountedRef = useRef(true)
  const reconnectTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const reconnectAttemptRef = useRef(0)
  const demoStartedRef = useRef(false)
  const demoModeRef = useRef(new URLSearchParams(window.location.search).get(APP_CONFIG.demoFlag) === APP_CONFIG.demoValue)

  function readCurrent(): { meta: SessionMeta; identity: Identity } | null {
    const m = metaRef.current
    if (!m) return null
    const identity = m.identities[seatRef.current] ?? m.identities[0]
    return identity ? { meta: m, identity } : null
  }

  function noteServerSeq(seq: number | undefined | null) {
    if (!seq || seq <= serverSeqRef.current) return
    serverSeqRef.current = seq
    setServerSeq(seq)
  }

  function applyEvents(incoming: RoomEvent[] | undefined, opts: { markThrough?: number } = {}) {
    if (!incoming || incoming.length === 0) return
    const markThrough = opts.markThrough ?? 0
    const now = Date.now()
    setEvents((prev) => {
      const map = new Map<number, RoomEvent>()
      for (const ev of prev) map.set(ev.seq, ev)
      let changed = false
      for (const ev of incoming) {
        if (map.has(ev.seq)) continue
        map.set(ev.seq, { ...ev, receivedAt: now, backfilled: markThrough > 0 && ev.seq <= markThrough })
        changed = true
      }
      if (!changed) return prev
      return Array.from(map.values()).sort((a, b) => a.seq - b.seq)
    })

    const maxIncoming = incoming.reduce((m, e) => Math.max(m, e.seq), cursorRef.current)
    if (maxIncoming > cursorRef.current) {
      cursorRef.current = maxIncoming
      setCursorSeq(maxIncoming)
    }
    if (maxIncoming > serverSeqRef.current) {
      serverSeqRef.current = maxIncoming
      setServerSeq(maxIncoming)
    }
    if (pendingBackfillUntilRef.current > 0 && cursorRef.current >= pendingBackfillUntilRef.current) {
      pendingBackfillUntilRef.current = 0
    }
    setLastEventAt(now)
  }

  async function refreshView(opts: { silent?: boolean } = {}) {
    const cur = readCurrent()
    if (!cur) return
    const req = ++viewReqRef.current
    try {
      const v = await api.getView(cur.identity.token, cur.meta.roomId)
      if (req === viewReqRef.current && mountedRef.current) setView(v)
    } catch (err) {
      if (!opts.silent) console.warn('refresh view failed', err)
    }
  }

  function closeSocket() {
    if (reconnectTimerRef.current) {
      clearTimeout(reconnectTimerRef.current)
      reconnectTimerRef.current = null
    }
    const ws = wsRef.current
    wsRef.current = null
    if (ws) {
      ws.onopen = null
      ws.onmessage = null
      ws.onerror = null
      ws.onclose = null
      try {
        ws.close()
      } catch {
        // ignore
      }
    }
  }

  function scheduleReconnect() {
    if (!mountedRef.current || reconnectTimerRef.current) return
    if (!readCurrent()) return
    if (reconnectAttemptRef.current >= 6) {
      setConn('offline')
      toast.error('房间连接已断开', { description: '多次重连失败，请手动点击“重连并补发”' })
      return
    }
    const attempt = reconnectAttemptRef.current++
    const delay = Math.min(10_000, 500 * 2 ** Math.min(attempt, 5))
    setConn('reconnecting')
    reconnectTimerRef.current = setTimeout(() => {
      reconnectTimerRef.current = null
      if (!mountedRef.current) return
      const cur = readCurrent()
      if (!cur) return
      const markThrough = serverSeqRef.current > cursorRef.current ? serverSeqRef.current : 0
      openSocket(cur.identity, cur.meta.roomId, cursorRef.current, { markThrough })
    }, delay)
  }

  function openSocket(identity: Identity, roomId: string, after: number, opts: { markThrough?: number } = {}) {
    closeSocket()
    const markThrough = opts.markThrough ?? 0
    pendingBackfillUntilRef.current = markThrough
    setConn(markThrough > after ? 'reconnecting' : 'connecting')

    let ws: WebSocket
    try {
      ws = new WebSocket(api.wsUrl(roomId, identity.token, after))
    } catch (err) {
      toast.error('无法建立 WebSocket 连接', { description: err instanceof Error ? err.message : String(err) })
      setConn('offline')
      return
    }
    wsRef.current = ws

    ws.onopen = () => {
      if (wsRef.current !== ws) return
      reconnectAttemptRef.current = 0
    }

    ws.onmessage = (msgEvent) => {
      if (wsRef.current !== ws) return
      let frame: WsFrame
      try {
        frame = JSON.parse(String(msgEvent.data)) as WsFrame
      } catch {
        return
      }
      switch (frame.type) {
        case 'welcome': {
          if (frame.view) setView(frame.view)
          if (typeof frame.latest_seq === 'number') {
            noteServerSeq(frame.latest_seq)
            if (frame.latest_seq > cursorRef.current) {
              pendingBackfillUntilRef.current = Math.max(pendingBackfillUntilRef.current, frame.latest_seq)
              setConn('reconnecting')
            } else {
              setConn('live')
            }
          } else {
            setConn('live')
          }
          break
        }
        case 'events': {
          const incoming = frame.events ?? []
          if (incoming.length > 0) {
            const firstSeq = incoming[0].seq
            let markThrough = pendingBackfillUntilRef.current
            if (markThrough <= cursorRef.current && firstSeq > cursorRef.current + 1) {
              // Gap detected without knowing the server head: mark this whole frame as backfill.
              markThrough = incoming[incoming.length - 1].seq
            }
            applyEvents(incoming, { markThrough })
            void refreshView({ silent: true })
          }
          setConn(cursorRef.current >= serverSeqRef.current ? 'live' : 'reconnecting')
          break
        }
        case 'error': {
          const e = frame.error
          toast.error('网关返回错误', {
            description: e ? `${e.message}（${e.code}）` : 'unknown error',
          })
          break
        }
        default:
          // acks and pongs are not needed: mutations go through REST, events arrive via WS.
          break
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
      scheduleReconnect()
    }
  }

  function resetTransport() {
    closeSocket()
    reconnectAttemptRef.current = 0
    cursorRef.current = 0
    serverSeqRef.current = 0
    pendingBackfillUntilRef.current = 0
    viewReqRef.current++
    switchReqRef.current++
    setCursorSeq(0)
    setServerSeq(0)
    setEvents([])
    setView(null)
    setLastEventAt(null)
    setConn('offline')
  }

  function resetAll() {
    resetTransport()
    metaRef.current = null
    setMeta(null)
    seatRef.current = 0
    setActiveSeat(0)
  }

  async function createRoom(params: CreateRoomParams): Promise<void> {
    setCreating(true)
    let createdMeta: SessionMeta | null = null
    try {
      const guests = await Promise.all(Array.from({ length: params.seats }, () => api.issueGuest()))
      const identities: Identity[] = guests.map((g, i) => ({ seat: i, playerId: g.player_id, token: g.token }))

      const info = await api.createRoom(
        identities[0].token,
        {
          rule_set: params.ruleSet,
          players: identities.map((i) => i.playerId),
          ...(params.seed !== undefined ? { seed: params.seed } : {}),
        },
        crypto.randomUUID(),
      )

      const nextMeta: SessionMeta = {
        roomId: info.room_id,
        ruleSet: info.rule_set,
        identities,
        activeSeat: 0,
      }
      createdMeta = nextMeta

      resetTransport()
      metaRef.current = nextMeta
      setMeta(nextMeta)
      seatRef.current = 0
      setActiveSeat(0)
      persist(nextMeta)

      const [v, hist] = await Promise.all([
        api.getView(identities[0].token, info.room_id),
        api.getEvents(identities[0].token, info.room_id, 0),
      ])
      if (metaRef.current !== nextMeta) return

      setView(v)
      applyEvents(hist.events, { markThrough: 0 })
      noteServerSeq(hist.latest_seq)
      openSocket(identities[0], info.room_id, cursorRef.current)

      toast.success('房间已创建', {
        description: `${info.room_id} · ${identities.length} 个独立游客身份`,
      })
    } catch (err) {
      toast.error('创建房间失败', { description: api.describeApiError(err) })
      if (createdMeta && metaRef.current === createdMeta) {
        clearPersisted()
        resetAll()
      }
      throw err
    } finally {
      setCreating(false)
    }
  }

  async function adoptMatched(roomId: string, guest: { player_id: string; token: string }): Promise<void> {
    setCreating(true)
    try {
      const nextMeta: SessionMeta = {
        roomId,
        ruleSet: APP_CONFIG.ruleset,
        identities: [{ seat: 0, playerId: guest.player_id, token: guest.token }],
        activeSeat: 0,
      }
      resetTransport()
      metaRef.current = nextMeta
      setMeta(nextMeta)
      seatRef.current = 0
      setActiveSeat(0)
      persist(nextMeta)
      const [v, hist] = await Promise.all([
        api.getView(guest.token, roomId),
        api.getEvents(guest.token, roomId, 0),
      ])
      if (metaRef.current !== nextMeta) return
      setView(v)
      applyEvents(hist.events, { markThrough: 0 })
      noteServerSeq(hist.latest_seq)
      openSocket(nextMeta.identities[0], roomId, cursorRef.current)
      toast.success('已进入匹配房间', { description: roomId })
    } catch (err) {
      toast.error('进入匹配房间失败', { description: api.describeApiError(err) })
      clearPersisted()
      resetAll()
      throw err
    } finally {
      setCreating(false)
    }
  }

  async function switchViewer(seat: number): Promise<void> {
    const m = metaRef.current
    if (!m) return
    const identity = m.identities[seat]
    if (!identity || seat === seatRef.current) return

    const prevSeat = seatRef.current
    const prevMeta = m
    const prevIdentity = m.identities[prevSeat]

    seatRef.current = seat
    setActiveSeat(seat)
    const nextMeta: SessionMeta = { ...m, activeSeat: seat }
    metaRef.current = nextMeta
    setMeta(nextMeta)
    persist(nextMeta)

    const req = ++switchReqRef.current
    try {
      // Re-authenticate with the new seat's token before switching the WS,
      // so a failed projection cannot leave the rail and stream out of sync.
      const v = await api.getView(identity.token, m.roomId)
      if (req !== switchReqRef.current || metaRef.current !== nextMeta) return
      setView(v)
      if (conn !== 'offline') {
        const markThrough = serverSeqRef.current > cursorRef.current ? serverSeqRef.current : 0
        openSocket(identity, m.roomId, cursorRef.current, { markThrough })
      } else if (serverSeqRef.current > cursorRef.current) {
        pendingBackfillUntilRef.current = serverSeqRef.current
      }
    } catch (err) {
      if (req !== switchReqRef.current) return
      toast.error('切换视角失败', { description: api.describeApiError(err) })
      seatRef.current = prevSeat
      setActiveSeat(prevSeat)
      metaRef.current = prevMeta
      setMeta(prevMeta)
      persist(prevMeta)
      if (conn !== 'offline' && prevIdentity) {
        const markThrough = serverSeqRef.current > cursorRef.current ? serverSeqRef.current : 0
        openSocket(prevIdentity, m.roomId, cursorRef.current, { markThrough })
      }
    }
  }

  function disconnect() {
    closeSocket()
    if (serverSeqRef.current > cursorRef.current) {
      pendingBackfillUntilRef.current = serverSeqRef.current
    }
    setConn('offline')
  }

  function reconnect() {
    const cur = readCurrent()
    if (!cur) return
    reconnectAttemptRef.current = 0
    const markThrough = serverSeqRef.current > cursorRef.current ? serverSeqRef.current : 0
    openSocket(cur.identity, cur.meta.roomId, cursorRef.current, { markThrough })
  }

  async function submitAction(type: string, targetId?: string) {
    const cur = readCurrent()
    if (!cur) return
    setBusy(true)
    try {
      const res = await api.submitAction(
        cur.identity.token,
        cur.meta.roomId,
        { type, ...(targetId ? { target_id: targetId } : {}) },
        crypto.randomUUID(),
      )
      noteServerSeq(res.seq)
      const offline = wsRef.current === null
      toast.success('动作已提交', {
        description: `seq #${res.seq}${res.deduplicated ? ' · 幂等命中' : ''}${offline ? ' · 当前离线，重连后补发事件' : ''}`,
      })
      await refreshView({ silent: true })
      return res
    } catch (err) {
      toast.error('动作被拒绝', { description: api.describeApiError(err) })
      throw err
    } finally {
      setBusy(false)
    }
  }

  async function advancePhase() {
    const cur = readCurrent()
    if (!cur) return
    setBusy(true)
    try {
      const res = await api.advance(cur.identity.token, cur.meta.roomId)
      const last = res.events?.[res.events.length - 1]
      if (last) noteServerSeq(last.seq)
      const offline = wsRef.current === null
      toast.success('阶段已推进', {
        description: res.events?.length
          ? `产生 ${res.events.length} 条事件${offline ? ' · 重连后补发' : ''}`
          : '无事件变化',
      })
      await refreshView({ silent: true })
      return res
    } catch (err) {
      toast.error('推进阶段失败', { description: api.describeApiError(err) })
      throw err
    } finally {
      setBusy(false)
    }
  }

  function leaveSession() {
    clearPersisted()
    resetAll()
  }

  useEffect(() => {
    mountedRef.current = true
    const saved = loadPersisted()
    if (!saved) {
      const params = new URLSearchParams(window.location.search)
      const demo = params.get(APP_CONFIG.demoFlag)
      if (demo === APP_CONFIG.demoValue) {
        if (demoStartedRef.current) {
          setBooting(false)
          return
        }
        demoStartedRef.current = true
        const seats = Math.max(2, Math.min(12, Number(params.get(APP_CONFIG.seatsFlag)) || APP_CONFIG.defaultSeats))
        void createRoom({ ruleSet: APP_CONFIG.ruleset, seats: Math.max(6, seats) })
          .catch(() => undefined)
          .finally(() => {
            if (mountedRef.current) setBooting(false)
          })
        return () => {
          mountedRef.current = false
          closeSocket()
        }
      }
      setBooting(false)
      return
    }

    metaRef.current = saved
    setMeta(saved)
    seatRef.current = saved.activeSeat
    setActiveSeat(saved.activeSeat)
    const identity = saved.identities[saved.activeSeat] ?? saved.identities[0]

    ;(async () => {
      try {
        const v = await api.getView(identity.token, saved.roomId)
        if (!mountedRef.current || metaRef.current !== saved) return
        setView(v)
        const hist = await api.getEvents(identity.token, saved.roomId, 0)
        if (!mountedRef.current || metaRef.current !== saved) return
        applyEvents(hist.events, { markThrough: 0 })
        noteServerSeq(hist.latest_seq)
        openSocket(identity, saved.roomId, cursorRef.current)
      } catch (err) {
        if (!mountedRef.current || metaRef.current !== saved) return
        clearPersisted()
        resetAll()
        toast.info('上次会话已失效', { description: api.describeApiError(err) })
      } finally {
        if (mountedRef.current) setBooting(false)
      }
    })()

    return () => {
      mountedRef.current = false
      closeSocket()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Keep the one-click demo moving even when the backend has PHASE_DURATION=0.
  useEffect(() => {
    if (!demoModeRef.current || !view || view.finished) return
    const timer = window.setInterval(() => {
      const cur = readCurrent()
      if (!cur) return
      void api.advance(cur.identity.token, cur.meta.roomId)
        .then(() => refreshView({ silent: true }))
        .catch(() => undefined)
    }, 9000)
    return () => window.clearInterval(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view?.phase, view?.finished])

  const missingSeq = Math.max(0, serverSeq - cursorSeq)

  return {
    booting,
    creating,
    meta,
    roomId: meta?.roomId ?? null,
    ruleSet: meta?.ruleSet ?? null,
    identities: meta?.identities ?? [],
    activeSeat,
    activeIdentity: meta?.identities[meta.activeSeat] ?? meta?.identities[0] ?? null,
    view,
    events,
    conn,
    cursorSeq,
    serverSeq,
    missingSeq,
    lastEventAt,
    busy,
    createRoom,
    adoptMatched,
    switchViewer,
    disconnect,
    reconnect,
    submitAction,
    advancePhase,
    leaveSession,
  }
}

export type RoomSession = ReturnType<typeof useRoomSession>
