import { AxesHelper, type Box3, BufferGeometry, GridHelper, Line, LineBasicMaterial, type Mesh, MOUSE, type Object3D, TOUCH, Vector2, Vector3 } from 'three'
import { edgesOf, flatten, hit, insides, sectionPlane, seeThrough, sizeOf } from './inspect'
import { quietly } from './ownerMoves'
import { isSmall } from './small'
import { box, button, colour, draw, iconButton, row, show, TAP } from './viewButtons'
import type { LabAxis, LabIcon, LabStage } from '../types/lab'

// The tools on the picture of a stage: what the one who looks at it may do with the view, whatever the experiment itself offers, as in a program for drawing
// solids (inspect.ts does the work). One button in the corner opens one row of icons over the top of the picture, which is in view first on a phone: zoom, pan, back to the start, and two lists,
// of which one is open at a time: where to look from, and what to see and measure. It is the same at every width, and made for a finger. The page's own
// styles for buttons apply, since they stand in the experiment's page, so what matters is set on each.

const LINES = 20
const LINE_COLOUR = '#ff6a3d'
/** A press that moved further than this, in pixels, turned the view and measured nothing. */
const STILL = 4
const CUT_STEPS = 100
/** What one press leaves of the distance to the scene. */
const CLOSER = 0.8
/** Straight down leaves no way up; this hair's breadth beside it does. */
const DOWN = 1e-4
const VIEWS: readonly [string, string, readonly [number, number, number]][] = [
  ['3D', 'From a corner', [1, 0.8, 1]], ['Top', 'From above', [0, 1, DOWN]], ['Front', 'Along z', [0, 0, 1]], ['Side', 'Along x', [1, 0, 0]],
]
const AXES: readonly LabAxis[] = ['x', 'y', 'z']
const FREE = 'Free camera: go below the ground and the water. It passes through everything else either way.'
/** How the view is moved without these tools. */
const HOW = 'Drag to turn, right-drag or two fingers to move, press twice to go there. Click the picture, then the arrow keys or W A S D walk, Q and E go down and up, Shift is faster.'
const WIDE = 'min(350px,calc(100% - 16px))'

/** A length as it is read: three figures are enough. */
export const figure = (n: number) => String(Number(n.toPrecision(3)))

interface Doing {
  /** How large what is shown is, asked when a helper is first wanted. */
  size: () => number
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
  /** Told when the view is without perspective. */
  flat: (on: boolean) => void
  /** Draws with few, flat faces or as it was made; not there where the page fixed its look. */
  lower?: (on: boolean) => void
}

/** Puts the tools over the canvas, and gives back what is to be done before each picture is drawn. */
export function addViewTools(host: HTMLElement, stage: LabStage, { size, reset, look, wake, take, aim, floor, flat: flattened, lower }: Doing): () => void {
  const { scene, camera, controls, renderer } = stage
  const said = box('position:absolute;left:8px;bottom:8px;max-width:calc(100% - 16px);box-sizing:border-box;display:none;padding:4px 8px;font-size:12px;pointer-events:none', 'card')
  said.setAttribute('role', 'status')
  const tell = (words: string) => { said.textContent = words; show(said, !!words, 'block') }

  const all = box('position:absolute;right:8px;top:8px;box-sizing:border-box;max-height:calc(100% - 16px);overflow:auto;padding:0;background:color-mix(in srgb, var(--panel) 90%, transparent)', 'card')
  all.dataset.labOwn = ''
  all.setAttribute('role', 'group')
  all.setAttribute('aria-label', 'View tools')
  const bar = box('display:flex;gap:2px')
  // Nearer, farther and back to the start are always there where the picture is wide enough; on a phone fingers do that, and the picture is small.
  const basics = box(`display:${isSmall() ? 'none' : 'flex'};flex:3 1 0;min-width:0;gap:2px`)
  const icons = box('display:none;flex:3 1 0;min-width:0;gap:2px')
  const open = iconButton('tools', 'View tools', 'Zoom, pan, views and measuring')
  open.style.minWidth = TAP
  open.setAttribute('aria-expanded', 'false')
  bar.append(basics, icons, open)
  all.append(bar)

  const press = (into: HTMLElement, b: HTMLButtonElement, act: () => void) => {
    b.addEventListener('click', () => { act(); wake() })
    into.append(b)
  }
  const toggle = (into: HTMLElement, b: HTMLButtonElement, set: (on: boolean) => void, on = false) => {
    b.setAttribute('aria-pressed', String(on))
    colour(b, on)
    press(into, b, () => {
      on = !on
      b.setAttribute('aria-pressed', String(on))
      colour(b, on)
      set(on)
    })
  }
  /** A switch whose work gives back how it is undone. */
  const undone = (act: () => () => void) => {
    let undo: (() => void) | null = null
    return (on: boolean) => {
      undo?.()
      undo = on ? act() : null
    }
  }
  const added = (o: Object3D) => {
    o.userData.backdrop = true
    scene.add(o)
    return () => {
      o.removeFromParent()
      ;(o as Mesh).geometry?.dispose()
      for (const m of [(o as Mesh).material ?? []].flat()) m.dispose()
    }
  }

  press(basics, iconButton('closer', 'Zoom in'), () => { take(); aim(); controls.dollyIn(CLOSER) })
  press(basics, iconButton('farther', 'Zoom out'), () => { take(); controls.dollyOut(CLOSER) })
  toggle(icons, iconButton('pan', 'Pan', 'Drag to shift the view instead of turning it'), undone(() => {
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
  press(basics, iconButton('reset', 'Reset view', 'Back to how it opened'), reset)
  for (const b of basics.children) (b as HTMLElement).style.minWidth = TAP

  const lists: { list: HTMLElement; by: HTMLButtonElement }[] = []
  /** Opens one list and closes the other; none closes both. */
  const unfold = (which: HTMLElement | null) => {
    for (const { list, by } of lists) {
      show(list, list === which, 'block')
      by.setAttribute('aria-expanded', String(list === which))
      by.style.boxShadow = list === which ? 'inset 0 -2px 0 var(--accent)' : 'none'
    }
  }
  const listOf = (icon: LabIcon, name: string, title: string) => {
    const list = box('display:none;border-top:1px solid var(--line)')
    const line = row(name)
    show(line, true)
    list.append(line)
    const by = iconButton(icon, name, title)
    by.setAttribute('aria-expanded', 'false')
    by.addEventListener('click', () => unfold(list.style.display === 'none' ? list : null))
    icons.append(by)
    lists.push({ list, by })
    all.append(list)
    return { list, line }
  }

  const { list: views, line: from } = listOf('views', 'Views', 'Where to look from')
  for (const [name, title, way] of VIEWS) press(from, button(name, title), () => look(new Vector3(...way)))
  let flat = false
  toggle(from, button('Flat', 'Without perspective, as a plan: what is far away keeps its size'), (on) => {
    flat = on
    flattened(on)
    // A pointer is not found in a plan by the camera's own place.
    controls.zoomToCursor = !on
    if (!on) camera.updateProjectionMatrix()
  })
  // Free is in the list by name, and in the corner as a small icon while the tools are closed: one state, shown by both.
  const frees = [button('Free', FREE), iconButton('free', 'Free camera', FREE)]
  const markFree = () => {
    for (const b of frees) {
      colour(b, floor.free)
      b.setAttribute('aria-pressed', String(floor.free))
    }
  }
  for (const b of frees) b.addEventListener('click', () => { floor.setFree(!floor.free); markFree(); wake() })
  const [named, small] = frees
  from.append(named!)
  small!.style.minWidth = TAP
  bar.insertBefore(small!, open)
  markFree()
  const how = box('padding:6px 10px 8px;font-size:12px;line-height:1.4;color:var(--muted)')
  how.textContent = HOW
  views.append(how)

  const { list: tools, line: see } = listOf('inspect', 'Tools', 'See into it, cut it and measure it')
  toggle(see, button('Edges', 'The edges of the solids'), undone(() => edgesOf(scene)))
  toggle(see, button('X-ray', 'See through the solids'), undone(() => seeThrough(scene)))
  toggle(see, button('Grid', 'A grid on the ground, and the axes: x is red, y (up) is green, z is blue'), undone(() => {
    const off = [added(new GridHelper(size() * 2, LINES)), added(new AxesHelper(size()))]
    return () => { for (const undo of off) undo() }
  }))

  open.addEventListener('click', () => {
    const on = icons.style.display === 'none'
    show(icons, on)
    if (isSmall()) show(basics, on)
    // The open row is full: the list of views has it by name.
    show(small!, !on)
    if (!on) unfold(null)
    all.style.width = on ? WIDE : 'auto'
    draw(open, on ? 'close' : 'tools')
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
    return () => {
      close()
      whole = null
      show(cut, false)
      section()
    }
  }))
  toggle(see, button('Measure', 'The size of all of it, and how far apart two places are'), undone(() => {
    const canvas = renderer.domElement
    let first: Vector3 | null = null
    let line: (() => void) | null = null
    let down = new Vector2()
    const start = (e: PointerEvent) => { down = new Vector2(e.clientX, e.clientY) }
    const end = (e: PointerEvent) => {
      if (down.distanceTo(new Vector2(e.clientX, e.clientY)) > STILL) return
      const r = canvas.getBoundingClientRect()
      const place = hit(scene, camera, ((e.clientX - r.left) / r.width) * 2 - 1, 1 - ((e.clientY - r.top) / r.height) * 2)
      if (!place) return
      if (!first) {
        line?.()
        line = null
        first = place
        return tell('Now press the second place')
      }
      tell(`${figure(first.distanceTo(place))} apart`)
      line = added(Object.assign(new Line(new BufferGeometry().setFromPoints([first, place]), new LineBasicMaterial({ color: LINE_COLOUR, depthTest: false })), { renderOrder: 9 }))
      first = null
      wake()
    }
    quietly(() => canvas.addEventListener('pointerdown', start))
    canvas.addEventListener('pointerup', end)
    const whole = sizeOf(scene)?.getSize(new Vector3())
    tell(`${whole ? `${figure(whole.x)} wide × ${figure(whole.y)} high × ${figure(whole.z)} deep. ` : ''}Press two places to measure`)
    return () => {
      canvas.removeEventListener('pointerdown', start)
      canvas.removeEventListener('pointerup', end)
      line?.()
      tell('')
    }
  }))
  tools.append(cut)
  if (lower) {
    const detail = row('Detail')
    show(detail, true)
    const both = ([['Normal', 'As it was made', false], ['Low poly', 'Few, flat faces and plain colours', true]] as const).map(([name, title, on]) => {
      const b = button(name, title)
      press(detail, b, () => { lower(on); mark(on) })
      return { b, on }
    })
    const mark = (now: boolean) => { for (const { b, on } of both) { colour(b, on === now); b.setAttribute('aria-pressed', String(on === now)) } }
    mark(false)
    tools.append(detail)
  }
  host.append(said, all)
  return () => { if (flat) flatten(camera, camera.position.distanceTo(controls.target)) }
}
