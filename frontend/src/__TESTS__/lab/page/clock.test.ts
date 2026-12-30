import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clockOf } from '../../../lab/page/clock'

const FRAME = 1000 / 60

/** A window of its own: real time moves only when `picture` is called. */
function page() {
  let now = 5000
  let due: ((now: number) => void)[] = []
  const host = {
    requestAnimationFrame: (run: (now: number) => void) => due.push(run),
    cancelAnimationFrame: () => {},
    setTimeout: () => 0, setInterval: () => 0, clearTimeout: () => {}, clearInterval: () => {},
    performance: { now: () => now }, Date: { now: () => 1_000_000 + now },
    reportError: vi.fn(),
  }
  const picture = async (gap = FRAME) => {
    now += gap
    const run = due
    due = []
    for (const r of run) r(now)
    await new Promise((done) => setTimeout(done))
  }
  return { host: host as unknown as Window & typeof globalThis, picture, fail: host.reportError, pass: (ms: number) => { now += ms } }
}

describe('the clock of the Lab frame', () => {
  let it_: ReturnType<typeof page>
  let clock: ReturnType<typeof clockOf>
  beforeEach(() => { it_ = page(); clock = clockOf(it_.host) })
  const pictures = async (n: number, gap?: number) => { for (let i = 0; i < n; i++) await it_.picture(gap) }
  /** A loop as pages write them; returns the times it was given. */
  const loop = () => {
    const at: number[] = []
    const turn = (now: number) => { at.push(now); it_.host.requestAnimationFrame(turn) }
    it_.host.requestAnimationFrame(turn)
    return at
  }

  it('shows the first picture and then stands still', async () => {
    const at = loop()
    const timer = vi.fn()
    it_.host.setTimeout(timer, 10)
    await pictures(20)
    expect(at).toHaveLength(1)
    expect(timer).not.toHaveBeenCalled()
    expect(clock.time).toBe(0)
  })

  it('is at the very second it was sent to, wherever it was when it started again', async () => {
    loop()
    await it_.picture()
    clock.playing = true
    const reached: number[] = []
    for (let i = 1; i <= 40; i++) {
      await it_.picture(i * 0.377)
      clock.zero()
      clock.goTo(4)
      while (clock.seeking) await it_.picture()
      reached.push(clock.time)
    }
    expect(new Set(reached)).toEqual(new Set([4]))
  })

  it('runs loops, timers and the time a page reads together once it plays', async () => {
    const at = loop()
    const once = vi.fn()
    const often = vi.fn()
    it_.host.setTimeout(once, 100, 'given')
    it_.host.setInterval(often, 100)
    const [from, date] = [it_.host.performance.now(), it_.host.Date.now()]
    await it_.picture()
    clock.playing = true
    await pictures(61)
    expect(at).toHaveLength(62)
    expect(once).toHaveBeenCalledExactlyOnceWith('given')
    expect(often).toHaveBeenCalledTimes(10)
    expect(it_.host.performance.now() - from).toBeCloseTo(61 * FRAME)
    expect(it_.host.Date.now() - date).toBeCloseTo(61 * FRAME, -1)
    clock.playing = false
    await pictures(10)
    expect(at).toHaveLength(62)
  })

  it.each([[0.25, 15], [0.5, 30], [2, 120], [4, 240]])('at %s times the speed a loop turns %s times a second', async (speed, turns) => {
    const at = loop()
    await it_.picture()
    clock.playing = true
    clock.speed = speed
    await pictures(60)
    expect(at.length - 1).toBe(turns)
    expect(clock.time).toBeCloseTo(speed, 1)
  })

  it('stops a timer that is cleared, and one that clears itself', async () => {
    const never = vi.fn()
    it_.host.clearTimeout(it_.host.setTimeout(never, 20))
    let turns = 0
    const id = it_.host.setInterval(() => { if (++turns === 2) it_.host.clearInterval(id) }, 20)
    clock.playing = true
    await pictures(30)
    expect(never).not.toHaveBeenCalled()
    expect(turns).toBe(2)
  })

  it('goes forward to a place without waiting, and stays there when it is not playing', async () => {
    const at = loop()
    clock.goTo(10)
    for (let i = 0; i < 50 && clock.seeking; i++) await it_.picture()
    expect(clock.seeking).toBe(false)
    expect(clock.time).toBeCloseTo(10, 1)
    expect(at.length).toBeGreaterThanOrEqual(600)
    await pictures(5)
    expect(clock.time).toBeCloseTo(10, 1)
  })

  it('does not jump when the page was away', async () => {
    clock.playing = true
    await it_.picture()
    await it_.picture(60_000)
    expect(clock.time).toBeLessThan(0.2)
  })

  it('draws a loop once more when something was pressed while it stands still, with no time passed', async () => {
    const at = loop()
    await pictures(3)
    clock.look()
    await pictures(3)
    expect(at).toHaveLength(2)
    expect(at[1]).toBe(at[0])
  })

  it('gives what draws by steps a step too small to see for an input that was moved while it stands still, and none for a drag', async () => {
    const step = vi.fn()
    clock.onStep(step)
    await pictures(3)
    clock.look()
    await pictures(2)
    expect(step).not.toHaveBeenCalled()
    clock.look(true)
    await pictures(3)
    expect(step).toHaveBeenCalledOnce()
    // Never 0: a page may divide by it.
    expect(step.mock.calls[0]![0]).toBeGreaterThan(0)
    expect(step.mock.calls[0]![0]).toBeLessThan(1e-4)
    expect(clock.time).toBe(0)
  })

  it('starts again by the page\'s own word, then lets the library follow, and goes on when the page fails at it', () => {
    const order: string[] = []
    expect(clock.restarts).toBe(false)
    clock.afterRestart(() => order.push('stage'))
    expect(clock.restarts).toBe(false)
    clock.onRestart(() => { order.push('page'); throw new Error('mine') })
    expect(clock.restarts).toBe(true)
    clock.restart()
    expect(order).toEqual(['page', 'stage'])
    expect(it_.fail).toHaveBeenCalledOnce()
  })

  it('opens only when what it waits for is there, or has failed', async () => {
    const at = loop()
    let there = () => {}
    clock.waitFor(new Promise<void>((done) => { there = done }))
    clock.waitFor(Promise.reject(new Error('no engine')))
    await pictures(5)
    expect(at).toHaveLength(0)
    there()
    await pictures(2)
    expect(at).toHaveLength(1)
  })

  it('lets what goes back by itself do so before the page, without taking it for the page\'s own word', () => {
    const order: string[] = []
    clock.beforeRestart(() => order.push('world'))
    expect(clock.restarts).toBe(false)
    clock.onRestart(() => order.push('page'))
    clock.restart()
    expect(order).toEqual(['world', 'page'])
  })

  it('counts from nothing again without turning the time a page reads back', async () => {
    clock.playing = true
    await pictures(60)
    const before = it_.host.performance.now()
    clock.zero()
    expect(clock.time).toBe(0)
    expect(it_.host.performance.now()).toBe(before)
  })

  it('goes on after a loop that throws, and says so', async () => {
    const at = loop()
    it_.host.requestAnimationFrame(() => { throw new Error('mine') })
    await it_.picture()
    expect(it_.fail).toHaveBeenCalledOnce()
    clock.playing = true
    await pictures(3)
    expect(at.length).toBeGreaterThan(2)
  })

  it('knows whether anything moves', async () => {
    expect(clock.moves).toBe(false)
    loop()
    expect(clock.moves).toBe(true)
  })
  it('says that a loop of the page waits for its turn, which is how the stage knows that it may move its scene', async () => {
    expect(clock.loops).toBe(false)
    loop()
    await pictures(2)
    expect(clock.loops).toBe(true)
  })
})
