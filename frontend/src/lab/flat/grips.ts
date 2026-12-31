import type { LabFlatView, LabGrip, LabGripOptions, LabSpot } from '../../types/lab/flat'

// Things on a flat picture that the owner drags. Each is a button of the page, so that a finger finds it, the keyboard moves it and it has a name.

const TAP = 44
const SIZE = 9
const STEP = 0.01
const LARGE = 5
const KEYS: Record<string, readonly [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }

export function gripsOn(box: HTMLElement, view: LabFlatView, colorOf: (name: string) => string, moved: () => void) {
  const all: { put: () => void; spot: () => LabSpot | null }[] = []
  function add(o: LabGripOptions): LabGrip {
    const grip = { x: Number(o.x) || 0, y: Number(o.y) || 0, hidden: false }
    const b = document.createElement('button')
    b.type = 'button'
    // Moving it is no wish to see the page go, as a press on a button of the page's own is (player.ts).
    b.dataset.labOwn = ''
    b.setAttribute('aria-label', `${o.name ?? 'Handle'}: drag it, or move it with the arrow keys`)
    b.title = o.name ?? 'Drag it'
    b.style.cssText = `position:absolute;left:0;top:0;width:${TAP}px;height:${TAP}px;min-height:0;margin:0;padding:0;border:0;background:transparent;border-radius:50%;display:flex;align-items:center;justify-content:center;cursor:grab;touch-action:none`
    const dot = document.createElement('span')
    const size = (Number(o.size) || SIZE) * 2
    dot.style.cssText = `display:block;width:${size}px;height:${size}px;border-radius:50%;border:2px solid var(--panel);box-shadow:0 0 0 2px currentColor;background:currentColor;pointer-events:none`
    b.append(dot)
    box.append(b)
    const to = (x: number, y: number) => {
      const clamp = (v: number, r?: readonly [number, number]) => (r ? Math.min(Math.max(...r), Math.max(Math.min(...r), v)) : v)
      // Out of the picture nobody could take hold of it again.
      grip.x = clamp(clamp(x, view.x), o.within?.x)
      grip.y = clamp(clamp(y, view.y), o.within?.y)
      put()
      o.move?.(grip.x, grip.y)
      moved()
    }
    const put = () => {
      b.style.color = colorOf(o.color ?? 'accent')
      const [px, py] = [view.px(grip.x), view.py(grip.y)]
      const { left, top, width, height } = view.box
      b.style.display = !grip.hidden && px >= left - 1 && px <= left + width + 1 && py >= top - 1 && py <= top + height + 1 ? 'flex' : 'none'
      b.style.transform = `translate(${px - TAP / 2}px,${py - TAP / 2}px)`
    }
    let from: { x: number; y: number } | null = null
    b.addEventListener('pointerdown', (e) => {
      const r = box.getBoundingClientRect()
      from = { x: e.clientX - r.left - view.px(grip.x), y: e.clientY - r.top - view.py(grip.y) }
      b.setPointerCapture?.(e.pointerId)
    })
    b.addEventListener('pointermove', (e) => {
      if (!from) return
      const r = box.getBoundingClientRect()
      to(...view.at(e.clientX - r.left - from.x, e.clientY - r.top - from.y))
    })
    for (const end of ['pointerup', 'pointercancel', 'lostpointercapture'] as const) b.addEventListener(end, () => { from = null })
    b.addEventListener('keydown', (e) => {
      const way = KEYS[e.key]
      if (!way) return
      e.preventDefault()
      const by = STEP * (e.shiftKey ? LARGE : 1)
      to(grip.x + way[0] * by * (view.x[1] - view.x[0]), grip.y + way[1] * by * (view.y[1] - view.y[0]))
    })
    all.push({ put, spot: () => (b.style.display === 'none' ? null : { x: view.px(grip.x) - size / 2 - 3, y: view.py(grip.y) - size / 2 - 3, width: size + 6, height: size + 6 }) })
    put()
    return grip
  }
  /** The room they take, which no words go over. */
  const spots = () => all.map((g) => g.spot()).filter((s) => s !== null)
  return { add, spots, put: () => { for (const g of all) g.put() } }
}
