const env = import.meta.env

function url(value: unknown, fallback: string): string {
  return typeof value === 'string' && value.trim() ? value.trim() : fallback
}

export const PORTAL_CONFIG = {
  werewolfUrl: url(env.VITE_WEREWOLF_URL, 'http://127.0.0.1:5181'),
  killer3Url: url(env.VITE_KILLER3_URL, 'http://127.0.0.1:5182'),
  demoQuery: url(env.VITE_DEMO_QUERY, '?demo=1'),
} as const

export function gameUrl(base: string, demo = false): string {
  return demo ? `${base.replace(/\/$/, '')}/${PORTAL_CONFIG.demoQuery}` : base
}
