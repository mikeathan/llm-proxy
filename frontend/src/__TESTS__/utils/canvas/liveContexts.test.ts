import { describe, expect, it, vi } from 'vitest'
import { ContextPool } from '../../../utils/canvas/liveContexts'
import type { ContextOwner } from '../../../types/canvas'

type FakeOwner = ContextOwner & { at: number | null; evicted: boolean }
const owner = (at: number | null): FakeOwner => ({ at, evicted: false, seenAt() { return this.at }, evict() { this.evicted = true } })

function pool(max: number) {
  let n = 0
  return new ContextPool(() => ({ id: ++n }), max)
}

describe('ContextPool', () => {
  it('makes contexts up to its limit and lends a released one again', () => {
    const p = pool(2)
    const a = p.acquire(owner(null))
    const b = p.acquire(owner(null))
    expect(a).not.toBe(b)
    expect(p.acquire(owner(null))).toBeNull()
    p.release(a!)
    expect(p.acquire(owner(null))).toBe(a)
  })
  it('takes the context of the view that has been off screen longest, never of one on screen', () => {
    const p = pool(2)
    const recent = owner(500)
    const oldest = owner(100)
    p.acquire(recent)
    const ctx = p.acquire(oldest)
    const wants = owner(null)
    // The evicted view gives its context back (as end() does), and the newcomer gets it.
    oldest.evict = () => { oldest.evicted = true; p.release(ctx!) }
    expect(p.acquire(wants)).toBe(ctx)
    expect(oldest.evicted).toBe(true)
    expect(recent.evicted).toBe(false)
    const onScreen = pool(1)
    const shown = owner(null)
    onScreen.acquire(shown)
    expect(onScreen.acquire(owner(null))).toBeNull()
    expect(shown.evicted).toBe(false)
  })
  it('gives an evicted view\'s context to the view that evicted it, not to one that was already waiting', () => {
    const p = pool(1)
    const off = owner(100)
    const ctx = p.acquire(off)!
    off.evict = () => { off.evicted = true; p.release(ctx) }
    const retry = vi.fn()
    p.wait(retry)
    expect(p.acquire(owner(null))).toBe(ctx)
    expect(retry).not.toHaveBeenCalled()
  })
  it('tells one waiting view when a context is released, and a view that stopped waiting is not told', () => {
    const p = pool(1)
    const a = p.acquire(owner(null))!
    const first = vi.fn()
    const second = vi.fn()
    const stop = p.wait(first)
    p.wait(second)
    stop()
    p.release(a)
    expect(first).not.toHaveBeenCalled()
    expect(second).toHaveBeenCalledTimes(1)
  })
  it('does not lend a dropped (lost) context, and lets a waiting view make a new one', () => {
    const p = pool(1)
    const a = p.acquire(owner(null))!
    const retry = vi.fn()
    p.wait(retry)
    p.drop(a)
    expect(retry).toHaveBeenCalledTimes(1)
    const b = p.acquire(owner(null))
    expect(b).not.toBe(a)
  })
  it('ignores a second release or drop of the same context', () => {
    const p = pool(2)
    const a = p.acquire(owner(null))!
    p.release(a)
    p.release(a)
    p.drop(a)
    const x = p.acquire(owner(null))
    const y = p.acquire(owner(null))
    expect(x).not.toBe(y)
    expect(p.acquire(owner(null))).toBeNull()
  })
  it('answers null when a context cannot be made', () => {
    const p = new ContextPool(() => { throw new Error('no webgl') }, 2)
    expect(p.acquire(owner(null))).toBeNull()
  })
})
