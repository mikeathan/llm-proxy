import type { LabFlatView, LabLegendLine, LabLegendScale, LabSpot } from '../../types/lab/flat'
import type { colorsOf } from './colors'
import { numberOf, tableOf, ticksOf } from './scale'

// What stands round a flat picture: its axes with round numbers, its grid, and the legend.

const FONT = '12px system-ui, sans-serif'
export const MARGIN = { left: 46, bottom: 24, named: 18, right: 12, top: 10 }
const [EACH_X, EACH_Y] = [80, 46]
const SWATCH = 14
const ROW = 18
const BAR = { width: 120, height: 8 }
const PAD = 8

type Colors = ReturnType<typeof colorsOf>

export function drawAxes(ctx: CanvasRenderingContext2D, view: LabFlatView, colors: Colors, { grid, axes, names }: { grid: boolean; axes: boolean; names: { x?: string; y?: string } }) {
  const { left, top, width, height } = view.box
  const [xs, ys] = [ticksOf(view.x, width / EACH_X), ticksOf(view.y, height / EACH_Y)]
  ctx.lineWidth = 1
  ctx.strokeStyle = colors.of('line')
  if (grid) {
    ctx.globalAlpha = 0.4
    ctx.beginPath()
    for (const x of xs) { const px = Math.round(view.px(x)) + 0.5; ctx.moveTo(px, top); ctx.lineTo(px, top + height) }
    for (const y of ys) { const py = Math.round(view.py(y)) + 0.5; ctx.moveTo(left, py); ctx.lineTo(left + width, py) }
    ctx.stroke()
    ctx.globalAlpha = 1
  }
  if (!axes) return
  ctx.beginPath()
  ctx.moveTo(left + 0.5, top)
  ctx.lineTo(left + 0.5, top + height + 0.5)
  ctx.lineTo(left + width, top + height + 0.5)
  ctx.stroke()
  ctx.font = FONT
  ctx.fillStyle = colors.of('muted')
  ctx.textBaseline = 'top'
  ctx.textAlign = 'center'
  for (const x of xs) ctx.fillText(numberOf(x, xs[1]! - xs[0]!), view.px(x), top + height + 6)
  ctx.textAlign = 'right'
  ctx.textBaseline = 'middle'
  for (const y of ys) ctx.fillText(numberOf(y, ys[1]! - ys[0]!), left - 6, view.py(y))
  ctx.fillStyle = colors.of('text')
  if (names.x) { ctx.textAlign = 'right'; ctx.textBaseline = 'bottom'; ctx.fillText(names.x, left + width, top + height + MARGIN.bottom + MARGIN.named - 2) }
  // Level, over its axis: words that stand on their side are hard to read.
  if (names.y) { ctx.textAlign = 'left'; ctx.textBaseline = 'top'; ctx.fillText(names.y, 4, 2) }
}

/** In the upper left corner, on a ground of its own; gives back the room it takes. */
export function drawLegend(ctx: CanvasRenderingContext2D, view: LabFlatView, colors: Colors, legend: { lines: LabLegendLine[]; scales: LabLegendScale[] }): LabSpot[] {
  const { lines, scales } = legend
  if (!lines.length && !scales.length) return []
  ctx.font = FONT
  const wide = Math.max(...lines.map((l) => SWATCH + 8 + ctx.measureText(l.name).width), ...scales.map((s) => Math.max(BAR.width, ctx.measureText(s.name).width)))
  const spot = { x: view.box.left + PAD, y: view.box.top + PAD, width: wide + 2 * PAD, height: lines.length * ROW + scales.length * ROW * 2.6 + PAD }
  ctx.globalAlpha = 0.88
  ctx.fillStyle = colors.of('panel')
  ctx.beginPath()
  ctx.roundRect(spot.x, spot.y, spot.width, spot.height, 4)
  ctx.fill()
  ctx.globalAlpha = 1
  const x = spot.x + PAD
  let y = spot.y + PAD / 2 + ROW / 2
  ctx.textBaseline = 'middle'
  for (const { name, color, shape, dash } of lines) {
    ctx.fillStyle = ctx.strokeStyle = color
    if (shape === 'line') {
      ctx.lineWidth = 2.5
      ctx.setLineDash(dash ? [4, 3] : [])
      ctx.beginPath()
      ctx.moveTo(x, y)
      ctx.lineTo(x + SWATCH, y)
      ctx.stroke()
      ctx.setLineDash([])
    } else {
      ctx.beginPath()
      if (shape === 'dot') ctx.arc(x + SWATCH / 2, y, 4.5, 0, 2 * Math.PI)
      else ctx.roundRect(x + 1, y - 5, SWATCH - 2, 10, 2)
      ctx.fill()
    }
    ctx.fillStyle = colors.of('text')
    ctx.textAlign = 'left'
    ctx.fillText(name, x + SWATCH + 8, y)
    y += ROW
  }
  for (const { name, colors: table, range } of scales) {
    ctx.fillStyle = colors.of('text')
    ctx.textAlign = 'left'
    ctx.fillText(name, x, y)
    const shades = tableOf(table)
    for (let i = 0; i < BAR.width; i++) {
      const at = Math.round((i / (BAR.width - 1)) * 255) * 4
      ctx.fillStyle = `rgb(${shades[at]} ${shades[at + 1]} ${shades[at + 2]})`
      ctx.fillRect(x + i, y + ROW / 2, 1.5, BAR.height)
    }
    ctx.fillStyle = colors.of('muted')
    ctx.fillText(three(range[0]), x, y + ROW * 1.45)
    ctx.textAlign = 'right'
    ctx.fillText(three(range[1]), x + BAR.width, y + ROW * 1.45)
    y += ROW * 2.6
  }
  return [spot]
}
/** A measured value moves all the time: two figures of it are read. */
const three = (v: number) => numberOf(Number(v.toPrecision(2)))
