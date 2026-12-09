import type { ContextOwner } from '../../types/canvas'

// The WebGL contexts a page may spend on live scenes (a browser allows only a few). A context is made once and then lent: a view that
// ends gives it back, a view that wants one when none is free takes it from the view that has been off screen longest, and a view that
// finds all in use on screen waits for a release. A lost context is dropped, never lent again. Generic over the renderer so the
// rules are tested without WebGL.

export class ContextPool<R> {
  private readonly free: R[] = []
  private readonly owners = new Map<R, ContextOwner>()
  private readonly waiting = new Set<() => void>()
  private made = 0
  private evicting = false
  private readonly make: () => R
  private readonly max: number

  constructor(make: () => R, max: number) {
    this.make = make
    this.max = max
  }

  /** A context for `owner`, or null when there is none (it may then ask to be told, see `wait`). */
  acquire(owner: ContextOwner): R | null {
    let ctx: R | null = this.takeFree()
    if (!ctx && this.made < this.max) ctx = this.create()
    if (!ctx) {
      // The evicted view's context goes to the view that asked, not to one that was waiting: no hand-over while it ends.
      this.evicting = true
      try {
        this.leastRecentlySeen()?.evict()
      } finally {
        this.evicting = false
      }
      ctx = this.takeFree()
    }
    if (ctx) this.owners.set(ctx, owner)
    return ctx
  }

  /** The context goes back on the shelf and one waiting view is told. */
  release(ctx: R) {
    if (!this.owners.delete(ctx)) return
    this.free.push(ctx)
    if (!this.evicting) this.wake()
  }

  /** The context is gone (lost): it is not lent again, and a waiting view may make a new one. */
  drop(ctx: R) {
    if (!this.owners.delete(ctx)) return
    this.made--
    this.wake()
  }

  /** Calls `retry` once when a context may be free; answers how to stop waiting. */
  wait(retry: () => void): () => void {
    this.waiting.add(retry)
    return () => { this.waiting.delete(retry) }
  }

  private takeFree(): R | null {
    return this.free.length > 0 ? (this.free.pop() as R) : null
  }

  private create(): R | null {
    try {
      const ctx = this.make()
      this.made++
      return ctx
    } catch {
      return null
    }
  }

  private leastRecentlySeen(): ContextOwner | undefined {
    let best: ContextOwner | undefined
    let bestAt = Infinity
    for (const owner of this.owners.values()) {
      const at = owner.seenAt()
      if (at !== null && at < bestAt) { best = owner; bestAt = at }
    }
    return best
  }

  private wake() {
    const next = this.waiting.values().next().value
    if (!next) return
    this.waiting.delete(next)
    next()
  }
}
