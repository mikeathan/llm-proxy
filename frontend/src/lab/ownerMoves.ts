import { type PerspectiveCamera, type Scene, Vector2, Vector3 } from 'three'
import { between } from './flight'
import { depthAt } from './zoom'

// How the owner goes about in a scene beyond turning and zooming it (ADR-0199): keys that walk over the ground, a double press that goes there, a drag that
// takes hold of the ground, and views that are gone to and not jumped to. All of it goes by the real time, so it works in a picture that stands still. What
// a page does itself with keys or presses on its picture stays the page's.

interface Eye {
  scene: Scene
  camera: PerspectiveCamera
  controls: { target: Vector3; enabled: boolean; enablePan: boolean; screenSpacePanning: boolean; minDistance: number }
  canvas: HTMLCanvasElement
}
interface Doing {
  floor: { free: boolean; topAt(x: number, z: number): number | null }
  /** The owner takes hold of the view: a flight of the page gives way. */
  take: () => void
  wake: () => void
  /** Whether the view is without perspective: there a drag along the ground would show nothing. */
  flat: () => boolean
  reset: () => void
  /** Nearer (under 1) or farther off. */
  dolly: (by: number) => void
}

type Way = 'ahead' | 'back' | 'left' | 'right' | 'up' | 'down'
const KEYS = new Map<string, Way>(Object.entries({
  w: 'ahead', a: 'left', s: 'back', d: 'right', e: 'up', q: 'down',
  arrowup: 'ahead', arrowleft: 'left', arrowdown: 'back', arrowright: 'right', pageup: 'up', pagedown: 'down',
} as const))
const CLOSER = new Map([['+', 0.8], ['=', 0.8], ['-', 1.25]])
/** A second of a held key goes so much of the way to what is looked at; with Shift so many times that. */
const SPEED = 0.8
const FAST = 3
const GOES_S = 0.6
/** What a double press leaves of the distance. */
const NEARER = 0.4
/** Looking flatter than this (the way down of the view), a drag along the ground would run off to the horizon. */
const STEEP = 0.35
const EDGE = 1e-6

// What the page itself listens for, noted as it asks. The library's own listeners are put on before it or by way of `quietly`.
const heard = { keys: new WeakSet<EventTarget>(), presses: new WeakSet<EventTarget>() }
let own = 0
let watching = false
/** Puts on listeners of the library's own while a page runs. */
export function quietly(run: () => void) {
  own++
  try { run() } finally { own-- }
}
export function watchListeners() {
  if (watching) return
  watching = true
  const { addEventListener } = EventTarget.prototype
  EventTarget.prototype.addEventListener = function (this: EventTarget | undefined, type: string, ...rest) {
    const at = this ?? globalThis
    if (!own && /^key(?:down|up|press)$/.test(type)) heard.keys.add(at)
    if (!own && /^(?:click|dblclick|mousedown|pointerdown|touchstart)$/.test(type)) heard.presses.add(at)
    return addEventListener.call(at, type, ...(rest as [EventListener]))
  }
}
const pageHears = (at: HTMLElement, what: 'keys' | 'presses') => {
  const handlers = what === 'keys' ? ['onkeydown', 'onkeyup'] : ['onclick', 'ondblclick', 'onpointerdown', 'onmousedown']
  const all: EventTarget[] = what === 'keys' ? [window, document] : []
  for (let el: HTMLElement | null = at; el; el = el.parentElement) all.push(el)
  return all.some((t) => heard[what].has(t) || handlers.some((h) => !!(t as unknown as Record<string, unknown>)[h]))
}

export function ownerMoves({ scene, camera, controls, canvas }: Eye, { floor, take, wake, flat, reset, dolly }: Doing) {
  const held = new Set<Way>()
  let fast = false
  let way: { from: { offset: Vector3; target: Vector3 }; to: { offset: Vector3; target: Vector3 }; age: number } | null = null
  const [ahead, right, move] = [new Vector3(), new Vector3(), new Vector3()]
  const still = () => globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches

  /** Goes to a place that looks at another. */
  function go(place: Vector3, target: Vector3) {
    way = { from: { offset: camera.position.clone().sub(controls.target), target: controls.target.clone() }, to: { offset: place.clone().sub(target), target: target.clone() }, age: 0 }
    if (still()) travel(GOES_S)
    wake()
  }
  function travel(dt: number) {
    if (!way) return
    way.age += dt
    const part = Math.min(1, way.age / GOES_S)
    const t = part * part * (3 - 2 * part)
    controls.target.lerpVectors(way.from.target, way.to.target, t)
    camera.position.copy(t < 1 ? between(way.from.offset, way.to.offset, t) : way.to.offset).add(controls.target)
    camera.lookAt(controls.target)
    if (part >= 1) way = null
  }
  function walk(dt: number) {
    if (!held.size) return
    camera.updateMatrixWorld()
    camera.getWorldDirection(ahead)
    right.setFromMatrixColumn(camera.matrixWorld, 0)
    if (!floor.free) {
      ahead.y = 0
      // Straight down there is no ahead: it is what is up in the picture.
      if (ahead.lengthSq() < EDGE) ahead.setFromMatrixColumn(camera.matrixWorld, 1).setY(0)
      ahead.normalize()
    }
    const go = (way: Way) => (held.has(way) ? 1 : 0)
    move.set(0, 0, 0).addScaledVector(ahead, go('ahead') - go('back')).addScaledVector(right, go('right') - go('left'))
    move.y += go('up') - go('down')
    if (move.lengthSq() < EDGE) return
    move.normalize().multiplyScalar(camera.position.distanceTo(controls.target) * SPEED * (fast ? FAST : 1) * dt)
    const { x, z } = controls.target
    const [before, after] = floor.free ? [null, null] : [floor.topAt(x, z), floor.topAt(x + move.x, z + move.z)]
    if (before !== null && after !== null) move.y += after - before
    controls.target.add(move)
    camera.position.add(move)
  }

  // The picture can be given the keys. What it is called tells a reader of the screen what they do.
  if (!canvas.hasAttribute('tabindex')) canvas.tabIndex = 0
  if (!canvas.hasAttribute('aria-label')) canvas.setAttribute('aria-label', 'The scene. Arrow keys move the view, plus and minus zoom, Home goes back to the start.')
  quietly(() => {
    canvas.addEventListener('keydown', (e) => {
      if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || !controls.enabled || pageHears(canvas, 'keys')) return
      const name = e.key.toLowerCase()
      const goes = KEYS.get(name)
      const zooms = CLOSER.get(name)
      if (!goes && !zooms && name !== 'home') return
      e.preventDefault()
      way = null
      take()
      wake()
      fast = e.shiftKey
      if (goes) held.add(goes)
      else if (zooms) dolly(zooms)
      else reset()
    })
    canvas.addEventListener('keyup', (e) => {
      fast = e.shiftKey
      const goes = KEYS.get(e.key.toLowerCase())
      if (goes) held.delete(goes)
    })
    canvas.addEventListener('blur', () => held.clear())
    canvas.addEventListener('dblclick', (e) => {
      if (e.defaultPrevented || !controls.enabled || flat() || pageHears(canvas, 'presses')) return
      const r = canvas.getBoundingClientRect()
      const at = new Vector2(((e.clientX - r.left) / r.width) * 2 - 1, 1 - ((e.clientY - r.top) / r.height) * 2)
      const depth = depthAt(scene, camera, at)
      if (!depth || depth < controls.minDistance) return
      const ray = new Vector3(at.x, at.y, 0.5).unproject(camera).sub(camera.position).normalize()
      const place = camera.position.clone().addScaledVector(ray, depth / ray.dot(camera.getWorldDirection(new Vector3())))
      take()
      go(camera.position.clone().sub(controls.target).setLength(Math.max(controls.minDistance, depth * NEARER)).add(place), place)
    })
    // A drag that shifts the view takes hold of the ground, as on a map; two fingers, which zoom as well, go on as they did (zoom.ts needs it so).
    canvas.addEventListener('pointerdown', (e) => {
      way = null
      if (e.pointerType === 'touch' && !e.isPrimary) return void (controls.screenSpacePanning = true)
      const down = -camera.getWorldDirection(ahead).y
      controls.screenSpacePanning = floor.free || flat() || down < STEEP || floor.topAt(controls.target.x, controls.target.z) === null
    }, true)
    canvas.addEventListener('wheel', () => { way = null; controls.screenSpacePanning = true }, { capture: true, passive: true })
    for (const name of ['pointerup', 'pointercancel']) window.addEventListener(name, () => { controls.screenSpacePanning = true }, true)
  })
  return {
    get travels() { return !!way },
    /** Whether something still goes, and the picture has to be drawn. */
    get goes() { return !!way || held.size > 0 },
    go,
    stop() { way = null },
    step(dt: number) { travel(dt); walk(dt) },
  }
}
