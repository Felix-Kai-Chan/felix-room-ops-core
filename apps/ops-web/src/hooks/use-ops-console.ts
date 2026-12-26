import { useCallback, useEffect, useMemo, useRef, useState } from 'react'

import * as api from '@/lib/api'
import type {
  AgentAuditEntry,
  AgentDecisionRequest,
  AgentPrompt,
  AgentRun,
  AgentStats,
  AgentToolSpec,
  Guest,
  Identity,
  RoomInfo,
} from '@/lib/types'

export type SourceMode = 'live' | 'mock' | 'fallback' | 'spectate'

export interface RoomAccess {
  token: string
  viewerId: string
  identities: Identity[]
  source: 'ops-room' | 'joined' | 'spectate'
}

export interface HealthState {
  ok: boolean
  latencyMs: number
  checkedAt: number
}

const RUNS_KEY = 'ops-web.runs.v1'
const ACCESS_KEY = 'ops-web.room-access.v1'
const ADMIN_KEY = 'ops-web.admin-token.v1'

function loadRuns(): AgentRun[] {
  try {
    const raw = localStorage.getItem(RUNS_KEY)
    return raw ? (JSON.parse(raw) as AgentRun[]) : []
  } catch {
    return []
  }
}

function loadAccess(): Record<string, RoomAccess> {
  try {
    const raw = localStorage.getItem(ACCESS_KEY)
    return raw ? (JSON.parse(raw) as Record<string, RoomAccess>) : {}
  } catch {
    return {}
  }
}

function saveRuns(runs: AgentRun[]) {
  localStorage.setItem(RUNS_KEY, JSON.stringify(runs.slice(0, 200)))
}

function saveAccess(access: Record<string, RoomAccess>) {
  localStorage.setItem(ACCESS_KEY, JSON.stringify(access))
}

export function useOpsConsole() {
  const [adminToken, setAdminTokenState] = useState(() => localStorage.getItem(ADMIN_KEY) ?? '')
  const [opsGuest, setOpsGuest] = useState<Guest | null>(null)
  const [health, setHealth] = useState<HealthState>({ ok: false, latencyMs: 0, checkedAt: 0 })
  const [rooms, setRooms] = useState<RoomInfo[]>([])
  const [roomsError, setRoomsError] = useState<string | null>(null)
  const [stats, setStats] = useState<AgentStats | null>(null)
  const [tools, setTools] = useState<AgentToolSpec[]>([])
  const [prompts, setPrompts] = useState<AgentPrompt[]>([])
  const [runs, setRunsState] = useState<AgentRun[]>(loadRuns)
  const [access, setAccess] = useState<Record<string, RoomAccess>>(loadAccess)
  const [selectedRoomId, setSelectedRoomId] = useState<string | null>(null)
  const [audit, setAudit] = useState<AgentAuditEntry[]>([])
  const [refreshing, setRefreshing] = useState(false)
  const mountedRef = useRef(true)

  const setRuns = useCallback((next: AgentRun[] | ((prev: AgentRun[]) => AgentRun[])) => {
    setRunsState((prev) => {
      const value = typeof next === 'function' ? next(prev) : next
      saveRuns(value)
      return value
    })
  }, [])

  const mergeRuns = useCallback((incoming: AgentRun[]) => {
    if (!incoming.length) return
    setRuns((prev) => {
      const byID = new Map(prev.map((run) => [run.id, run]))
      incoming.forEach((run) => byID.set(run.id, run))
      return [...byID.values()].sort((a, b) => b.created_at.localeCompare(a.created_at))
    })
  }, [setRuns])

  const setAdminToken = useCallback((token: string) => {
    localStorage.setItem(ADMIN_KEY, token)
    setAdminTokenState(token)
  }, [])

  const saveRoomAccess = useCallback((roomId: string, next: RoomAccess) => {
    setAccess((prev) => {
      const updated = { ...prev, [roomId]: next }
      saveAccess(updated)
      return updated
    })
  }, [])

  const refreshHealth = useCallback(async () => {
    const result = await api.checkHealthz()
    if (mountedRef.current) setHealth({ ...result, checkedAt: Date.now() })
  }, [])

  const refreshRooms = useCallback(async () => {
    setRefreshing(true)
    setRoomsError(null)
    try {
      const data = await api.listAdminRooms(adminToken)
      if (mountedRef.current) setRooms(data)
    } catch (err) {
      if (mountedRef.current) setRoomsError(api.describeApiError(err))
    } finally {
      if (mountedRef.current) setRefreshing(false)
    }
  }, [adminToken])

  const refreshAgentMeta = useCallback(async () => {
    if (!opsGuest) return
    try {
      const [statsRes, toolsRes, promptsRes] = await Promise.allSettled([
        api.getAgentStats(opsGuest.token),
        api.listAgentTools(opsGuest.token),
        api.listAgentPrompts(opsGuest.token),
      ])
      if (mountedRef.current && statsRes.status === 'fulfilled') setStats(statsRes.value)
      if (mountedRef.current && toolsRes.status === 'fulfilled') setTools(toolsRes.value.tools)
      if (mountedRef.current && promptsRes.status === 'fulfilled') setPrompts(promptsRes.value.prompts)
    } catch {
      // Keep the shell usable when the optional agent catalog is unavailable.
    }
  }, [opsGuest])

  useEffect(() => {
    mountedRef.current = true
    void api.issueGuest().then((guest) => {
      if (mountedRef.current) setOpsGuest(guest)
    }).catch(() => undefined)
    void refreshHealth()
    const healthTimer = window.setInterval(() => void refreshHealth(), 12_000)
    return () => {
      mountedRef.current = false
      window.clearInterval(healthTimer)
    }
  }, [refreshHealth])

  useEffect(() => {
    void refreshRooms()
    const timer = window.setInterval(() => void refreshRooms(), 15_000)
    return () => window.clearInterval(timer)
  }, [refreshRooms])

  useEffect(() => {
    void refreshAgentMeta()
    const timer = window.setInterval(() => void refreshAgentMeta(), 20_000)
    return () => window.clearInterval(timer)
  }, [refreshAgentMeta])

  const resolveAccess = useCallback(async (roomId: string): Promise<RoomAccess | null> => {
    if (access[roomId]) return access[roomId]
    if (!opsGuest) return null
    try {
      await api.joinRoom(opsGuest.token, roomId)
      const next: RoomAccess = { token: opsGuest.token, viewerId: opsGuest.player_id, identities: [], source: 'joined' }
      saveRoomAccess(roomId, next)
      return next
    } catch {
      try {
        await api.spectateRoom(opsGuest.token, roomId)
        const next: RoomAccess = { token: opsGuest.token, viewerId: '', identities: [], source: 'spectate' }
        saveRoomAccess(roomId, next)
        return next
      } catch {
        return null
      }
    }
  }, [access, opsGuest, saveRoomAccess])

  const forceClose = useCallback(async (roomId: string) => {
    await api.forceCloseAdminRoom(adminToken, roomId)
  }, [adminToken])

  const selectRoom = useCallback((roomId: string | null) => {
    setSelectedRoomId(roomId)
    if (roomId) void resolveAccess(roomId)
  }, [resolveAccess])

  const createOpsRoom = useCallback(async (ruleSet: string, seats = 12): Promise<RoomInfo> => {
    const count = Math.max(6, Math.min(12, seats))
    const guests = await Promise.all(Array.from({ length: count }, () => api.issueGuest()))
    const info = await api.createRoom(
      guests[0].token,
      { rule_set: ruleSet, players: guests.map((guest) => guest.player_id) },
      crypto.randomUUID(),
    )
    const identities: Identity[] = guests.map((guest, index) => ({
      seat: index,
      playerId: guest.player_id,
      token: guest.token,
    }))
    saveRoomAccess(info.room_id, { token: guests[0].token, viewerId: guests[0].player_id, identities, source: 'ops-room' })
    await refreshRooms()
    setSelectedRoomId(info.room_id)
    return info
  }, [refreshRooms, saveRoomAccess])

  const refreshRoomRuns = useCallback(async (roomId: string) => {
    const current = access[roomId]
    if (!current || current.source === 'spectate') return
    try {
      const list = await api.listAgentRuns(current.token, roomId, 50)
      mergeRuns(list)
    } catch {
      // A stale/expired guest token should not break the room table.
    }
  }, [access, mergeRuns])

  const refreshAudit = useCallback(async (roomId: string) => {
    const current = access[roomId]
    if (!current || current.source === 'spectate') {
      setAudit([])
      return
    }
    try {
      setAudit(await api.listAgentAudit(current.token, roomId, 30))
    } catch {
      setAudit([])
    }
  }, [access])

  const createRun = useCallback(async (roomId: string, scenario: string, extra: { fallback?: string; actionType?: string; targetId?: string } = {}) => {
    const current = access[roomId] ?? await resolveAccess(roomId)
    if (!current || current.source === 'spectate') throw new Error('room_not_joined')
    const run = await api.createAgentRun(current.token, roomId, {
      scenario,
      fallback: extra.fallback ?? 'abstain',
      action_type: extra.actionType,
      target_id: extra.targetId,
    })
    mergeRuns([run])
    await refreshAudit(roomId)
    void refreshAgentMeta()
    return run
  }, [access, mergeRuns, refreshAgentMeta, refreshAudit, resolveAccess])

  const decideRun = useCallback(async (run: AgentRun, req: AgentDecisionRequest) => {
    const current = access[run.room_id] ?? await resolveAccess(run.room_id)
    if (!current || current.source === 'spectate') throw new Error('room_not_joined')
    const updated = await api.decideAgentRun(current.token, run.room_id, run.id, req)
    mergeRuns([updated])
    await refreshAudit(run.room_id)
    void refreshAgentMeta()
    return updated
  }, [access, mergeRuns, refreshAgentMeta, refreshAudit, resolveAccess])

  const pendingRuns = useMemo(
    () => runs.filter((run) => run.status === 'awaiting_approval' || run.status === 'pending'),
    [runs],
  )
  const pendingCount = Math.max(stats?.awaiting_approval ?? 0, pendingRuns.length)

  const selectedRoom = useMemo(
    () => rooms.find((room) => room.room_id === selectedRoomId) ?? null,
    [rooms, selectedRoomId],
  )

  return {
    adminToken,
    setAdminToken,
    opsGuest,
    health,
    rooms,
    roomsError,
    stats,
    tools,
    prompts,
    runs,
    pendingRuns,
    pendingCount,
    audit,
    selectedRoom,
    selectedRoomId,
    selectRoom,
    access,
    refreshing,
    refreshHealth,
    refreshRooms,
    forceClose,
    refreshAgentMeta,
    refreshRoomRuns,
    refreshAudit,
    resolveAccess,
    saveRoomAccess,
    createOpsRoom,
    createRun,
    decideRun,
  }
}
