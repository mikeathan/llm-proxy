import { MathUtils, Object3D, type PerspectiveCamera, Vector3 } from 'three'
import type { LabPlace3 } from '../../types/lab'

// The way of the camera (stage.fly, stage.follow; ADR-0188). A page that moves it by hand goes in a straight line from place to place: over the top of what it
// looks at, where the picture spins round, or through it. Here it goes round what it looks at, the short way, starts and stops softly, and lets go when the
// owner takes hold of the picture.

interface Eye { camera: PerspectiveCamera; controls: { target: Vector3 } }
interface Way { offset: () => Vector3; target: () => Vector3; from: { offset: Vector3; target: Vector3 }; takes: number; age: number; follows: boolean }

const TOP = 0.03
const USUAL_S = 3
const vec = (v: LabPlace3) => (Array.isArray(v) ? new Vector3(...v) : v instanceof Object3D ? v.getWorldPosition(new Vector3()) : v.clone())

/** An offset part of the way from one to another, round the middle: its side, its height and how far off go by themselves. */
export function between(from: Vector3, to: Vector3, t: number): Vector3 {
  const parts = (v: Vector3) => { const long = Math.max(1e-6, v.length()); return { long, side: Math.atan2(v.x, v.z), down: MathUtils.clamp(Math.acos(MathUtils.clamp(v.y / long, -1, 1)), TOP, Math.PI - TOP), flat: Math.hypot(v.x, v.z) / long } }
  const [a, b] = [parts(from), parts(to)]
  // Straight above there is no side: it takes that of the other.
  if (a.flat < TOP) a.side = b.side
  if (b.flat < TOP) b.side = a.side
  let round = (b.side - a.side) % (2 * Math.PI)
  if (round > Math.PI) round -= 2 * Math.PI
  if (round < -Math.PI) round += 2 * Math.PI
  return new Vector3().setFromSphericalCoords(a.long * (b.long / a.long) ** t, MathUtils.lerp(a.down, b.down, t), a.side + round * t)
}

export function flightOf({ camera, controls }: Eye) {
  let way: Way | null = null
  let held = false
  /** Where what it looks at was at the last step. */
  const was = new Vector3()
  const now = () => ({ offset: camera.position.clone().sub(controls.target), target: controls.target.clone() })
  const seconds = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : usual)
  function set(offset: () => Vector3, target: () => Vector3, takes: number, follows: boolean) {
    held = false
    way = { offset, target, from: now(), takes, age: 0, follows }
    was.copy(target())
    if (!takes) step(0)
  }
  function step(dt: number) {
    if (!way) return
    const aim = way.target()
    if (held) {
      // What it follows is still followed, from where the owner looks, and at what the owner looks.
      camera.position.add(aim).sub(was)
      controls.target.add(aim).sub(was)
      was.copy(aim)
      return
    }
    was.copy(aim)
    way.age += dt
    const t = way.takes ? MathUtils.smootherstep(way.age, 0, way.takes) : 1
    controls.target.lerpVectors(way.from.target, aim, t)
    camera.position.copy(t < 1 ? between(way.from.offset, way.offset(), t) : way.offset()).add(controls.target)
    camera.lookAt(controls.target)
    if (t >= 1 && !way.follows) way = null
  }
  return {
    get flies() { return !!way },
    get follows() { return !!way?.follows },
    step,
    fly(to: LabPlace3, target: LabPlace3 = controls.target.clone(), takes?: number) {
      const [place, aim] = [vec(to), vec(target)]
      set(() => place.clone().sub(aim), () => aim, seconds(takes, USUAL_S), false)
    },
    follow(what: Object3D, from: LabPlace3 = camera.position.clone().sub(controls.target), takes?: number) {
      const off = vec(from)
      const place = new Vector3()
      set(() => off.clone(), () => what.getWorldPosition(place), seconds(takes, 0), true)
    },
    /** Is there at once: a view a page opens with is gone to without being seen to move. */
    arrive() { step(Infinity) },
    /** The owner took hold of the picture. */
    hold() { if (way?.follows) held = true; else way = null },
    stop() { way = null },
  }
}
