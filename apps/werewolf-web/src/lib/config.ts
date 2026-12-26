// Deployment-time knobs. Values are intentionally centralized here so the
// werewolf ruleset and demo entrypoint are not scattered through components.
const env = import.meta.env

function text(value: unknown, fallback: string): string {
  return typeof value === 'string' && value.trim() ? value.trim() : fallback
}

function number(value: unknown, fallback: number): number {
  const n = Number(value)
  return Number.isFinite(n) ? n : fallback
}

function portalUrl(value: unknown): string {
  const configured = text(value, '')
  if (configured) return configured
  if (typeof window !== 'undefined' && window.location?.hostname) {
    return `${window.location.protocol}//${window.location.hostname}:5180/`
  }
  return 'http://127.0.0.1:5180/'
}

export const APP_CONFIG = {
  ruleset: text(env.VITE_GAME_RULESET, 'werewolf'),
  defaultSeats: Math.max(6, Math.min(16, number(env.VITE_DEFAULT_SEATS, 12))),
  demoFlag: text(env.VITE_DEMO_FLAG, 'demo'),
  demoValue: text(env.VITE_DEMO_VALUE, '1'),
  seatsFlag: text(env.VITE_SEATS_FLAG, 'seats'),
  portalUrl: portalUrl(env.VITE_PORTAL_URL),
} as const
