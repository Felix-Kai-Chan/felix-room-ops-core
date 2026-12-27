export interface Guest {
  player_id: string
  token: string
  expires_at: string
}

export interface RewardConfig {
  duration_seconds: number
  points: number
  identity_cost?: number
  mock_enabled: boolean
  sequence: string[]
}

export interface Wallet {
  player_id: string
  points: number
  updated_at: string
}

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
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {}
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'

  let res: Response
  try {
    res = await fetch(path, {
      method: opts.method ?? 'GET',
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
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
    const errBody = (payload as { error?: { code?: string; message?: string } } | undefined)?.error
    throw new ApiError(errBody?.code ?? `http_${res.status}`, errBody?.message ?? res.statusText, res.status)
  }
  return payload as T
}

export function issueGuest(): Promise<Guest> {
  return request<Guest>('/api/v1/auth/guest', { method: 'POST' })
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

export function describeApiError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === 'network') return err.message
    return `${err.message}（${err.code} · ${err.status}）`
  }
  return err instanceof Error ? err.message : String(err)
}
