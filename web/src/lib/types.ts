// Wire types mirroring internal/engine, internal/room and internal/lobby JSON.

export type Channel = 'public' | 'mafia' | 'police'

export interface PlayerView {
  id: string
  seat: number
  alive: boolean
  role?: string
}

export interface View {
  room_id: string
  rule_set: string
  phase: string
  round: number
  finished: boolean
  winner?: string
  viewer_id: string
  viewer: PlayerView
  players: PlayerView[]
  channel: Channel | string
  info: Record<string, unknown>
  private: Record<string, unknown>
}

export interface Action {
  actor_id: string
  type: string
  target_id?: string
}

export type EventType = 'game_started' | 'action_applied' | 'phase_advanced' | string

export interface RoomEvent {
  seq: number
  type: EventType
  round: number
  phase: string
  from?: string
  action?: Action
  finished?: boolean
  winner?: string
  /** Client-side metadata (never sent by the server). */
  receivedAt?: number
  backfilled?: boolean
}

export interface Guest {
  player_id: string
  token: string
  expires_at: string
}

export interface RoomInfo {
  room_id: string
  rule_set: string
  phase: string
  round: number
  finished: boolean
  winner?: string
  players: { id: string; seat: number; alive: boolean }[]
  latest_seq: number
  deadline?: string
  created_at: string
  updated_at: string
}

export interface CreateRoomRequest {
  rule_set: string
  players: string[]
  seed?: number
  settings?: Record<string, number>
  options?: Record<string, string>
}

export interface EventsResponse {
  events: RoomEvent[]
  latest_seq: number
}

export interface ActionResult {
  event: RoomEvent
  seq: number
  deduplicated?: boolean
}

export interface ApiErrorPayload {
  error: { code: string; message: string }
}

export interface WsFrame {
  type: 'welcome' | 'events' | 'ack' | 'error' | 'pong' | string
  client_msg_id?: string
  view?: View
  events?: RoomEvent[]
  seq?: number
  latest_seq?: number
  error?: { code: string; message: string }
}

export interface Identity {
  seat: number
  playerId: string
  token: string
}

export interface SessionMeta {
  roomId: string
  ruleSet: string
  identities: Identity[]
  activeSeat: number
}

export type ConnState = 'offline' | 'connecting' | 'live' | 'reconnecting'
