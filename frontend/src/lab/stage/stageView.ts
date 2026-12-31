import { type Box3, BufferGeometry, Line, LineBasicMaterial, MOUSE, TOUCH, type Vector2, Vector3 } from 'three'
import { hit, insides, sectionPlane, seeThrough, sizeOf, wireframe } from '../looks/inspect'
import { isSmall } from '../small'
import { onTap } from '../touch/tap'
import { grabbing } from '../touch/grab'
import { box, button, colour, draw, iconButton, labelled, row, show, TAP } from './viewButtons'
import type { LabAxis, LabFrameClock, LabStage, LabTouching, LabTouchKind, LabUndo } from '../../types/lab'

// The tools on the picture of a stage: what the one who looks at it may do with the view, whatever the experiment itself offers, as in a program for drawing
// solids (inspect.ts does the work). Closed, they are one button in the corner, so the picture is left alone. Open, they stand in four kinds, one at a time:
// how to move, where to look from, what a tap does, and what to see into and measure. It is the same at every width, and made for a finger. The page's own styles for buttons
// apply, since they stand in the experiment's page, so what matters is set on each.

const LINE_COLOUR = '#ff6a3d'
const CUT_STEPS = 100
/** What one press leaves of the distance to the scene. */
const CLOSER = 0.8
/** Straight down leaves no way up; this hair's breadth beside it does. */
const DOWN = 1e-4
const VIEWS: readonly [string, string, readonly [number, number, number]][] = [
  ['3D', 'From a corner', [1, 0.8, 1]], ['Top', 'From above', [0, 1, DOWN]], ['Front', 'Along z', [0, 0, 1]], ['Side', 'Along x', [1, 0, 0]],
]
const AXES: readonly LabAxis[] = ['x', 'y', 'z']
/** What a tap may do, and what is asked for then. */
const TOUCHES: readonly [LabTouchKind, string, string][] = [['push', 'Push', 'Tap something to push it'], ['break', 'Break', 'Tap something to break it'], ['burn', 'Burn', 'Tap something to set it alight']]
const GRAB = 'Drag a loose thing to carry it, and let go to throw it'
const HOLD = 'Hold the view: what happens in the scene leaves it where you put it'
const FREE = 'Free camera: go below the ground and the water. It passes through everything else either way.'
/** How the view is moved without these tools. */
const HOW = 'Drag to turn, right-drag or two fingers to move, press twice to go there. Click the picture, then the arrow keys or W A S D walk, Q and E go down and up, Shift is faster.'
const WIDE = 'min(350px,calc(100% - 16px))'

/** A length as it is read: three figures are enough. */
export const figure = (n: number) => String(Number(n.toPrecision(3)))

interface Doing {
  /** Puts the view back as the picture opened. */
  reset: () => void
  /** Looks at the whole scene from a direction. */
  look: (from: Vector3) => void
  wake: () => void
  /** The owner moves the view with a tool: what the page does with the camera gives way. */
  take: () => void
  /** Makes the next step of a zoom go to what is in the middle of the picture. */
  aim: () => void
  /** What holds the camera over the ground and the water, until it is set free. */
  floor: { free: boolean; setFree(on: boolean): void }
  /** Keeps every flight, shake and move of the page off the view, or lets them again. */
  hold: (on: boolean) => void
  /** Says how fast the stage draws, until what it gives back is called. */
  speed: (to: (words: string) => void) => () => void
  /** What is under a tap, and what the tools do to it. */
  touch: LabTouching
  /** A place of the window as a place of the picture, -1 to 1 each way. */
  placeOf: (x: number, y: number) => Vector2
  /** A tool takes the taps on the picture, and the page gets none. */
  taps: (on: boolean) => void
  /** Things can be carried from the start. */
  grab: boolean
  /** Draws with few, flat faces or as it was made; not there where the page fixed its look. */
  lower?: (on: boolean) => void
}

/** Puts the tools over the canvas. Gives back what puts the switches that are on upon what the page has added since. */
export function addViewTools(host: HTMLElement, stage: LabStage, { reset, look, wake, take, aim, floor, hold, speed, touch, placeOf, taps, grab, lower }: Doing): () => void {
  const { scene, camera, controls, renderer } = stage
  const said = box('position:absolute;left:8px;bottom:8px;max-width:calc(100% - 16px);box-sizing:border-box;display:none;padding:4px 8px;font-size:12px;pointer-events:none', 'card')
  said.setAttribute('role', 'status')
  const tell = (words: string) => { said.textContent = words; show(said, !!words, 'block') }

  const all = box('position:absolute;right:8px;top:8px;box-sizing:border-box;max-height:calc(100% - 16px);overflow:auto;padding:0;background:color-mix(in srgb, var(--panel) 90%, transparent)', 'card')
  all.dataset.labOwn = ''
  all.setAttribute('role', 'group')
  all.setAttribute('aria-label', 'View tools')
  const bar = box('display:flex;justify-content:flex-end;gap:2px')
  const kinds = box('display:none;flex:1 1 0;min-width:0;gap:2px')
  const open = iconButton('tools', 'View tools', 'Zoom, views, touching and measuring')
  open.style.flex = '0 0 ' + TAP
  // Said as a width too: a browser that sizes the box by what is in it, not by the flex basis, made it as narrow as the icon and cut the button (Safari).
  open.style.width = open.style.minWidth = TAP
  open.setAttribute('aria-expanded', 'false')
  open.style.position = 'relative'
  const mark = box('position:absolute;right:6px;top:6px;width:8px;height:8px;border-radius:50%;background:var(--accent);display:none;pointer-events:none')
  mark.dataset.labMark = ''
  open.append(mark)
  /** The switches that are not as they were when the picture opened: the closed button says so. */
  const changed = new Set<HTMLElement>()
  const say = (b: HTMLElement, differs: boolean) => {
    if (differs) changed.add(b)
    else changed.delete(b)
    show(mark, changed.size > 0, 'block')
    const names = [...changed].map((one) => one.getAttribute('aria-label') ?? one.textContent).join(', ')
    open.title = names ? `On: ${names}` : 'Zoom, views, touching and measuring'
    if (names) open.setAttribute('aria-description', `On: ${names}`)
    else open.removeAttribute('aria-description')
  }
  bar.append(kinds, open)
  const sheets = box('display:none;border-top:1px solid var(--line)')
  all.append(bar, sheets)

  const press = (into: HTMLElement, b: HTMLButtonElement, act: () => void) => {
    b.addEventListener('click', () => { act(); wake() })
    into.append(b)
  }
  const toggle = (into: HTMLElement, b: HTMLButtonElement, set: (on: boolean) => void, on = false) => {
    const first = on
    b.setAttribute('aria-pressed', String(on))
    colour(b, on)
    press(into, b, () => {
      on = !on
      b.setAttribute('aria-pressed', String(on))
      colour(b, on)
      set(on)
      say(b, on !== first)
    })
  }
  /** A switch whose work gives back how it is undone. */
  const on = new Set<Partial<LabUndo>>()
  const undone = (act: () => (() => void) & { more?: () => void }) => {
    let undo: ReturnType<typeof act> | null = null
    return (wanted: boolean) => {
      if (undo) { undo(); on.delete(undo) }
      undo = wanted ? act() : null
      if (undo) on.add(undo)
    }
  }

  /** The switches that take the taps on the picture: one at a time. */
  const takers: HTMLButtonElement[] = []
  const taker = (into: HTMLElement, b: HTMLButtonElement, act: () => () => void, { on: first = false, tapped = true } = {}) => {
    takers.push(b)
    const run = undone(act)
    toggle(into, b, (wanted) => {
      if (wanted) for (const other of takers) if (other !== b && other.getAttribute('aria-pressed') === 'true') other.click()
      run(wanted)
      if (tapped) taps(wanted)
    }, first)
    if (first) run(true)
  }
  const canvas = renderer.domElement

  const tabs: { sheet: HTMLElement; tab: HTMLButtonElement }[] = []
  /** Shows one kind of tools and hides the others. */
  const unfold = (which: HTMLElement) => {
    for (const { sheet, tab } of tabs) {
      show(sheet, sheet === which, 'block')
      tab.setAttribute('aria-expanded', String(sheet === which))
      tab.style.boxShadow = sheet === which ? 'inset 0 -2px 0 var(--accent)' : 'none'
    }
  }
  const kind = (name: string, title: string) => {
    const sheet = box('display:none')
    const line = row(name)
    show(line, true)
    sheet.append(line)
    const tab = button(name, title)
    tab.addEventListener('click', () => unfold(sheet))
    kinds.append(tab)
    tabs.push({ sheet, tab })
    sheets.append(sheet)
    return { sheet, line }
  }

  const { sheet: moving, line: move } = kind('Move', 'Zoom, shift and go about')
  press(move, labelled('closer', 'Zoom in', 'Zoom in'), () => { take(); aim(); controls.dollyIn(CLOSER) })
  press(move, labelled('farther', 'Zoom out', 'Zoom out'), () => { take(); controls.dollyOut(CLOSER) })
  toggle(move, labelled('pan', 'Pan', 'Pan', 'Drag to shift the view instead of turning it'), undone(() => {
    const were = { finger: controls.touches.ONE, mouse: controls.mouseButtons.LEFT, may: controls.enablePan }
    controls.touches.ONE = TOUCH.PAN
    controls.mouseButtons.LEFT = MOUSE.PAN
    controls.enablePan = true
    return () => {
      controls.touches.ONE = were.finger
      controls.mouseButtons.LEFT = were.mouse
      controls.enablePan = were.may
    }
  }))
  press(move, labelled('reset', 'Reset view', 'Reset', 'Back to how it opened'), reset)
  toggle(move, labelled('free', 'Free camera', 'Free', FREE), (on) => floor.setFree(on), floor.free)
  toggle(move, labelled('hold', 'Hold the view', 'Hold', HOLD), (on) => hold(on))
  const how = box('padding:6px 10px 8px;font-size:12px;line-height:1.4;color:var(--muted)')
  how.textContent = HOW
  // A phone has neither the keys nor the mouse they speak of, and its picture is small.
  if (!isSmall()) moving.append(how)

  const { line: from } = kind('Views', 'Where to look from')
  for (const [name, title, way] of VIEWS) press(from, button(name, title), () => look(new Vector3(...way)))
  if (lower) toggle(from, button('Low poly', 'Few, flat faces and plain colours'), lower)

  const { line: feel } = kind('Touch', 'Tap the scene and see what it does')
  /** A picture that stands still would show nothing of what was done: time goes on. */
  const goOn = () => {
    const clock = (globalThis as { labClock?: LabFrameClock }).labClock
    if (clock) {
      clock.playing = true
      clock.goTo(null)
    }
    wake()
  }
  taker(feel, button('Grab', GRAB), () => {
    const stop = grabbing(stage, canvas, { find: touch.find, placeOf, goOn })
    if (!grab) tell(GRAB)
    return () => {
      stop()
      tell('')
    }
  }, { on: grab, tapped: false })
  for (const [doing, name, asks] of TOUCHES) taker(feel, button(name, asks), () => {
    const stop = onTap(canvas, (x, y) => {
      const { done, words } = touch(doing, placeOf(x, y))
      tell(words)
      if (done) goOn()
    })
    tell(asks)
    return () => {
      stop()
      tell('')
    }
  })

  const { sheet: inspecting, line: see } = kind('Inspect', 'See into it, cut it and measure it')
  toggle(see, button('Wireframe', 'The solids as the wires they are made of'), undone(() => wireframe(scene)))
  toggle(see, button('X-ray', 'See through the solids'), undone(() => seeThrough(scene)))

  open.addEventListener('click', () => {
    const on = kinds.style.display === 'none'
    show(kinds, on)
    show(sheets, on, 'block')
    if (on) unfold(moving)
    all.style.width = on ? WIDE : 'auto'
    draw(open, on ? 'close' : 'tools')
    open.append(mark)
    open.setAttribute('aria-expanded', String(on))
  })

  const cut = row('Section')
  const slide = document.createElement('input')
  Object.assign(slide, { type: 'range', min: '0', max: String(CUT_STEPS), value: String(CUT_STEPS / 2) })
  slide.setAttribute('aria-label', 'Where to cut')
  slide.style.cssText = 'flex:4 1 0;width:auto;min-width:0;height:44px;margin:0 10px'
  let axis: LabAxis = 'x'
  let whole: Box3 | null = null
  const section = () => {
    renderer.clippingPlanes = whole ? [sectionPlane(whole, axis, Number(slide.value) / CUT_STEPS)] : []
    for (const [i, b] of ways.entries()) {
      colour(b, AXES[i] === axis)
      b.setAttribute('aria-pressed', String(AXES[i] === axis))
    }
    wake()
  }
  const ways = AXES.map((name) => {
    const b = button(name.toUpperCase(), `Cut across ${name}`)
    b.addEventListener('click', () => { axis = name; section() })
    return b
  })
  slide.addEventListener('input', section)
  cut.append(...ways, slide)
  toggle(see, button('Section', 'Cut the scene open'), undone(() => {
    const close = insides(scene)
    whole = sizeOf(scene)
    show(cut, true)
    section()
    return Object.assign(() => {
      close()
      whole = null
      show(cut, false)
      section()
    }, { more: close.more })
  }))
  /** A line between two places, over all else, and how it is taken away. */
  const ruled = (a: Vector3, b: Vector3) => {
    const drawn = Object.assign(new Line(new BufferGeometry().setFromPoints([a, b]), new LineBasicMaterial({ color: LINE_COLOUR, depthTest: false })), { renderOrder: 9 })
    drawn.userData.backdrop = true
    scene.add(drawn)
    return () => {
      drawn.removeFromParent()
      drawn.geometry.dispose()
      drawn.material.dispose()
    }
  }
  taker(see, button('Measure', 'The size of all of it, and how far apart two places are'), () => {
    let first: Vector3 | null = null
    let line: (() => void) | null = null
    const stop = onTap(canvas, (x, y) => {
      const at = placeOf(x, y)
      const place = hit(scene, camera, at.x, at.y)
      if (!place) return
      if (!first) {
        line?.()
        line = null
        first = place
        return tell('Now press the second place')
      }
      tell(`${figure(first.distanceTo(place))} apart`)
      line = ruled(first, place)
      first = null
      wake()
    })
    const whole = sizeOf(scene)?.getSize(new Vector3())
    tell(`${whole ? `${figure(whole.x)} wide × ${figure(whole.y)} high × ${figure(whole.z)} deep. ` : ''}Press two places to measure`)
    return () => {
      stop()
      line?.()
      tell('')
    }
  })
  toggle(see, button('Speed', 'Pictures a second, and how sharp they are drawn'), undone(() => {
    const line = box('position:absolute;left:8px;bottom:48px;max-width:calc(100% - 16px);padding:4px 8px;font-size:12px;pointer-events:none', 'card')
    line.setAttribute('role', 'status')
    host.append(line)
    const stop = speed((words) => { line.textContent = words })
    return () => {
      stop()
      line.remove()
    }
  }))
  inspecting.append(cut)
  host.append(said, all)
  return () => { for (const undo of on) undo.more?.() }
}
