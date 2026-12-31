import type { LabFlatView, LabRange } from '../../types/lab/flat'

// How the world of a flat picture lies on it: the ranges the page asked for, all of them in view whatever the shape of the picture, and the owner's zoom and shift on top.

const CLOSEST = 200
const FARTHEST = 4
const span = ([a, b]: LabRange) => b - a

/** Two different numbers in their order, or the usual ones. */
export const rangeOf = (v: unknown, usual: LabRange): [number, number] => {
  const [a, b] = Array.isArray(v) || ArrayBuffer.isView(v) ? (v as unknown as number[]) : []
  return Number.isFinite(a) && Number.isFinite(b) && a !== b ? [Math.min(a!, b!), Math.max(a!, b!)] : [...usual]
}

export function viewOf(wants: { x: LabRange; y: LabRange }, stretch: boolean) {
  let asked = { x: [...wants.x] as [number, number], y: [...wants.y] as [number, number] }
  const box = { left: 0, top: 0, width: 1, height: 1 }
  let zoom = 1
  let shift = { x: 0, y: 0 }
  const view: LabFlatView = {
    box, x: [0, 1], y: [0, 1],
    get zoomed() { return zoom !== 1 || shift.x !== 0 || shift.y !== 0 },
    px: (x: number) => box.left + ((x - view.x[0]) / span(view.x)) * box.width,
    py: (y: number) => box.top + box.height - ((y - view.y[0]) / span(view.y)) * box.height,
    at: (px: number, py: number): [number, number] => [view.x[0] + ((px - box.left) / box.width) * span(view.x), view.y[0] + ((box.top + box.height - py) / box.height) * span(view.y)],
  }
  function settle() {
    let [wide, tall] = [span(asked.x), span(asked.y)]
    if (!stretch) {
      const unit = Math.max(wide / box.width, tall / box.height)
      ;[wide, tall] = [unit * box.width, unit * box.height]
    }
    const [cx, cy] = [(asked.x[0] + asked.x[1]) / 2 + shift.x, (asked.y[0] + asked.y[1]) / 2 + shift.y]
    view.x.splice(0, 2, cx - wide / zoom / 2, cx + wide / zoom / 2)
    view.y.splice(0, 2, cy - tall / zoom / 2, cy + tall / zoom / 2)
  }
  return {
    view,
    place(left: number, top: number, width: number, height: number) {
      Object.assign(box, { left, top, width: Math.max(1, width), height: Math.max(1, height) })
      settle()
    },
    show(x: LabRange, y: LabRange) { asked = { x: rangeOf(x, asked.x), y: rangeOf(y, asked.y) }; settle() },
    /** Nearer by a factor, with what is under this pixel staying there. */
    zoomAt(by: number, px: number, py: number) {
      const next = Math.min(CLOSEST, Math.max(1 / FARTHEST, zoom * by))
      const [x, y] = view.at(px, py)
      zoom = next
      settle()
      const [nx, ny] = view.at(px, py)
      shift = { x: shift.x + x - nx, y: shift.y + y - ny }
      settle()
    },
    pan(dx: number, dy: number) {
      shift = { x: shift.x - (dx / box.width) * span(view.x), y: shift.y + (dy / box.height) * span(view.y) }
      settle()
    },
    home() { zoom = 1; shift = { x: 0, y: 0 }; settle() },
  }
}
