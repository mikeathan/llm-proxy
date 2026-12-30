import type { viewOf } from './view'
import { box, iconButton, TAP } from '../stage/viewButtons'

// The owner's hand on a flat picture: a wheel or two fingers zoom to what they point at, a drag shifts the view, and the buttons do the same.

const CLOSER = 1.25
const WHEEL = 0.0016
const STILL = 5
const STEP = 40
const KEYS: Record<string, readonly [number, number]> = { ArrowLeft: [1, 0], ArrowRight: [-1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }

export function handOn(host: HTMLElement, canvas: HTMLCanvasElement, flat: ReturnType<typeof viewOf>, { small, changed, pressed }: { small: boolean; changed: () => void; pressed: (x: number, y: number) => void }) {
  const { view } = flat
  const down = new Map<number, { x: number; y: number }>()
  let gone = 0
  /** A wheel over a picture nobody has pressed scrolls the page on. */
  let held = false
  const places = (e: PointerEvent | WheelEvent) => { const r = canvas.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top } }
  /** One finger scrolls the page until the picture is zoomed: then it shifts the picture. */
  const touch = () => { canvas.style.touchAction = view.zoomed ? 'none' : 'pan-y' }
  const done = () => { touch(); changed() }
  touch()
  canvas.addEventListener('wheel', (e) => {
    if (!held && !e.ctrlKey && !e.metaKey) return
    e.preventDefault()
    const at = places(e)
    flat.zoomAt(Math.exp(-e.deltaY * WHEEL * (e.ctrlKey ? 4 : 1)), at.x, at.y)
    done()
  }, { passive: false })
  canvas.addEventListener('pointerdown', (e) => {
    held = true
    gone = 0
    down.set(e.pointerId, places(e))
    canvas.setPointerCapture?.(e.pointerId)
  })
  canvas.addEventListener('pointerleave', () => { if (!down.size) held = false })
  canvas.addEventListener('pointermove', (e) => {
    const was = down.get(e.pointerId)
    if (!was) return
    const now = places(e)
    const other = [...down].find(([id]) => id !== e.pointerId)?.[1]
    gone += Math.hypot(now.x - was.x, now.y - was.y)
    if (other) {
      const [a, b] = [Math.hypot(was.x - other.x, was.y - other.y), Math.hypot(now.x - other.x, now.y - other.y)]
      if (a > 0 && b > 0) flat.zoomAt(b / a, (now.x + other.x) / 2, (now.y + other.y) / 2)
      flat.pan((now.x - was.x) / 2, (now.y - was.y) / 2)
      done()
    } else if (gone > STILL && (e.pointerType !== 'touch' || view.zoomed)) {
      flat.pan(now.x - was.x, now.y - was.y)
      done()
    }
    down.set(e.pointerId, now)
  })
  canvas.addEventListener('pointerup', (e) => {
    const at = places(e)
    if (down.size === 1 && gone <= STILL) pressed(at.x, at.y)
    down.delete(e.pointerId)
  })
  canvas.addEventListener('pointercancel', (e) => { down.delete(e.pointerId) })
  const middle = (by: number) => { flat.zoomAt(by, view.box.left + view.box.width / 2, view.box.top + view.box.height / 2); done() }
  const home = () => { flat.home(); done() }
  canvas.addEventListener('keydown', (e) => {
    const way = KEYS[e.key]
    if (way) flat.pan(way[0] * STEP, way[1] * STEP)
    else if (e.key === '+' || e.key === '=') return void middle(CLOSER)
    else if (e.key === '-') return void middle(1 / CLOSER)
    else if (e.key === 'Home') return void home()
    else return
    e.preventDefault()
    done()
  })
  // On a phone two fingers do it, and only the way back needs a button.
  const bar = box(`position:absolute;right:8px;top:8px;display:flex;gap:2px;padding:0;background:color-mix(in srgb, var(--panel) 90%, transparent)`, 'card')
  bar.dataset.labOwn = ''
  bar.setAttribute('role', 'group')
  bar.setAttribute('aria-label', 'View tools')
  const tools = [iconButton('closer', 'Zoom in'), iconButton('farther', 'Zoom out'), iconButton('reset', 'Reset view', 'Back to how it opened')] as const
  tools[0].addEventListener('click', () => middle(CLOSER))
  tools[1].addEventListener('click', () => middle(1 / CLOSER))
  tools[2].addEventListener('click', home)
  for (const b of tools) b.style.minWidth = TAP
  if (small) tools[0].style.display = tools[1].style.display = 'none'
  bar.append(...tools)
  host.append(bar)
  /** With each picture: on a phone the way back is there once there is one. */
  return () => { bar.style.display = small && !view.zoomed ? 'none' : 'flex' }
}
