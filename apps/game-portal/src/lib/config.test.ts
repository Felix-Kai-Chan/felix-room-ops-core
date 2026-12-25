import { describe, expect, it } from 'vitest'
import { gameUrl, PORTAL_CONFIG } from './config'

describe('portal links', () => {
  it('builds base and one-click demo URLs without double slashes', () => {
    expect(gameUrl(PORTAL_CONFIG.werewolfUrl)).toBe(PORTAL_CONFIG.werewolfUrl)
    expect(gameUrl(`${PORTAL_CONFIG.werewolfUrl}/`, true)).toBe(`${PORTAL_CONFIG.werewolfUrl}/?demo=1`)
  })
})
