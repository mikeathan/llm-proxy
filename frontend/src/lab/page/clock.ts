// The time of the Lab's frame (ADR-0188): one clock behind everything a page can move with, so that whatever the model wrote can be stood still, slowed, hurried
// and brought to a place in time without its help. The page's own requestAnimationFrame, setTimeout, setInterval, performance.now and Date.now all follow it;
// `new Date()` still tells the real time. It never runs backwards: a page whose time did would break, so going back is starting again (player.ts).

import type { LabFrameClock } from '../../types/lab'

type Host = Window & typeof globalThis
type Loop = (now: number) => void
interface Timer { run: () => void; due: number; every: number }

const FRAME_MS = 1000 / 60
/** The longest a picture may stand for, so that a page that was away does not jump. */
const MAX_GAP_MS = 100
/** The longest single step; a longer stretch of time is walked in several. */
const MAX_SLICE_MS = 50
/** The least an interval may be, as in a browser. */
const MIN_EVERY_MS = 4
/** How long one picture may be worked on when hurrying to a place in time: it stays a moving picture. */
const HURRY_MS = 24
/** How deep a chain of promises is followed between two steps when hurrying, for a page that awaits its timers. */
const SETTLE = 4
/** The step for an input that was moved while time stands still: enough to draw by, too small to see, and not 0, which a page may divide by. */
const GLANCE_S = 1e-6
/** Shares of a picture add up with a rounding error. */
const NEARLY_ONE = 1 - 1e-6

/** Takes the clocks of `host` over. `also` says whether something else on the page moves by itself. */
export function clockOf(host: Host, also: () => boolean = () => false): LabFrameClock {
  const nextFrame = host.requestAnimationFrame.bind(host)
  const now = host.performance.now.bind(host.performance)
  const dateNow = host.Date.now.bind(host.Date)
  let at = now()
  const dateFrom = dateNow() - at
  let from = at
  let ids = 0
  let loops = new Map<number, Loop>()
  const timers = new Map<number, Timer>()
  const steps: ((dt: number) => void)[] = []
  const watchers: Loop[] = []
  const restarts: (() => void)[] = []
  const first: (() => void)[] = []
  let awaited = 0
  const followers: (() => void)[] = []
  let opened = false
  let moves = false
  let looking = false
  let glancing = false
  let target: number | null = null
  let share = 0
  let last: number | null = null
  let busy = false

  // What the page throws goes where its other errors go, and stops nothing here.
  const safely = (run: () => void) => { try { run() } catch (e) { host.reportError(e) } }

  host.requestAnimationFrame = (run) => { loops.set(++ids, run); return ids }
  host.cancelAnimationFrame = (id) => { loops.delete(id) }
  const timer = (repeats: boolean) => (run: TimerHandler, ms?: number, ...given: unknown[]) => {
    const wait = Math.max(repeats ? MIN_EVERY_MS : 0, Number(ms) || 0)
    const act = typeof run === 'function' ? () => run(...given) : () => (0, eval)(run)
    timers.set(++ids, { run: act, due: at + wait, every: repeats ? wait : 0 })
    return ids
  }
  const clear = (id?: number) => { if (id !== undefined) timers.delete(id) }
  Object.assign(host, { setTimeout: timer(false), setInterval: timer(true), clearTimeout: clear, clearInterval: clear })
  Object.defineProperty(host.performance, 'now', { value: () => at, configurable: true, writable: true })
  host.Date.now = () => Math.round(dateFrom + at)

  function runTimers() {
    for (const [id, t] of [...timers].sort((a, b) => a[1].due - b[1].due)) {
      while (timers.has(id) && t.due <= at) {
        if (t.every) t.due += t.every
        else timers.delete(id)
        safely(t.run)
      }
    }
  }
  function runLoops() {
    const turn = loops
    loops = new Map()
    for (const run of turn.values()) safely(() => run(at))
  }
  /** Lets time pass; `turn` is how much of a picture it is, for loops that move a fixed amount each time they are called. */
  function pass(ms: number, turn: number) {
    at += ms
    runTimers()
    for (const step of steps) safely(() => step(ms / 1000))
    share += turn
    if (share < NEARLY_ONE) return
    share = Math.max(0, share - 1)
    runLoops()
  }

  function open() {
    runTimers()
    moves = clock.moves
    opened = true
    // A page with nothing that moves by itself has nothing to stand still: what it does when it is pressed is done at once.
    if (!moves) clock.playing = true
    runLoops()
  }
  async function hurry() {
    const began = now()
    while (target !== null && at < target && now() - began < HURRY_MS) {
      pass(Math.min(FRAME_MS, target - at), 1)
      for (let i = 0; i < SETTLE; i++) await null
    }
    if (target !== null && at >= target) target = null
  }
  function play(gap: number) {
    const total = gap * clock.speed
    const slices = Math.max(1, Math.ceil(clock.speed), Math.ceil(total / MAX_SLICE_MS))
    for (let i = 0; i < slices; i++) pass(total / slices, clock.speed / slices)
  }
  async function picture(real: number) {
    nextFrame(picture)
    const gap = last === null ? 0 : Math.min(MAX_GAP_MS, real - last)
    last = real
    if (busy || clock.waiting) return
    busy = true
    if (!opened) open()
    else if (target !== null) await hurry()
    else if (clock.playing) play(gap)
    else {
      runTimers()
      if (glancing) for (const step of steps) safely(() => step(GLANCE_S))
      if (looking) runLoops()
    }
    looking = glancing = false
    busy = false
    for (const run of watchers) run(real)
  }
  nextFrame(picture)

  const clock: LabFrameClock = {
    playing: false,
    speed: 1,
    // In whole milliseconds: a hair under 4 seconds, from adding up shares, would be read as 3.
    get time() { return Math.round(at - from) / 1000 },
    get seeking() { return target !== null },
    get loops() { return loops.size > 0 },
    get moves() { return opened ? moves : steps.length > 0 || loops.size > 0 || timers.size > 0 || also() },
    goTo: (seconds) => { target = seconds === null ? null : from + seconds * 1000 },
    zero: () => { from = at; target = null },
    look: (stepping = false) => { looking = true; glancing ||= stepping },
    get restarts() { return restarts.length > 0 },
    onRestart: (run) => { restarts.push(run) },
    afterRestart: (run) => { followers.push(run) },
    beforeRestart: (run) => { first.push(run) },
    get waiting() { return !opened && awaited > 0 },
    waitFor: (ready) => {
      awaited++
      const done = () => { awaited-- }
      ready.then(done, done)
    },
    restart: () => { for (const run of [...first, ...restarts, ...followers]) safely(run) },
    onStep: (step) => { steps.push(step) },
    onPicture: (run) => { watchers.push(run) },
    nextFrame, now,
  }
  return clock
}
