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
  owner?: string
  fencing_token?: number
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

// M4 agent wire types.

export type AgentScenario = 'delegate' | 'ops_agent' | 'review_coach' | 'commentary'

export type AgentRunStatus =
  | 'pending'
  | 'awaiting_approval'
  | 'approved'
  | 'rejected'
  | 'executed'
  | 'failed'
  | 'expired'
  | 'stale'

export interface AgentToolSpec {
  name: string
  description: string
  input_schema: Record<string, unknown>
  read_only: boolean
  category?: string
}

export interface AgentToolCall {
  id: string
  name: string
  args?: Record<string, unknown>
  result?: unknown
  error?: string
  duration_ms: number
  at: string
}

export interface AgentConfigChange {
  key: string
  from?: string
  to: string
  why?: string
}

export interface AgentDiffLine {
  kind: 'ctx' | 'del' | 'add' | string
  text: string
}

export interface AgentDraft {
  id: string
  kind: 'player_action' | 'config_change' | 'abstain' | 'report' | string
  summary: string
  reason?: string
  action?: Action
  config_changes?: AgentConfigChange[]
  diff?: AgentDiffLine[]
  confidence?: number
  requires_approval: boolean
  fallback?: string
}

export interface AgentDecision {
  kind: 'approve' | 'reject' | string
  actor_id: string
  viewer_id: string
  note?: string
  at: string
}

export interface AgentUsage {
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
  cost_usd: number
  attempts: number
}

export interface AgentRoomVersion {
  phase: string
  round: number
  finished: boolean
  latest_seq: number
}

export interface AgentRun {
  id: string
  room_id: string
  player_id: string
  viewer_id: string
  scenario: AgentScenario | string
  mode?: string
  fallback?: string
  status: AgentRunStatus | string
  room_version: AgentRoomVersion
  draft?: AgentDraft
  decision?: AgentDecision
  event?: RoomEvent
  tool_calls?: AgentToolCall[]
  usage: AgentUsage
  prompt_version: number
  model: string
  degraded?: boolean
  error?: string
  created_at: string
  updated_at: string
  expires_at?: string
}

export interface AgentAuditEntry {
  id: string
  room_id: string
  run_id: string
  actor_id: string
  viewer_id: string
  scenario: string
  action: string
  draft_kind?: string
  summary?: string
  note?: string
  detail?: Record<string, unknown>
  at: string
}

export interface AgentStats {
  runs: number
  awaiting_approval: number
  executed: number
  rejected: number
  failed: number
  degraded: number
  approvals: number
  rejections: number
  tool_calls: number
  tool_errors: number
  llm_attempts: number
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
  cost_usd: number
  prompt_version: number
}

export interface AgentPrompt {
  scenario: string
  version: number
  template: string
  variables?: string[]
  created_at: string
}

export interface CreateAgentRunRequest {
  scenario: AgentScenario | string
  subject_id?: string
  mode?: 'suggest' | 'auto' | string
  fallback?: 'abstain' | 'follow' | string
  action_type?: string
  target_id?: string
  instruction?: string
  prompt_version?: number
}

export interface AgentDecisionRequest {
  kind: 'approve' | 'reject'
  note?: string
}

export interface AgentDelegationPolicy {
  room_id: string
  player_id: string
  enabled: boolean
  fallback: 'abstain' | 'follow' | string
  updated_at?: string
}


// Matchmaking, spectate and rewarded-ad wire types.

export interface MatchTicket {
  ticket_id: string
  player_id: string
  rule_set: string
  seats: number
  created_at: string
  room_id?: string
}

export interface MatchResponse {
  status: 'idle' | 'queued' | 'matched' | string
  ticket?: MatchTicket
  room_id?: string
  players?: string[]
  position?: number
}

export interface RewardConfig {
  duration_seconds: number
  points: number
  identity_cost: number
  mock_enabled: boolean
  sequence: string[]
}

export interface Wallet {
  player_id: string
  points: number
  updated_at: string
}

export interface IdentityRedeemResponse {
  wallet: Wallet
  rule_set: string
  role: string
  cost: number
}
