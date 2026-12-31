import { Plane, Raycaster, type Vector2, Vector3 } from 'three'
import { quietly } from '../camera/ownerMoves'
import type { LabFrameClock, LabSceneShares, LabStage, LabTouch } from '../../types/lab'
import type { LabThing } from '../../types/lab/physics'

// A thing of fx.world taken hold of with a finger or the mouse, carried about and let go or thrown. It is drawn along by its speed and not put anywhere, so that
// it knocks over what it meets, hangs on its rope and is stopped by a wall, as all else of that world is. A press beside every loose thing still turns the view.

/** How fast it comes after the hand: so much of the way to it a second, and for what weighs so many kilograms half as much. */
const [COMES, HEAVY] = [14, 400]
/** It goes no faster than so many metres a second, in the hand or thrown. */
const FASTEST = 22
/** What it keeps of its turning, a second. */
const TURNS_ON = 0.02

interface Held { id: number; thing: LabThing; by: Vector3; plane: Plane; hand: Vector3 }
interface Doing {
  /** What is at a place of the picture. */
  find: (at: Vector2) => LabTouch | null
  /** A place of the window as a place of the picture, -1 to 1 each way. */
  placeOf: (x: number, y: number) => Vector2
  /** Lets time go on: nothing is carried in a picture that stands still. */
  goOn: () => void
}

/** How fast a thing is to go to be in the hand soon, in the scene's units; `off` is how far from it it still is. */
export function speedTo(off: Vector3, kilos: number, metre: number, dt: number, out = new Vector3()): Vector3 {
  // Never past it within one step, however long that is.
  const share = Math.min(COMES / (1 + Math.max(0, kilos) / HEAVY), 1 / Math.max(dt, 1e-3))
  return out.copy(off).multiplyScalar(share).clampLength(0, FASTEST * metre)
}

/** Lets loose things be taken hold of, until what it gives back is called. */
export function grabbing(stage: LabStage, canvas: HTMLElement, { find, placeOf, goOn }: Doing, clock = (globalThis as { labClock?: LabFrameClock }).labClock): () => void {
  const { camera, controls } = stage
  const shares = stage.scene.userData as LabSceneShares
  const ray = new Raycaster()
  const [ahead, off] = [new Vector3(), new Vector3()]
  let held: Held | null = null
  let stepping = false
  let over = false

  const letGo = () => {
    if (!held) return
    held = null
    controls.enabled = true
    canvas.style.cursor = ''
  }
  const reach = (e: PointerEvent, one: Held) => {
    ray.setFromCamera(placeOf(e.clientX, e.clientY), camera)
    const at = ray.ray.intersectPlane(one.plane, off)
    if (at) one.hand.copy(at)
  }
  function carry(dt: number) {
    if (!held) return
    const { thing, by, hand } = held
    // Broken in the hand, or held fast by the page since.
    if (thing.broken || thing.fixed) return letGo()
    const metre = shares.metre ?? shares.land?.metre ?? 1
    thing.speed = speedTo(off.copy(hand).sub(by).sub(thing.position), thing.weight, metre, dt, off)
    thing.spin = thing.spin.multiplyScalar(TURNS_ON ** dt)
  }
  const down = (e: PointerEvent) => {
    // A second finger is for the view: it lets go of the thing.
    if (held) return letGo()
    if (e.button || !shares.world || !controls.enabled) return
    const hit = find(placeOf(e.clientX, e.clientY))
    const thing = hit?.on === 'thing' ? hit.thing! : null
    if (!thing || thing.fixed || thing.broken) return
    held = { id: e.pointerId, thing, by: hit!.at.clone().sub(thing.position), plane: new Plane().setFromNormalAndCoplanarPoint(camera.getWorldDirection(ahead), hit!.at), hand: hit!.at.clone() }
    // The same press is not to turn the view.
    controls.enabled = false
    canvas.style.cursor = 'grabbing'
    canvas.setPointerCapture?.(e.pointerId)
    if (!stepping) stage.onFrame((dt) => { if (!over) carry(dt) })
    stepping = true
    goOn()
  }
  const move = (e: PointerEvent) => { if (held?.id === e.pointerId) reach(e, held) }
  const up = (e: PointerEvent) => { if (held?.id === e.pointerId) letGo() }
  clock?.beforeRestart(letGo)
  const heard: [string, (e: PointerEvent) => void][] = [['pointerdown', down], ['pointermove', move], ['pointerup', up], ['pointercancel', up]]
  quietly(() => { for (const [name, on] of heard) canvas.addEventListener(name, on as EventListener, true) })
  return () => {
    over = true
    letGo()
    for (const [name, on] of heard) canvas.removeEventListener(name, on as EventListener, true)
  }
}
