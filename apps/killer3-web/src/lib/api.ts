import type {
  ActionResult,
  AgentAuditEntry,
  AgentDecisionRequest,
  AgentDelegationPolicy,
  AgentPrompt,
  AgentRun,
  AgentStats,
  AgentToolSpec,
  ApiErrorPayload,
  CreateAgentRunRequest,
  CreateRoomRequest,
  EventsResponse,
  Guest,
  MatchResponse,
  RewardConfig,
  RoomEvent,
  RoomInfo,
  View,
  Wallet,
  IdentityRedeemResponse,
} from './types'

export class ApiError extends Error {
  readonly code: string
  readonly status: number

  constructor(code: string, message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

interface RequestOptions {
  method?: string
  token?: string
  body?: unknown
  idempotencyKey?: string
  signal?: AbortSignal
}

// Routing/ownership can move between replicas. The gateway forwards to the
// owner, but a stale owner can still return one of these transient codes;
// retrying the same request is safe because mutations carry idempotency keys.
const RETRYABLE_ERROR_CODES = new Set(['lease_lost', 'route_forward_failed', 'route_unavailable'])

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

async function request<T>(path: string, opts: RequestOptions = {}, attempt = 0): Promise<T> {
  const headers: Record<string, string> = {}
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey

  let res: Response
  try {
    res = await fetch(path, {
      method: opts.method ?? 'GET',
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
      signal: opts.signal,
    })
  } catch (err) {
    const reason = err instanceof Error ? err.message : String(err)
    throw new ApiError('network', `无法连接后端（请确认 server 已在 :10000 启动）：${reason}`, 0)
  }

  if (res.status === 204) return undefined as T

  let payload: unknown
  try {
    payload = await res.json()
  } catch {
    payload = undefined
  }

  if (!res.ok) {
    const errBody = (payload as ApiErrorPayload | undefined)?.error
    const code = errBody?.code ?? `http_${res.status}`
    if (attempt < 2 && RETRYABLE_ERROR_CODES.has(code) && !opts.signal?.aborted) {
      await sleep(120 * (attempt + 1))
      return request<T>(path, opts, attempt + 1)
    }
    throw new ApiError(code, errBody?.message ?? res.statusText, res.status)
  }
  return payload as T
}

export function issueGuest(): Promise<Guest> {
  return request<Guest>('/api/v1/auth/guest', { method: 'POST' })
}

export function createRoom(token: string, req: CreateRoomRequest, idempotencyKey?: string): Promise<RoomInfo> {
  return request<RoomInfo>('/api/v1/rooms', { method: 'POST', token, body: req, idempotencyKey })
}

export function getRoom(token: string, roomId: string): Promise<RoomInfo> {
  return request<RoomInfo>(`/api/v1/rooms/${encodeURIComponent(roomId)}`, { token })
}

export function joinRoom(token: string, roomId: string): Promise<RoomInfo> {
  return request<RoomInfo>(`/api/v1/rooms/${encodeURIComponent(roomId)}/join`, { method: 'POST', token })
}

export function closeRoom(token: string, roomId: string): Promise<void> {
  return request<void>(`/api/v1/rooms/${encodeURIComponent(roomId)}`, { method: 'DELETE', token })
}

export function getView(token: string, roomId: string): Promise<View> {
  return request<View>(`/api/v1/rooms/${encodeURIComponent(roomId)}/view`, { token })
}

export function getEvents(token: string, roomId: string, after = 0): Promise<EventsResponse> {
  return request<EventsResponse>(
    `/api/v1/rooms/${encodeURIComponent(roomId)}/events?after=${encodeURIComponent(String(after))}`,
    { token },
  )
}

export function submitAction(
  token: string,
  roomId: string,
  action: { type: string; target_id?: string },
  idempotencyKey?: string,
): Promise<ActionResult> {
  return request<ActionResult>(`/api/v1/rooms/${encodeURIComponent(roomId)}/actions`, {
    method: 'POST',
    token,
    body: action,
    idempotencyKey,
  })
}

export function advance(token: string, roomId: string): Promise<{ events: RoomEvent[] }> {
  return request<{ events: RoomEvent[] }>(`/api/v1/rooms/${encodeURIComponent(roomId)}/advance`, {
    method: 'POST',
    token,
  })
}

export function listAgentTools(token: string): Promise<{ tools: AgentToolSpec[] }> {
  return request<{ tools: AgentToolSpec[] }>('/api/v1/agent/tools', { token })
}

export function getAgentStats(token: string): Promise<AgentStats> {
  return request<AgentStats>('/api/v1/agent/stats', { token })
}

export function listAgentPrompts(token: string): Promise<{ prompts: AgentPrompt[] }> {
  return request<{ prompts: AgentPrompt[] }>('/api/v1/agent/prompts', { token })
}

export function createAgentRun(token: string, roomId: string, req: CreateAgentRunRequest): Promise<AgentRun> {
  return request<AgentRun>(`/api/v1/rooms/${encodeURIComponent(roomId)}/agent/runs`, {
    method: 'POST',
    token,
    body: req,
  })
}

export function listAgentRuns(token: string, roomId: string, limit = 20): Promise<AgentRun[]> {
  return request<AgentRun[]>(
    `/api/v1/rooms/${encodeURIComponent(roomId)}/agent/runs?limit=${encodeURIComponent(String(limit))}`,
    { token },
  )
}

export function getAgentRun(token: string, roomId: string, runId: string): Promise<AgentRun> {
  return request<AgentRun>(
    `/api/v1/rooms/${encodeURIComponent(roomId)}/agent/runs/${encodeURIComponent(runId)}`,
    { token },
  )
}

export function decideAgentRun(
  token: string,
  roomId: string,
  runId: string,
  req: AgentDecisionRequest,
): Promise<AgentRun> {
  return request<AgentRun>(
    `/api/v1/rooms/${encodeURIComponent(roomId)}/agent/runs/${encodeURIComponent(runId)}/decision`,
    { method: 'POST', token, body: req },
  )
}

export function listAgentAudit(token: string, roomId: string, limit = 20): Promise<AgentAuditEntry[]> {
  return request<AgentAuditEntry[]>(
    `/api/v1/rooms/${encodeURIComponent(roomId)}/agent/audit?limit=${encodeURIComponent(String(limit))}`,
    { token },
  )
}

export function setAgentPolicy(token: string, roomId: string, policy: AgentDelegationPolicy): Promise<AgentDelegationPolicy> {
  return request<AgentDelegationPolicy>(`/api/v1/rooms/${encodeURIComponent(roomId)}/agent/policy`, {
    method: 'PUT',
    token,
    body: policy,
  })
}



export function joinMatchmaking(
  token: string,
  req: { rule_set: string; seats: number; settings?: Record<string, number>; options?: Record<string, string> },
): Promise<MatchResponse> {
  return request<MatchResponse>('/api/v1/matchmaking/join', { method: 'POST', token, body: req })
}

export function leaveMatchmaking(token: string): Promise<{ left: boolean }> {
  return request<{ left: boolean }>('/api/v1/matchmaking/leave', { method: 'DELETE', token })
}

export function matchmakingStatus(token: string): Promise<MatchResponse> {
  return request<MatchResponse>('/api/v1/matchmaking/status', { token })
}

export function spectate(token: string, roomId: string): Promise<View> {
  return request<View>(`/api/v1/rooms/${encodeURIComponent(roomId)}/spectate`, { token })
}

export function rewardConfig(): Promise<RewardConfig> {
  return request<RewardConfig>('/api/v1/ads/rewarded/config')
}

export function getWallet(token: string): Promise<Wallet> {
  return request<Wallet>('/api/v1/me/wallet', { token })
}

export function claimMockSSV(token: string, adId: string, nonce: string): Promise<Wallet> {
  return request<Wallet>('/api/v1/ads/rewarded/mock-ssv', {
    method: 'POST',
    token,
    body: { ad_id: adId, nonce },
  })
}

export function redeemIdentity(token: string, ruleSet: string, role: string): Promise<IdentityRedeemResponse> {
  return request<IdentityRedeemResponse>('/api/v1/me/identity/redeem', {
    method: 'POST',
    token,
    body: { rule_set: ruleSet, role },
  })
}

export function wsUrl(roomId: string, token: string, after: number): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const params = new URLSearchParams({ token, after: String(after) })
  return `${proto}//${window.location.host}/api/v1/rooms/${encodeURIComponent(roomId)}/ws?${params.toString()}`
}

export function describeApiError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === 'network') return err.message
    return `${err.message}（${err.code} · ${err.status}）`
  }
  return err instanceof Error ? err.message : String(err)
}
