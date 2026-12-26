import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { scrollToLinked } from '../../utils/scrollToLinked'

describe('scrollToLinked', () => {
  let grow: () => void
  const disconnect = vi.fn()
  const listeners = new Map<string, () => void>()
  const scrollIntoView = vi.fn()
  const row = { scrollIntoView, offsetHeight: 60 } as unknown as HTMLElement

  beforeEach(() => {
    vi.useFakeTimers()
    listeners.clear()
    scrollIntoView.mockClear()
    disconnect.mockClear()
    vi.stubGlobal('document', { body: {} })
    vi.stubGlobal('window', { innerHeight: 800, addEventListener: (n: string, f: () => void) => listeners.set(n, f), removeEventListener: (n: string) => listeners.delete(n) })
    vi.stubGlobal('ResizeObserver', class {
      constructor(cb: () => void) { grow = cb }
      observe() { grow() }
      disconnect = disconnect
    })
  })
  afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers() })

  it('scrolls once, and again only when the page grows', () => {
    scrollToLinked(row)
    expect(scrollIntoView).toHaveBeenCalledTimes(1)
    grow()
    expect(scrollIntoView).toHaveBeenCalledTimes(2)
  })

  it('centres a short row and shows a tall one from its top, so its title is never above the screen', () => {
    scrollToLinked(row)
    expect(scrollIntoView.mock.lastCall![0]).toMatchObject({ block: 'center' })
    scrollToLinked({ scrollIntoView, offsetHeight: 900 } as unknown as HTMLElement)
    expect(scrollIntoView.mock.lastCall![0]).toMatchObject({ block: 'start' })
  })

  it('leaves the page alone once the person moves it, and lets go of everything', () => {
    scrollToLinked(row)
    listeners.get('wheel')!()
    expect(disconnect).toHaveBeenCalledOnce()
    expect(listeners.size).toBe(0)
  })

  it('stops by itself after the page had time to settle', () => {
    scrollToLinked(row)
    vi.advanceTimersByTime(3000)
    expect(disconnect).toHaveBeenCalledOnce()
    expect(listeners.size).toBe(0)
  })
})
