import type { LabFrameClock } from '../../types/lab'
import type { LabPlot, LabPlotOptions, LabPoint2 } from '../../types/lab/flat'
import { box } from '../stage/viewButtons'
import { colorsOf } from './colors'
import { drawAxes, MARGIN } from './frame'
import { penOf } from './pen'
import { numberOf, ticksOf } from './scale'
import { sheetOn } from './sheet'
import { viewOf } from './view'

// Values against time or anything else (ADR-0203): plot2d(element, options). The axes fit what is in it, each curve is named at its end and in the legend, and what
// is under the pointer is read off in words.

const HEIGHT = 180
/** More points than this are thinned to every other one: the curve looks the same. */
const MOST = 3000
const ROOM = 0.06
const ENDS = 90
const WORDS = 14
const LEAST_WIDE = 420
const FONT = '12px system-ui, sans-serif'
type Curve = [number, number][]

export function plot2d(host: Element, given: LabPlotOptions = {}, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabPlot {
  const options = given ?? {}
  const colors = colorsOf()
  const { series } = options
  const chosen = new Map<string, string | null>(Array.isArray(series) ? series.map((n) => [String(n), null]) : Object.entries((series ?? {}) as Record<string, string>))
  const curves = new Map<string, Curve>([...chosen.keys()].map((n) => [n, []]))
  // A colour goes with its name, and stays with it whichever others there are.
  const colorOf = (name: string) => { const own = chosen.get(name); return own ? colors.of(own) : colors.nth([...curves.keys()].indexOf(name)) }
  const curveOf = (name: string) => { let c = curves.get(name); if (!c) curves.set(name, (c = [])); return c }

  const legend = box('display:flex;flex-wrap:wrap;gap:2px 14px;padding:0 0 4px 4px;font-size:12px')
  // Read with the graph: a phone keeps it (phoneRoom.ts).
  legend.dataset.keep = ''
  host.append(legend)
  const flat = viewOf({ x: [0, 1], y: [0, 1] }, true)
  const { view } = flat
  const sheet = sheetOn(host, Number(options.height) || HEIGHT, clock, paint)
  const { canvas, ctx } = sheet
  canvas.setAttribute('role', 'img')
  const drawn = penOf(ctx, view, colors)
  let over: number | null = null
  canvas.addEventListener('pointermove', (e) => { over = e.clientX - canvas.getBoundingClientRect().left })
  canvas.addEventListener('pointerleave', () => { over = null })

  let written = ''
  /** Words of the page and not of the picture, so that they are read out too. */
  function write(values: [string, string][]) {
    const now = JSON.stringify([values, values.map(([n]) => (n ? colorOf(n) : ''))])
    if (now === written) return
    written = now
    legend.replaceChildren(...values.map(([name, value]) => {
      const line = document.createElement('span')
      line.style.cssText = 'display:inline-flex;align-items:center;gap:6px'
      const mark = document.createElement('span')
      mark.style.cssText = `width:14px;height:3px;border-radius:2px;background:${name ? colorOf(name) : 'transparent'}`
      mark.setAttribute('aria-hidden', 'true')
      const words = document.createElement('span')
      words.textContent = [name, value].filter(Boolean).join(' ')
      words.style.fontVariantNumeric = 'tabular-nums'
      if (name) line.append(mark)
      line.append(words)
      return line
    }))
  }

  function rangeNow() {
    let [x0, x1, y0, y1] = [Infinity, -Infinity, Infinity, -Infinity]
    for (const c of curves.values()) for (const [x] of c) { x0 = Math.min(x0, x); x1 = Math.max(x1, x) }
    if (options.window && x1 - x0 > options.window) x0 = x1 - options.window
    for (const c of curves.values()) for (const [x, y] of c) if (x >= x0) { y0 = Math.min(y0, y); y1 = Math.max(y1, y) }
    if (!(x1 > x0)) [x0, x1] = [Number.isFinite(x0) ? x0 : 0, (Number.isFinite(x0) ? x0 : 0) + (options.window || 1)]
    if (!(y1 >= y0)) [y0, y1] = [0, 1]
    // From 0 where the values are near it: how much there is of something is then a height.
    if (y0 > 0 && y0 < y1 * 0.6) y0 = 0
    const room = (y1 - y0 || Math.abs(y1) || 1) * ROOM
    const [low, high] = options.range ?? [y0 === 0 ? 0 : y0 - room, y1 + room]
    return { x: [x0, x1] as const, y: [low, high] as const }
  }
  const nearest = (c: Curve, x: number) => c.reduce<[number, number] | null>((best, p) => (!best || Math.abs(p[0] - x) < Math.abs(best[0] - x) ? p : best), null)

  function paint(width: number, height: number) {
    colors.forget()
    const many = [...curves].filter(([, c]) => c.length)
    // One curve is what the axis says; of several each has its name where it ends, while there is room for it.
    const ends = many.length > 1 && many.length <= 4 && width >= LEAST_WIDE ? ENDS : 0
    const names = { ...(options.x ? { x: options.x } : {}), ...(options.y ? { y: options.y } : {}) }
    const top = MARGIN.top + (names.y ? MARGIN.named : 0)
    flat.place(MARGIN.left, top, width - MARGIN.left - MARGIN.right - ends, height - top - MARGIN.bottom - (names.x ? MARGIN.named : 0))
    const { x, y } = rangeNow()
    flat.show(x, y)
    drawn.begin()
    drawAxes(ctx, view, colors, { grid: true, axes: true, names })
    ctx.save()
    ctx.beginPath()
    ctx.rect(view.box.left, 0, view.box.width + 1, height)
    ctx.clip()
    for (const [name, c] of many) {
      drawn.pen.line(c, { color: colorOf(name), width: 2 })
      if (options.dots) for (const [px, py] of c) drawn.pen.dot(px, py, { color: colorOf(name), size: 4 })
    }
    ctx.restore()
    if (ends) {
      // One under the other, in the order of their curves.
      let free = view.box.top
      const at = many.map(([name, c]) => ({ name, y: view.py(c[c.length - 1]![1]) })).sort((p, q) => p.y - q.y)
      ctx.font = FONT
      ctx.fillStyle = colors.of('text')
      ctx.textAlign = 'left'
      ctx.textBaseline = 'middle'
      at.forEach(({ name, y }, i) => {
        const last = view.box.top + view.box.height - (at.length - 1 - i) * WORDS
        const to = Math.min(last, Math.max(free, y))
        free = to + WORDS
        ctx.fillText(name.length > 13 ? `${name.slice(0, 12)}…` : name, view.box.left + view.box.width + 6, to)
      })
    }
    const at = over === null || over < view.box.left || over > view.box.left + view.box.width ? null : view.at(over, 0)[0]
    const read = at === null || !many.length ? null : many.map(([name, c]) => ({ name, p: nearest(c, at)! }))
    if (read) {
      const px = view.px(read[0]!.p[0])
      ctx.beginPath()
      ctx.moveTo(px, view.box.top)
      ctx.lineTo(px, view.box.top + view.box.height)
      ctx.strokeStyle = colors.of('muted')
      ctx.lineWidth = 1
      ctx.stroke()
      for (const { name, p } of read) {
        drawn.pen.dot(p[0], p[1], { color: 'panel', size: 6 })
        drawn.pen.dot(p[0], p[1], { color: colorOf(name), size: 4 })
      }
    }
    const step = (r: readonly [number, number]) => { const t = ticksOf(r, 50); return t.length > 1 ? t[1]! - t[0]! : 0 }
    const said = (v: number) => numberOf(v, step(view.y))
    if (read) write([['', `${options.x ?? 'x'} ${numberOf(read[0]!.p[0], step(view.x))}`], ...read.map(({ name, p }): [string, string] => [name, said(p[1])])])
    else write([...curves.keys()].length > 1 ? [...curves.keys()].map((n): [string, string] => [n, '']) : [])
    const last = many.map(([name, c]) => `${name} ${said(c[c.length - 1]![1])}`.trim()).join(', ')
    canvas.setAttribute('aria-label', `${options.title ?? `${options.y ?? 'Values'} by ${options.x ?? 'x'}`}${last ? `. Now ${last}` : ''}`)
  }

  function put(name: string, x: number, y: unknown) {
    if (typeof y !== 'number' || !Number.isFinite(x) || !Number.isFinite(y)) return
    const c = curveOf(name)
    const last = c[c.length - 1]
    // The same moment again is a new value for it, and an earlier one a new beginning.
    if (last && last[0] === x) { last[1] = y; return }
    if (last && x < last[0]) c.length = 0
    c.push([x, y])
    if (options.window) while (c.length > 2 && c[1]![0] < x - options.window) c.shift()
    if (c.length > MOST) c.splice(0, c.length, ...c.filter((_p, i) => i % 2 === 0 || i === c.length - 1))
  }
  const first = () => [...chosen.keys()][0] ?? ''
  const plot: LabPlot = {
    add(x, values) {
      if (typeof values === 'number') put(first(), Number(x), values)
      else for (const [name, y] of Object.entries(values ?? {})) put(name, Number(x), y)
      sheet.wake()
    },
    set(given) {
      const all: [string, readonly LabPoint2[]][] = Array.isArray(given) ? [[first(), given as readonly LabPoint2[]]] : Object.entries(given as Record<string, readonly LabPoint2[]>)
      for (const [name, points] of all) curves.set(name, points.filter((p) => Number.isFinite(p[0]) && Number.isFinite(p[1])).map((p) => [p[0], p[1]]))
      sheet.wake()
    },
    clear() { for (const c of curves.values()) c.length = 0; sheet.wake() },
  }
  // Values over time begin anew with it, before the page puts its first ones in.
  let adds = false
  const add = plot.add
  plot.add = (x, values) => { adds = true; add(x, values) }
  clock?.beforeRestart(() => { if (adds) plot.clear() })
  return plot
}
