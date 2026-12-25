import { AxesHelper, Box3, Box3Helper, BufferGeometry, GridHelper, Line, LineBasicMaterial, type Material, type Mesh, type Object3D, Vector2, Vector3 } from 'three'
import { edgesOf, flatten, hit, insides, sectionPlane, seeThrough, sizeOf } from './inspect'
import type { LabAxis, LabStage } from '../types/lab'

// The switches on the picture of a stage: what the one who looks at it may turn on and off, whatever the experiment itself offers, as in a program for drawing
// solids: where to look from, what is drawn, a cut through the middle and sizes (inspect.ts does the work). They are folded away behind one button. The page's
// own styles for buttons apply, since they stand in the experiment's page.

const LINES = 20
const SWITCHES = 'View'
const LINE_COLOUR = '#ff6a3d'
/** A press that moved further than this, in pixels, turned the view and measured nothing. */
const STILL = 4
const CUT_STEPS = 100
/** A picture narrower than this, in pixels, has its switches along the bottom, a line for each group, so that they do not cover what they change. */
const NARROW = 480
const ASIDE = 'top:46px;right:8px;max-width:min(330px,calc(100% - 16px));max-height:calc(100% - 54px)'
const BELOW = 'left:8px;right:8px;bottom:8px;max-height:60%'
/** Straight down leaves no way up; this hair's breadth beside it does. */
const DOWN = 1e-4
const VIEWS: readonly [string, string, readonly [number, number, number]][] = [
  ['3D', 'From a corner', [1, 0.8, 1]], ['Top', 'From above', [0, 1, DOWN]], ['Front', 'Along z', [0, 0, 1]], ['Side', 'Along x', [1, 0, 0]],
]
const AXES: readonly LabAxis[] = ['x', 'y', 'z']

const button = (text: string, title: string) => {
  const b = document.createElement('button')
  b.type = 'button'
  b.textContent = text
  b.title = title
  b.style.cssText = 'min-height:30px;padding:3px 9px;font-size:12px;flex:none'
  return b
}
const box = (css: string, className = '') => {
  const e = document.createElement('div')
  e.style.cssText = css
  e.className = className
  return e
}
const show = (e: HTMLElement, on: boolean, as = '') => { e.style.display = on ? as : 'none' }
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
}

/** Puts the switches over the canvas, and gives back what is to be done before each picture is drawn. */
export function addViewSwitches(host: HTMLElement, stage: LabStage, { size, reset, look, wake }: Doing): () => void {
  const { scene, camera, controls, renderer } = stage
  const list = box('display:none', 'card')
  list.dataset.labOwn = ''
  list.setAttribute('role', 'group')
  list.setAttribute('aria-label', 'View')
  const groups: { line: HTMLElement; title: HTMLElement }[] = []
  const lay = () => {
    const narrow = host.clientWidth < NARROW
    list.style.cssText = `position:absolute;box-sizing:border-box;overflow:auto;padding:8px;opacity:0.95;${narrow ? BELOW : ASIDE}`
    for (const { line, title } of groups) {
      show(title, !narrow)
      line.style.flexWrap = narrow ? 'nowrap' : 'wrap'
      line.style.overflowX = narrow ? 'auto' : ''
    }
  }
  const open = button(SWITCHES, 'Show or hide the view switches')
  open.dataset.labOwn = ''
  open.style.cssText += ';position:absolute;top:8px;right:8px'
  open.setAttribute('aria-expanded', 'false')
  open.addEventListener('click', () => {
    const on = list.style.display === 'none'
    if (on) lay()
    else show(list, false)
    open.setAttribute('aria-expanded', String(on))
  })
  const said = box('position:absolute;left:8px;top:8px;display:none;padding:4px 8px;font-size:12px;pointer-events:none', 'card')
  said.setAttribute('role', 'status')
  const tell = (words: string) => { said.textContent = words; show(said, !!words) }

  const group = (name: string) => {
    const line = box('gap:4px;margin-bottom:6px', 'row')
    const title = box('width:100%;font-size:11px', 'muted')
    title.textContent = name
    line.setAttribute('role', 'group')
    line.setAttribute('aria-label', name)
    line.append(title)
    list.append(line)
    groups.push({ line, title })
    return line
  }
  const press = (into: HTMLElement, text: string, title: string, act: () => void) => {
    const b = button(text, title)
    b.addEventListener('click', () => { act(); wake() })
    into.append(b)
  }
  const toggle = (into: HTMLElement, text: string, title: string, on: boolean, set: (on: boolean) => void) => {
    const b = button(text, title)
    const mark = () => {
      b.setAttribute('aria-pressed', String(on))
      b.className = on ? 'primary' : ''
    }
    mark()
    b.addEventListener('click', () => {
      on = !on
      mark()
      set(on)
      wake()
    })
    into.append(b)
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

  const from = group('Look from')
  for (const [name, title, way] of VIEWS) press(from, name, title, () => look(new Vector3(...way)))
  press(from, 'Reset view', 'Back to how it opened', reset)
  let flat = false
  toggle(from, 'Flat', 'Without perspective, as a plan: what is far away keeps its size', false, (on) => {
    flat = on
    if (!on) camera.updateProjectionMatrix()
  })
  toggle(from, 'Move', 'Drag to turn, scroll to zoom, right drag to shift', true, (on) => { controls.enabled = on })

  const draw = group('Show')
  toggle(draw, 'Axes', 'x is red, y (up) is green, z is blue', false, undone(() => added(new AxesHelper(size()))))
  toggle(draw, 'Grid', 'A grid on the ground, y = 0', false, undone(() => added(new GridHelper(size() * 2, LINES))))
  toggle(draw, 'Edges', 'The edges of the solids', false, undone(() => edgesOf(scene)))
  toggle(draw, 'Wireframe', 'How the shapes are built', false, undone(() => {
    const plain = new Set<Material & { wireframe: boolean }>()
    scene.traverse((o) => {
      if (o.userData.backdrop) return
      for (const m of [(o as Mesh).material ?? []].flat() as (Material & { wireframe: boolean })[]) if (m.wireframe === false) plain.add(m)
    })
    for (const m of plain) m.wireframe = true
    return () => { for (const m of plain) m.wireframe = false }
  }))
  toggle(draw, 'X-ray', 'See through the solids', false, undone(() => seeThrough(scene)))
  const { sun } = stage
  if (sun) toggle(draw, 'Shadows', 'Shadows of the main light', true, (on) => { sun.castShadow = on })

  const measure = group('Cut and measure')
  const cut = box('display:none;gap:4px;width:100%;flex-wrap:nowrap', 'row')
  const slide = document.createElement('input')
  Object.assign(slide, { type: 'range', min: '0', max: String(CUT_STEPS), value: String(CUT_STEPS / 2) })
  slide.setAttribute('aria-label', 'Where to cut')
  let axis: LabAxis = 'x'
  let whole: Box3 | null = null
  const section = () => {
    renderer.clippingPlanes = whole ? [sectionPlane(whole, axis, Number(slide.value) / CUT_STEPS)] : []
    for (const [i, b] of ways.entries()) {
      b.className = AXES[i] === axis ? 'primary' : ''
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
  toggle(measure, 'Section', 'Cut the scene open', false, undone(() => {
    const close = insides(scene)
    whole = sizeOf(scene)
    show(cut, true, 'flex')
    section()
    return () => {
      close()
      whole = null
      show(cut, false)
      section()
    }
  }))
  toggle(measure, 'Size', 'The size of all of it, in the units of the scene', false, undone(() => {
    const all = sizeOf(scene)
    if (!all) return () => {}
    const { x, y, z } = all.getSize(new Vector3())
    tell(`${figure(x)} wide × ${figure(y)} high × ${figure(z)} deep`)
    const off = added(new Box3Helper(all, LINE_COLOUR))
    return () => { off(); tell('') }
  }))
  toggle(measure, 'Measure', 'Press two places to read how far apart they are', false, undone(() => {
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
    tell('Press the first place')
    return () => {
      canvas.removeEventListener('pointerdown', start)
      canvas.removeEventListener('pointerup', end)
      line?.()
      tell('')
    }
  }))
  list.append(cut)
  host.append(said, open, list)
  return () => { if (flat) flatten(camera, camera.position.distanceTo(controls.target)) }
}
