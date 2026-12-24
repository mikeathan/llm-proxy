import { describe, expect, it, vi } from 'vitest'
import { useBrowserPosition } from '../../../composables/places/useBrowserPosition'

type Ask = (ok: (p: unknown) => void, no: (e: unknown) => void) => void
const env = (secure: boolean, ask?: Ask) => ({ isSecureContext: secure, navigator: ask ? { geolocation: { getCurrentPosition: ask } } : {} }) as unknown as Window

describe('useBrowserPosition', () => {
  it('says that plain HTTP stands in the way, and never asks there', async () => {
    const ask = vi.fn()
    const p = useBrowserPosition(env(false, ask))
    expect(p.blocked()).toBe('insecure')
    expect(await p.ask()).toEqual({ ok: false, problem: 'insecure' })
    expect(ask).not.toHaveBeenCalled()
  })

  it('says when the browser has no location', () => {
    expect(useBrowserPosition(env(true)).blocked()).toBe('unsupported')
  })

  it('gives the position and nothing else the browser sent', async () => {
    const p = useBrowserPosition(env(true, (ok) => ok({ coords: { latitude: 1.5, longitude: 2.5, altitude: 9, speed: 3 } })))
    expect(p.blocked()).toBeNull()
    expect(await p.ask()).toEqual({ ok: true, point: { lat: 1.5, lon: 2.5 } })
  })

  it.each([[1, 'denied'], [2, 'unavailable'], [3, 'timeout'], [99, 'unavailable']])('reads error %d as %s', async (code, problem) => {
    expect(await useBrowserPosition(env(true, (_ok, no) => no({ code }))).ask()).toEqual({ ok: false, problem })
  })
})
