import type { LabFlatStyle, LabFlatText, LabFlatView, LabHeatOptions, LabHeatValues, LabLegendLine, LabLegendScale, LabPen, LabPoint2, LabSpot, LabTurn } from '../../types/lab/flat'
import type { colorsOf } from './colors'
import { spotFor } from './labels'
import { levelOf, tableOf } from './scale'
import { rangeOf } from './view'

// What a page of the Lab draws a flat picture with (ADR-0203), in units of its own: widths, dots and words keep their size at every zoom. Whatever is given a name
// is in the legend, and words put beside a place find room for themselves.

const FONT = 'system-ui, sans-serif'
const WORDS = 13
const LEAST_WORDS = 12
const LINE = 2
const DOT = 4
const DASH = [6, 5]
const HEAD = 9
const COLS = 120
/** A thin strip that goes all the way up would else ask for tens of thousands. */
const MOST_ROWS = 400
/** A measured scale goes to its next level by this share a picture, so that it does not flicker. */
const FOLLOWS = 0.06
const STRAIGHT: LabTurn = [1, 0, 0, 1, 0, 0]
const PAD = 4

const known = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? v : usual)

interface Sheet { canvas: HTMLCanvasElement; pen: CanvasRenderingContext2D; picture: ImageData }

export function penOf(ctx: CanvasRenderingContext2D, view: LabFlatView, colors: ReturnType<typeof colorsOf>) {
  let turn = STRAIGHT
  let size = 1
  const labels: { words: string; x: number; y: number; style: LabFlatText }[] = []
  const lines = new Map<string, LabLegendLine>()
  const scales = new Map<string, LabLegendScale>()
  /** The legend keeps its order also when one of them is not drawn for a while. */
  const order: string[] = []
  const levels: [number, number][] = []
  const sheets: Sheet[] = []
  let heats = 0

  const place = (x: number, y: number): [number, number] => {
    const [a, b, c, d, e, f] = turn
    return [view.px(a * x + c * y + e), view.py(b * x + d * y + f)]
  }
  const unit = () => (view.box.width / (view.x[1] - view.x[0])) * size
  const note = (style: LabFlatStyle | undefined, color: string, shape: LabLegendLine['shape']) => {
    if (!style?.name) return
    if (!order.includes(style.name)) order.push(style.name)
    lines.set(style.name, { name: style.name, color, shape, dash: !!style.dash })
  }
  /** Fills and strokes the path that was made, as a shape or as a line. */
  function finish(style: LabFlatStyle, asLine: boolean) {
    const color = colors.of(style.color ?? 'text')
    ctx.globalAlpha = Math.max(0, Math.min(1, known(style.alpha, 1)))
    const fill = style.fill === true ? color : typeof style.fill === 'string' ? colors.of(style.fill) : null
    if (fill) { ctx.fillStyle = fill; ctx.fill() }
    const width = known(style.width, asLine || !fill ? LINE : 0)
    if (width > 0) {
      ctx.strokeStyle = color
      ctx.lineWidth = width
      ctx.setLineDash(style.dash ? (Array.isArray(style.dash) ? style.dash : DASH) : [])
      ctx.stroke()
      ctx.setLineDash([])
    }
    ctx.globalAlpha = 1
    note(style, fill ?? color, fill && !asLine ? 'fill' : 'line')
  }
  /** A point that is no number breaks the line. */
  function trace(points: readonly LabPoint2[]) {
    ctx.beginPath()
    let on = false
    for (const p of points) {
      const [x, y] = place(p[0], p[1])
      if (!Number.isFinite(x) || !Number.isFinite(y)) { on = false; continue }
      if (on) ctx.lineTo(x, y)
      else ctx.moveTo(x, y)
      on = true
    }
  }
  const fontOf = (style: LabFlatText) => `${style.bold ? 600 : 400} ${Math.max(LEAST_WORDS, known(style.size, WORDS))}px ${FONT}`
  function write(words: string, x: number, y: number, style: LabFlatText) {
    ctx.font = fontOf(style)
    ctx.textBaseline = 'middle'
    ctx.textAlign = style.align ?? 'left'
    if (style.back) {
      const wide = ctx.measureText(words).width
      const tall = Math.max(LEAST_WORDS, known(style.size, WORDS)) + 2 * PAD
      const left = style.align === 'center' ? x - wide / 2 : style.align === 'right' ? x - wide : x
      ctx.globalAlpha = 0.85
      ctx.fillStyle = colors.of('panel')
      ctx.fillRect(left - PAD, y - tall / 2, wide + 2 * PAD, tall)
      ctx.globalAlpha = 1
    }
    ctx.fillStyle = colors.of(style.color ?? 'text')
    ctx.fillText(words, x, y)
  }

  function sheetOf(i: number, cols: number, rows: number): Sheet | null {
    const old = sheets[i]
    if (old && old.canvas.width === cols && old.canvas.height === rows) return old
    const canvas = document.createElement('canvas')
    canvas.width = cols
    canvas.height = rows
    const pen = canvas.getContext('2d')
    return pen ? (sheets[i] = { canvas, pen, picture: pen.createImageData(cols, rows) }) : null
  }
  /** The field in numbers, and how it lies: rows from the lowest y up. */
  function fieldOf(values: LabHeatValues, o: LabHeatOptions, x: [number, number], y: [number, number]) {
    if (typeof values !== 'function') {
      const cols = Math.max(1, Math.round(known(o.cols, Math.sqrt(values.length))))
      return { cols, rows: Math.max(1, Math.floor(values.length / cols)), field: values }
    }
    const cols = Math.max(2, Math.round(known(o.cols, COLS)))
    const rows = Math.max(2, Math.round(known(o.rows, Math.min(MOST_ROWS, (cols * (y[1] - y[0]) * view.box.height * (view.x[1] - view.x[0])) / ((x[1] - x[0]) * view.box.width * (view.y[1] - view.y[0]))))))
    const field = new Float32Array(cols * rows)
    for (let r = 0; r < rows; r++) for (let c = 0; c < cols; c++) field[r * cols + c] = values(x[0] + ((c + 0.5) / cols) * (x[1] - x[0]), y[0] + ((r + 0.5) / rows) * (y[1] - y[0]))
    return { cols, rows, field }
  }

  const pen: LabPen = {
    view, ctx,
    color: colors.of,
    line(points, style = {}) {
      trace(points)
      if (style.close) ctx.closePath()
      ctx.lineJoin = ctx.lineCap = 'round'
      finish(style, !style.fill)
    },
    curve(f, style = {}) {
      const points: LabPoint2[] = []
      for (let px = view.box.left; px <= view.box.left + view.box.width; px += 1.5) {
        const x = view.at(px, 0)[0]
        points.push([x, f(x)])
      }
      pen.line(points, style)
    },
    circle(x, y, radius, style = {}) {
      const [px, py] = place(x, y)
      ctx.beginPath()
      if (Number.isFinite(px + py)) ctx.ellipse(px, py, Math.abs(radius) * unit(), Math.abs(radius) * size * (view.box.height / (view.y[1] - view.y[0])), 0, 0, 2 * Math.PI)
      finish(style, false)
    },
    dot(x, y, style = {}) {
      const [px, py] = place(x, y)
      if (!Number.isFinite(px + py)) return
      const color = colors.of(style.color ?? 'accent')
      ctx.globalAlpha = Math.max(0, Math.min(1, known(style.alpha, 1)))
      ctx.beginPath()
      ctx.arc(px, py, Math.max(0.5, known(style.size, DOT)), 0, 2 * Math.PI)
      ctx.fillStyle = color
      ctx.fill()
      ctx.globalAlpha = 1
      note(style, color, 'dot')
    },
    rect(x, y, width, height, style = {}) {
      const round = Math.min(Math.abs(width), Math.abs(height), 2 * known(style.round, 0)) / 2
      if (round > 0 && turn === STRAIGHT) {
        const [[l, t], [r, b]] = [place(Math.min(x, x + width), Math.max(y, y + height)), place(Math.max(x, x + width), Math.min(y, y + height))]
        ctx.beginPath()
        ctx.roundRect(l, t, r - l, b - t, round * unit())
      } else {
        trace([[x, y], [x + width, y], [x + width, y + height], [x, y + height]])
        ctx.closePath()
      }
      ctx.lineJoin = 'round'
      finish(style, false)
    },
    arrow(x1, y1, x2, y2, style = {}) {
      const [[ax, ay], [bx, by]] = [place(x1, y1), place(x2, y2)]
      const long = Math.hypot(bx - ax, by - ay)
      if (!(long > 0.5)) return
      const width = known(style.width, LINE)
      // A short one is all head, and no longer than it says.
      const head = Math.min(long, HEAD + width * 1.5)
      const [ux, uy] = [(bx - ax) / long, (by - ay) / long]
      const [nx, ny] = [bx - ux * head, by - uy * head]
      ctx.beginPath()
      ctx.moveTo(ax, ay)
      ctx.lineTo(nx + ux * head * 0.3, ny + uy * head * 0.3)
      ctx.lineCap = 'round'
      finish({ ...style, width, fill: false }, true)
      ctx.globalAlpha = Math.max(0, Math.min(1, known(style.alpha, 1)))
      ctx.beginPath()
      ctx.moveTo(bx, by)
      ctx.lineTo(nx - uy * head * 0.45, ny + ux * head * 0.45)
      ctx.lineTo(nx + uy * head * 0.45, ny - ux * head * 0.45)
      ctx.closePath()
      ctx.fillStyle = colors.of(style.color ?? 'text')
      ctx.fill()
      ctx.globalAlpha = 1
    },
    text(words, x, y, style = {}) {
      const [px, py] = place(x, y)
      write(String(words), px, py, style)
    },
    label(words, x, y, style = {}) {
      const [px, py] = place(x, y)
      if (Number.isFinite(px + py)) labels.push({ words: String(words), x: px, y: py, style })
    },
    heat(values, o = {}) {
      const [x, y] = [rangeOf(o.x, view.x), rangeOf(o.y, view.y)]
      const { cols, rows, field } = fieldOf(values, o, x, y)
      const signed = o.colors === 'waves'
      const i = heats++
      let range: [number, number]
      if (o.range) range = rangeOf(o.range, [0, 1])
      else {
        const [low, high] = levelOf(field, signed)
        const was = levels[i]
        range = levels[i] = was ? [was[0] + (low - was[0]) * FOLLOWS, was[1] + (high - was[1]) * FOLLOWS] : [low, high]
      }
      if (o.name) scales.set(o.name, { name: o.name, colors: String(o.colors ?? 'heat'), range })
      const sheet = sheetOf(i, cols, rows)
      if (!sheet) return
      const table = tableOf(o.colors)
      const { data } = sheet.picture
      const by = 255 / (range[1] - range[0])
      for (let r = 0; r < rows; r++) for (let c = 0; c < cols; c++) {
        const v = field[r * cols + c]!
        const to = ((rows - 1 - r) * cols + c) * 4
        // What is no number is not there, such as inside a wall.
        if (!Number.isFinite(v)) { data[to + 3] = 0; continue }
        const from = Math.max(0, Math.min(255, Math.round((v - range[0]) * by))) * 4
        data[to] = table[from]!
        data[to + 1] = table[from + 1]!
        data[to + 2] = table[from + 2]!
        data[to + 3] = 255
      }
      sheet.pen.putImageData(sheet.picture, 0, 0)
      const [[l, t], [r, b]] = [place(x[0], y[1]), place(x[1], y[0])]
      ctx.globalAlpha = Math.max(0, Math.min(1, known(o.alpha, 1)))
      ctx.imageSmoothingEnabled = o.smooth !== false
      ctx.imageSmoothingQuality = 'high'
      ctx.drawImage(sheet.canvas, l, t, r - l, b - t)
      ctx.globalAlpha = 1
    },
    at(x, y, angle, scale, draw) {
      const [was, sized] = [turn, size]
      const [a, b, c, d, e, f] = was
      const [cos, sin] = [Math.cos(angle) * scale, Math.sin(angle) * scale]
      turn = [a * cos + c * sin, b * cos + d * sin, c * cos - a * sin, d * cos - b * sin, a * x + c * y + e, b * x + d * y + f]
      size *= Math.abs(scale)
      try { draw() } finally { turn = was; size = sized }
    },
  }
  return {
    pen,
    write,
    /** Before each picture. */
    begin() {
      turn = STRAIGHT
      size = 1
      heats = 0
      labels.length = 0
      lines.clear()
      scales.clear()
    },
    /** The scales are measured anew: at Start again. */
    forget() { levels.length = order.length = 0 },
    legend: () => ({ lines: [...lines.values()].sort((a, b) => order.indexOf(a.name) - order.indexOf(b.name)), scales: [...scales.values()] }),
    /** The words beside their places, once all of them are known and the legend has its own. */
    putLabels(taken: LabSpot[]) {
      const { left, top, width, height } = view.box
      const within = { x: left + 2, y: top + 2, width: width - 4, height: height - 4 }
      for (const { words, x, y, style } of labels) {
        if (x < left || x > left + width || y < top || y > top + height) continue
        ctx.font = fontOf(style)
        const tall = Math.max(LEAST_WORDS, known(style.size, WORDS)) + 4
        const spot = spotFor({ x, y }, { width: ctx.measureText(words).width, height: tall }, taken, within)
        taken.push(spot)
        const [cx, cy] = [spot.x + spot.width / 2, spot.y + spot.height / 2]
        if (spot.far) {
          ctx.beginPath()
          ctx.moveTo(x, y)
          ctx.lineTo(Math.max(spot.x, Math.min(spot.x + spot.width, x)), Math.max(spot.y, Math.min(spot.y + spot.height, y)))
          ctx.strokeStyle = colors.of('muted')
          ctx.lineWidth = 1
          ctx.stroke()
        }
        // A thin rim in the colour of the ground: read over a line or a field too.
        ctx.textAlign = 'center'
        ctx.textBaseline = 'middle'
        ctx.lineJoin = 'round'
        ctx.lineWidth = 3
        ctx.strokeStyle = colors.of('panel')
        ctx.strokeText(words, cx, cy)
        ctx.fillStyle = colors.of(style.color ?? 'text')
        ctx.fillText(words, cx, cy)
      }
    },
  }
}
