import type {
  ActionResult,
  ApiErrorPayload,
  CreateRoomRequest,
  EventsResponse,
  Guest,
  RoomEvent,
  RoomInfo,
  View,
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
    throw new ApiError('network', `无法连接后端（请确认 server 已在 :8080 启动）：${reason}`, 0)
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
