import { AxesHelper, type Box3, BufferGeometry, GridHelper, Line, LineBasicMaterial, type Mesh, MOUSE, type Object3D, TOUCH, Vector2, Vector3 } from 'three'
import { edgesOf, flatten, hit, insides, sectionPlane, seeThrough, sizeOf } from './inspect'
import type { LabAxis, LabStage } from '../types/lab'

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
const ICONS = {
  tools: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  close: 'M6 6l12 12M18 6L6 18',
  closer: 'M12 5v14M5 12h14',
  farther: 'M5 12h14',
  pan: 'M12 3v18M3 12h18M9 6l3-3 3 3M9 18l3 3 3-3M6 9l-3 3 3 3M18 9l3 3-3 3',
  reset: 'M4 11l8-7 8 7M6 10v10h12V10',
  views: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 12l8-4.5M12 12v9M12 12L4 7.5',
  inspect: 'M3 16L16 3l5 5L8 21zM7 12l2 2M11 8l2 2',
} as const
const SVG = 'http://www.w3.org/2000/svg'
const PLAIN = 'box-sizing:border-box;flex:1 1 0;width:auto;min-width:0;height:44px;min-height:0;margin:0;padding:0;border:0;border-radius:4px;font-size:12px;line-height:1;white-space:nowrap;display:flex;align-items:center;justify-content:center'
const WIDE = 'min(350px,calc(100% - 16px))'

const colour = (b: HTMLElement, on: boolean) => {
  b.style.background = on ? 'var(--accent)' : 'transparent'
  b.style.color = on ? 'var(--on-accent)' : 'var(--text)'
}
const button = (name: string, title: string) => {
  const b = document.createElement('button')
  b.type = 'button'
  b.title = title
  b.style.cssText = PLAIN
  b.textContent = name
  colour(b, false)
  return b
}
const draw = (b: HTMLElement, icon: keyof typeof ICONS) => {
  const svg = document.createElementNS(SVG, 'svg')
  for (const [k, v] of Object.entries({ viewBox: '0 0 24 24', width: '20', height: '20', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' })) svg.setAttribute(k, v)
  const path = document.createElementNS(SVG, 'path')
  path.setAttribute('d', ICONS[icon])
  svg.append(path)
  b.replaceChildren(svg)
}
const iconButton = (icon: keyof typeof ICONS, name: string, title = name) => {
  const b = button('', title)
  b.setAttribute('aria-label', name)
  draw(b, icon)
  return b
}
const box = (css: string, className = '') => {
  const e = document.createElement('div')
  e.style.cssText = css
  e.className = className
  return e
}
const row = (name: string) => {
  const e = box('display:none;align-items:center;gap:2px')
  e.setAttribute('role', 'group')
  e.setAttribute('aria-label', name)
  return e
}
const show = (e: HTMLElement, on: boolean, as = 'flex') => { e.style.display = on ? as : 'none' }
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
  /** Draws with few, flat faces or as it was made; not there where the page fixed its look. */
  lower?: (on: boolean) => void
}

/** Puts the tools over the canvas, and gives back what is to be done before each picture is drawn. */
export function addViewTools(host: HTMLElement, stage: LabStage, { size, reset, look, wake, take, aim, lower }: Doing): () => void {
  const { scene, camera, controls, renderer } = stage
  const said = box('position:absolute;left:8px;bottom:8px;max-width:calc(100% - 16px);box-sizing:border-box;display:none;padding:4px 8px;font-size:12px;pointer-events:none', 'card')
  said.setAttribute('role', 'status')
  const tell = (words: string) => { said.textContent = words; show(said, !!words, 'block') }

  const all = box('position:absolute;right:8px;top:8px;box-sizing:border-box;max-height:calc(100% - 16px);overflow:auto;padding:0;background:color-mix(in srgb, var(--panel) 90%, transparent)', 'card')
  all.dataset.labOwn = ''
  all.setAttribute('role', 'group')
  all.setAttribute('aria-label', 'View tools')
  const bar = box('display:flex;gap:2px')
  const icons = box('display:none;flex:6 1 0;min-width:0;gap:2px')
  const open = iconButton('tools', 'View tools', 'Zoom, pan, views and measuring')
  open.style.minWidth = '44px'
  open.setAttribute('aria-expanded', 'false')
  bar.append(icons, open)
  all.append(bar)

  const press = (into: HTMLElement, b: HTMLButtonElement, act: () => void) => {
    b.addEventListener('click', () => { act(); wake() })
    into.append(b)
  }
  const toggle = (into: HTMLElement, b: HTMLButtonElement, set: (on: boolean) => void) => {
    let on = false
    b.setAttribute('aria-pressed', 'false')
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

  press(icons, iconButton('closer', 'Zoom in'), () => { take(); aim(); controls.dollyIn(CLOSER) })
  press(icons, iconButton('farther', 'Zoom out'), () => { take(); controls.dollyOut(CLOSER) })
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
  press(icons, iconButton('reset', 'Reset view', 'Back to how it opened'), reset)

  const lists: { list: HTMLElement; by: HTMLButtonElement }[] = []
  /** Opens one list and closes the other; none closes both. */
  const unfold = (which: HTMLElement | null) => {
    for (const { list, by } of lists) {
      show(list, list === which, 'block')
      by.setAttribute('aria-expanded', String(list === which))
      by.style.boxShadow = list === which ? 'inset 0 -2px 0 var(--accent)' : 'none'
    }
  }
  const listOf = (icon: keyof typeof ICONS, name: string, title: string) => {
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

  const { line: from } = listOf('views', 'Views', 'Where to look from')
  for (const [name, title, way] of VIEWS) press(from, button(name, title), () => look(new Vector3(...way)))
  let flat = false
  toggle(from, button('Flat', 'Without perspective, as a plan: what is far away keeps its size'), (on) => {
    flat = on
    // A pointer is not found in a plan by the camera's own place.
    controls.zoomToCursor = !on
    if (!on) camera.updateProjectionMatrix()
  })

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
    canvas.addEventListener('pointerdown', start)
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
