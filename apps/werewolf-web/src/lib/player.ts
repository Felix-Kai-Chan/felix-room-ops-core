import * as api from './api'
import type { Guest } from './types'

const STORAGE_KEY = 'felix-werewolf.player.v1'

let cached: Guest | null = null

function load(): Guest | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<Guest>
    if (typeof parsed.player_id !== 'string' || typeof parsed.token !== 'string') return null
    return {
      player_id: parsed.player_id,
      token: parsed.token,
      expires_at: typeof parsed.expires_at === 'string' ? parsed.expires_at : '',
    }
  } catch {
    return null
  }
}

function save(guest: Guest) {
  cached = guest
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(guest))
  } catch {
    // Storage may be unavailable; the in-memory cache still works.
  }
}

/**
 * Returns a stable guest identity for the landing page so points, ad rewards
 * and redeemed identities survive page reloads and can be used as the room
 * creator seat.
 */
export async function ensurePlayerGuest(): Promise<Guest> {
  if (cached) return cached
  const saved = load()
  if (saved) {
    try {
      await api.getWallet(saved.token)
      cached = saved
      return saved
    } catch {
      // Expired or server restarted; fall through and issue a fresh guest.
    }
  }
  const guest = await api.issueGuest()
  save(guest)
  return guest
}

export function clearPlayerGuestCache() {
  cached = null
}
