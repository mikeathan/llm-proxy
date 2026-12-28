import type { LabFrameClock } from '../types/lab'
import type { LabFlatOptions, LabFlatStage, LabPen } from '../types/labFlat'
import { colorsOf } from './flat/colors'
import { drawAxes, drawLegend, MARGIN } from './flat/frame'
import { gripsOn } from './flat/grips'
import { handOn } from './flat/hand'
import { penOf } from './flat/pen'
import { sheetOn } from './flat/sheet'
import { rangeOf, viewOf } from './flat/view'
import { offerPicture } from './picture'
import { hearRoom, pictureHeight } from './room'
import { isSmall } from './small'

// The flat stage of the Lab's frame (ADR-0203): stage2d(element, options). An explanation is mostly flat, and each page wrote its own pixel ratio, resizing,
// axes, legend and labels, hundreds of lines of them. Here a page draws in its own units, and the picture is sharp, in the colours of the theme, and can be zoomed.

const HEIGHT = 460
const FIRST_STEP = 1 / 60
const X = [0, 10] as const
/** Behind words that stand under the axes. */
const BARE = { left: 0, top: 0, right: 0, bottom: 0 }

export function stage2d(host: Element, given: LabFlatOptions = {}, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabFlatStage {
  const options = given ?? {}
  const own = Number(options.height) || HEIGHT
  const colors = colorsOf()
  const x = rangeOf(options.x, X)
  const half = ((x[1] - x[0]) * 0.55) / 2
  // Without a y of its own the picture is about as wide as it is said to be, round 0.
  const flat = viewOf({ x, y: rangeOf(options.y, [-half, half]) }, !!options.stretch)
  const { view } = flat
  const axes = !!options.axes
  const names = typeof options.axes === 'object' && options.axes ? options.axes : {}
  const paints: ((pen: LabPen) => void)[] = []
  const steps: ((dt: number, time: number) => void)[] = []
  const presses: ((x: number, y: number) => void)[] = []
  let time = 0
  let opened = false

  const sheet = sheetOn(host, own, clock, paint)
  const { canvas, ctx, box } = sheet
  canvas.tabIndex = 0
  canvas.setAttribute('role', 'img')
  canvas.setAttribute('aria-label', options.title ? String(options.title) : 'Picture')
  const drawn = penOf(ctx, view, colors)
  const grips = gripsOn(box, view, colors.of, () => { clock?.look(true); sheet.wake() })
  const tools = options.move === false ? () => {} : handOn(box, canvas, flat, {
    small: isSmall(), changed: () => { sheet.wake() },
    pressed: (px, py) => { const at = view.at(px, py); for (const run of presses) run(...at); clock?.look(true); sheet.wake() },
  })
  if (options.move === false) canvas.addEventListener('click', (e) => { const r = canvas.getBoundingClientRect(); const at = view.at(e.clientX - r.left, e.clientY - r.top); for (const run of presses) run(...at); clock?.look(true) })

  function paint(width: number, height: number) {
    // Many pages put their things in place only as they move them.
    if (!opened) { opened = true; pass(FIRST_STEP) }
    const m = axes ? { left: MARGIN.left, right: MARGIN.right, top: MARGIN.top + (names.y ? MARGIN.named : 0), bottom: MARGIN.bottom + (names.x ? MARGIN.named : 0) } : BARE
    flat.place(m.left, m.top, width - m.left - m.right, height - m.top - m.bottom)
    colors.forget()
    if (options.background) {
      ctx.fillStyle = colors.of(options.background)
      ctx.fillRect(view.box.left, view.box.top, view.box.width, view.box.height)
    }
    drawn.begin()
    drawAxes(ctx, view, colors, { grid: options.grid ?? axes, axes, names })
    ctx.save()
    ctx.beginPath()
    ctx.rect(view.box.left, view.box.top, view.box.width, view.box.height)
    ctx.clip()
    try { for (const run of paints) run(drawn.pen) } catch (e) { globalThis.reportError(e) }
    grips.put()
    drawn.putLabels([...drawLegend(ctx, view, colors, drawn.legend()), ...grips.spots()])
    ctx.restore()
    tools()
  }
  function pass(dt: number) {
    if (stage.paused) return
    time += dt
    for (const step of steps) try { step(dt, time) } catch (e) { globalThis.reportError(e) }
    sheet.wake()
  }
  const stage: LabFlatStage = {
    canvas, view, paused: false,
    onFrame(step) {
      steps.push(step)
      if (steps.length === 1) clock?.onStep((dt) => { if (opened) pass(dt) })
    },
    onRestart: (run) => clock?.onRestart(run),
    draw(run) { paints.push(run); sheet.wake() },
    drag: grips.add,
    onPress: (run) => { presses.push(run) },
    show(nx, ny) { flat.show(nx, ny); sheet.wake() },
    color: colors.of,
  }
  clock?.afterRestart(() => {
    time = 0
    drawn.forget()
    pass(FIRST_STEP)
  })
  offerPicture(canvas, () => {
    sheet.paint()
    return true
  })
  hearRoom((room, most, grow) => sheet.tall(pictureHeight(own, room, document.body.getBoundingClientRect().height - canvas.clientHeight, most, grow)))
  return stage
}
