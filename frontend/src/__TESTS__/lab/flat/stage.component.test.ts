import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { stage2d } from '../../../lab/flat/flat'
import { plot2d } from '../../../lab/flat/plot'

type Call = [string, ...unknown[]]
let calls: Call[] = []
/** A pen that notes what it is told. */
const pen = () => new Proxy({} as Record<string, unknown>, {
  get: (t, k: string) => t[k] ?? (k === 'measureText' ? (w: string) => ({ width: w.length * 7 }) : k === 'createImageData' ? (w: number, h: number) => ({ data: new Uint8ClampedArray(w * h * 4) }) : (...a: unknown[]) => { calls.push([k, ...a]) }),
  set: (t, k: string, v) => { t[k] = v; return true },
})
let frames: ((now: number) => void)[] = []
let steps: ((dt: number) => void)[] = []
let again: Record<'before' | 'after', (() => void)[]>
let now = 0
const clock = () => ({ nextFrame: (run: (n: number) => void) => { frames.push(run) }, now: () => now, onStep: (s: (dt: number) => void) => { steps.push(s) }, onRestart: vi.fn(), afterRestart: (r: () => void) => { again.after.push(r) }, beforeRestart: (r: () => void) => { again.before.push(r) }, look: vi.fn() }) as never
const picture = () => { now += 1000; const run = frames; frames = []; calls = []; for (const f of run) f(now) }
const words = () => calls.filter(([k]) => k === 'fillText').map(([, w]) => w)

beforeEach(() => {
  calls = []; frames = []; steps = []; again = { before: [], after: [] }; now = 0
  vi.stubGlobal('ResizeObserver', class { observe() {} })
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(() => pen() as never)
  document.body.innerHTML = '<div id="v"></div>'
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })
const host = () => document.getElementById('v')!

describe('stage2d', () => {
  it('draws in the units of the page, and names what has a name', () => {
    const stage = stage2d(host(), { height: 100, x: [0, 10], y: [0, 10], stretch: true }, clock())
    stage.draw((g) => { g.dot(5, 5, { name: 'Middle' }); g.dot(5, 5, { name: 'Middle' }); g.text('hello', 1, 1) })
    picture()
    const wide = stage.view.box.width
    expect(calls.filter(([k]) => k === 'arc')[0]!.slice(1, 3)).toEqual([wide / 2, 50])
    expect(words()).toEqual(['hello', 'Middle'])
  })
  it('steps with the time of the frame, and begins anew with it', () => {
    const stage = stage2d(host(), {}, clock())
    const seen: number[] = []
    stage.onFrame((_dt, time) => { seen.push(time) })
    picture()
    steps[0]!(0.5)
    expect(seen).toEqual([1 / 60, 1 / 60 + 0.5])
    for (const run of again.after) run()
    expect(seen[2]).toBe(1 / 60)
  })
  it('turns and moves what is drawn at a place, and puts it back', () => {
    const stage = stage2d(host(), { height: 100, x: [0, 10], y: [0, 10], stretch: true }, clock())
    stage.draw((g) => { g.at(5, 5, Math.PI / 2, 2, () => g.dot(1, 0)); g.dot(0, 0) })
    picture()
    const at = calls.filter(([k]) => k === 'arc').map(([, x, y]) => stage.view.at(x as number, y as number).map((v) => Math.round(v * 100) / 100 + 0))
    expect(at).toEqual([[5, 7], [0, 0]])
  })
  it('has things to drag that the keyboard moves, within their bounds', () => {
    const moved = vi.fn()
    const stage = stage2d(host(), { x: [0, 10], y: [0, 10] }, clock())
    const grip = stage.drag({ x: 9.95, y: 5, name: 'Router', within: { x: [0, 10] }, move: moved })
    picture()
    const b = host().querySelector<HTMLButtonElement>('button[aria-label^="Router"]')!
    b.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
    expect([grip.x, moved.mock.lastCall]).toEqual([10, [10, 5]])
    grip.hidden = true
    picture()
    expect(b.style.display).toBe('none')
  })
  it('never lets a thing be dragged out of the picture, where nobody could take hold of it again', () => {
    const stage = stage2d(host(), { height: 100, x: [0, 10], y: [0, 10], stretch: true, axes: true }, clock())
    const grip = stage.drag({ x: 5, y: 5, name: 'Ball' })
    picture()
    const b = host().querySelector<HTMLButtonElement>('button[aria-label^="Ball"]')!
    const at = (x: number, y: number) => ({ clientX: stage.view.px(x), clientY: stage.view.py(y) })
    b.dispatchEvent(new MouseEvent('pointerdown', at(5, 5)))
    b.dispatchEvent(new MouseEvent('pointermove', at(-3, 40)))
    expect([grip.x, grip.y, b.style.display]).toEqual([0, 10, 'flex'])
  })
  it('works a field out in no more rows than can be seen, however thin its strip', () => {
    const stage = stage2d(host(), { height: 100, x: [0, 10], y: [0, 10], stretch: true }, clock())
    let asked = 0
    stage.draw((g) => { g.heat(() => { asked++; return 1 }, { x: [0, 0.01] }) })
    picture()
    expect(asked).toBeGreaterThan(0)
    expect(asked).toBeLessThanOrEqual(120 * 400)
  })
  it('keeps going where one of its drawings fails, and says so', () => {
    const report = vi.fn()
    vi.stubGlobal('reportError', report)
    const stage = stage2d(host(), {}, clock())
    stage.draw(() => { throw new Error('no') })
    picture()
    picture()
    expect(report).toHaveBeenCalled()
  })
  it('can be kept from being moved', () => {
    stage2d(host(), { move: false }, clock())
    expect(host().querySelector('[aria-label="View tools"]')).toBeNull()
  })
})

describe('plot2d', () => {
  it('fits its axes, names its curves and says the last values', () => {
    const plot = plot2d(host(), { x: 'days', y: 'people', series: ['Sick', 'Well'] }, clock())
    for (let i = 0; i <= 10; i++) plot.add(i, { Sick: i * 10, Well: 100 - i * 10 })
    picture()
    expect(words()).toEqual(expect.arrayContaining(['0', '10', 'days', 'people']))
    expect(host().textContent).toContain('SickWell')
    expect(host().querySelector('canvas')!.getAttribute('aria-label')).toBe('people by days. Now Sick 100, Well 0')
  })
  it('is empty again at Start again when it was filled as time went on, and not when it was given its curves', () => {
    const [grown, given] = [plot2d(host(), {}, clock()), plot2d(host(), {}, clock())]
    grown.add(1, 5)
    given.set([[0, 1], [1, 2]])
    for (const run of again.before) run()
    picture()
    const labels = [...host().querySelectorAll('canvas')].map((c) => c.getAttribute('aria-label'))
    expect(labels).toEqual(['Values by x', 'Values by x. Now 2'])
  })
  it('keeps only the last stretch of time it is to show', () => {
    const plot = plot2d(host(), { window: 5 }, clock())
    for (let i = 0; i <= 100; i++) plot.add(i, i)
    picture()
    expect(words()).not.toContain('20')
    expect(words()).toContain('100')
  })
})
