import { afterEach, describe, expect, it, vi } from 'vitest'
import { isSmall } from '../../../lab/small'

const on = (frame: number, screen: number | undefined, finger: boolean) => {
  vi.stubGlobal('innerWidth', frame)
  vi.stubGlobal('screen', screen === undefined ? undefined : { width: screen })
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: finger && q === '(pointer: coarse)' }))
  return isSmall()
}

describe('who is given less to draw', () => {
  afterEach(() => vi.unstubAllGlobals())
  it('is a phone, by its finger or by its screen', () => {
    expect(on(390, 390, true)).toBe(true)
    expect(on(390, 390, false)).toBe(true)
    expect(on(1180, 1180, true)).toBe(true)
  })
  it('is no computer, however narrow the picture stands in its window', () => {
    expect(on(520, 1440, false)).toBe(false)
    expect(on(1340, 1920, false)).toBe(false)
  })
  it('goes by the width of the picture where no screen is told', () => {
    expect(on(390, undefined, false)).toBe(true)
    expect(on(900, undefined, false)).toBe(false)
  })
})
