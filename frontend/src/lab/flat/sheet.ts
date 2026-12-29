// A canvas that is always as sharp as the screen, drawn only when something may have changed.

const MOST_RATIO = 2.5
const AWAKE_MS = 400
const STILL_MS = 500
const WAKES = ['pointerdown', 'pointermove', 'pointerup', 'wheel', 'click', 'input', 'change', 'keydown', 'message'] as const

interface Clock { nextFrame(run: (now: number) => void): void; now(): number }

export function sheetOn(host: Element, height: number, clock: Clock | undefined, draw: (width: number, height: number) => void) {
  const box = document.createElement('div')
  box.style.position = 'relative'
  const canvas = document.createElement('canvas')
  canvas.dataset.labStage = ''
  canvas.style.cssText = `display:block;width:100%;height:${height}px`
  box.append(canvas)
  host.append(box)
  const ctx = canvas.getContext('2d')!
  // The browser's own, taken before the page is there: the clock of the frame stands still while a page does.
  const next = clock?.nextFrame ?? globalThis.requestAnimationFrame.bind(globalThis)
  const now = clock?.now ?? (() => performance.now())
  let tall = height
  let awake = 0
  let drawn = -Infinity
  const paint = () => {
    const width = canvas.clientWidth || host.clientWidth || tall
    const ratio = Math.min(MOST_RATIO, globalThis.devicePixelRatio || 1)
    const [w, h] = [Math.round(width * ratio), Math.round(tall * ratio)]
    if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h }
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0)
    ctx.clearRect(0, 0, width, tall)
    drawn = now()
    draw(width, tall)
  }
  const self = {
    box, canvas, ctx,
    get height() { return tall },
    wake: () => { awake = now() + AWAKE_MS },
    paint,
    /** Its own height, or another for a while. */
    tall(to: number) { tall = to; canvas.style.height = `${to}px`; paint() },
  }
  for (const name of WAKES) window.addEventListener(name, self.wake, { capture: true, passive: true })
  const loop = () => {
    const at = now()
    if (at < awake || at - drawn > STILL_MS) paint()
    next(loop)
  }
  // The first picture is one of all that the page put in it.
  next(loop)
  new ResizeObserver(() => paint()).observe(canvas)
  return self
}
