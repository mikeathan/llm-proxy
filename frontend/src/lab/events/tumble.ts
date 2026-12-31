import { type Mesh, Quaternion, type Scene, Vector3 } from 'three'
import { footingOf } from '../field/footing'
import { solidsOf } from '../field/solids'
import type { LabSceneShares } from '../../types/lab'
import type { LabLooseHandle } from '../../types/lab/physics'

// How the pieces of a broken house move (ruin.ts). Where the scene has a world they are things of it, and meet all that is in it. Without one they are moved here:
// each is a box that falls, strikes with its lowest corner, turns over until it lies on a face, slides down what is steep, and comes to rest on the ground or on
// those that lie there already, so that a house leaves a heap and not a carpet; a wall, a trunk or a roof beside it stops it (field/solids.ts). One does not push another away: a heap is known by its height alone.

const FALLS = 9.8
/** What is left of a fall that strikes the ground, and how hard the ground holds what slides on it. A slower fall, in metres a second, leaves nothing. */
const [BOUNCES, HOLDS, THUDS] = [0.18, 0.62, 1.2]
/** So much of a spin is left a second later on the ground, and in the air. */
const [ROLLS_ON, FLIES_ON] = [0.12, 0.8]
/** So near to lying on a face (1 is flat on it) a piece is let down on it; and it rests once it lies so flat and goes slower than this, in metres and in turns a
 * second, or after so long whatever it does. */
const [FLAT, LAID, SLOW, STEADY, LONG_S] = [0.985, 0.9995, 0.5, 0.6, 6]
/** How fast one that is nearly flat lies down, in shares of what is left a second. */
const LIES_DOWN = 10
/** Each time it comes down on another corner it loses so much of its turning, as what strikes the ground does. */
const CLAPS = 0.45
/** One that stands on an end so many times longer than it is wide goes over, until it leans by this much (1 is upright) and falls by itself. */
const [TOPPLES, LEANS] = [2.2, 0.9]
/** A heap is known by squares so wide, in metres; the next piece sinks into it by so much of its own height, for rubble lies in its own gaps. */
const [SQUARE, SETTLES] = [0.75, 0.45]
/** No side of a heap is taken for steeper than this: it would throw a piece out sideways. */
const STEEPEST = 1.4
/** On top of a heap, lower all round, the lower side counts by this much: a few lie on one another there, and the next slides off. */
const PEAK = 0.6
/** One that is deeper in a heap than this share of its height is not on it. */
const AMONG = 0.6
/** So high over the ground, in metres, a trunk or a rock of the land still stops one. */
const TRUNK = 3
/** How far below the ground what the world moves has to be before it is taken back: a world need not know the ground a page has drawn. */
const LOST = 1

interface Piece {
  mesh: Mesh; speed: Vector3; spin: Vector3; half: Vector3; floats: boolean; wait: number; still: boolean; ground: number
  lies: string[]; foot: number; lent: LabLooseHandle | null
  /** Whether it is moved here for good: the world was asked, or had no room or no ground for it. */
  own: boolean
  /** To which side it goes round what stands in its way, 1 or -1. */
  side: number
}

export function tumbleOf(scene: Scene, metre: () => number) {
  const shares = scene.userData as LabSceneShares
  const solids = solidsOf(scene)
  let pieces: Piece[] = []
  /** How high the rubble lies on each square, and the pieces that make it so. */
  const heap = new Map<string, { top: number; by: Set<Piece> }>()
  const [normal, corner, twist, axis, flat] = [new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Quaternion()]
  const [ax, ay, az] = [new Vector3(), new Vector3(), new Vector3()]
  const axes = [ax, ay, az]
  const ground = footingOf(scene)
  /** Whether a place is in something that stands: a wall, a house, a trunk. */
  const inside = (x: number, y: number, z: number) => solids.within(x, y, z) || (y < ground(x, z) + TRUNK * metre() && !!shares.land?.stands?.(x, z, 0))
  const square = (v: number) => Math.floor(v / (SQUARE * metre()))
  /** What one that comes from a height lands on. */
  let from = Infinity
  const surface = (x: number, z: number) => Math.max(solids.topAt(x, z, from), heap.get(`${square(x)}/${square(z)}`)?.top ?? -Infinity)

  function look(p: Piece) {
    ax.set(1, 0, 0).applyQuaternion(p.mesh.quaternion)
    ay.set(0, 1, 0).applyQuaternion(p.mesh.quaternion)
    az.set(0, 0, 1).applyQuaternion(p.mesh.quaternion)
  }
  /** How far a piece reaches from its middle along a way, as it is turned now. */
  const reach = (p: Piece, way: Vector3) => Math.abs(ax.dot(way)) * p.half.x + Math.abs(ay.dot(way)) * p.half.y + Math.abs(az.dot(way)) * p.half.z
  const wideOf = (p: Piece) => Math.max(SQUARE * metre(), Math.min(p.half.x, Math.max(p.half.y, p.half.z)))
  /** Which way is up from what it strikes. */
  function slopeAt(p: Piece) {
    const { x, z } = p.mesh.position
    const wide = wideOf(p)
    const here = surface(x, z)
    const tilt = (on: number, back: number) => {
      const [a, b] = [on - here, here - back]
      const rise = a < 0 && b > 0 ? PEAK * (-a > b ? a : b) : (a + b) / 2
      return Math.max(-STEEPEST, Math.min(STEEPEST, rise / wide))
    }
    return normal.set(-tilt(surface(x + wide, z), surface(x - wide, z)), 1, -tilt(surface(x, z + wide), surface(x, z - wide))).normalize()
  }

  /** Sets a piece down for good: the heap is higher there from now on. */
  function rest(p: Piece) {
    p.still = true
    p.speed.set(0, 0, 0)
    p.spin.set(0, 0, 0)
    look(p)
    const { x, y, z } = p.mesh.position
    const [wide, deep, high] = [reach(p, axis.set(1, 0, 0)), reach(p, axis.set(0, 0, 1)), reach(p, axis.set(0, 1, 0))]
    const top = y + high * (1 - 2 * SETTLES)
    for (let i = square(x - wide * 0.7); i <= square(x + wide * 0.7); i++) for (let k = square(z - deep * 0.7); k <= square(z + deep * 0.7); k++) {
      const key = `${i}/${k}`
      const here = heap.get(key) ?? { top: -Infinity, by: new Set() }
      here.top = Math.max(here.top, top)
      here.by.add(p)
      heap.set(key, here)
      p.lies.push(key)
    }
  }
  /** One that is taken up again: what lay on it or beside it finds its place anew. */
  function rise(p: Piece) {
    const woken = new Set([p])
    for (const key of p.lies) for (const other of heap.get(key)?.by ?? []) woken.add(other)
    for (const w of woken) {
      for (const key of w.lies) heap.delete(key)
      Object.assign(w, { still: false, ground: 0, lies: [] })
    }
  }

  /** Makes it a thing of the scene's world, where there is one with room. */
  function lend(p: Piece) {
    p.own = true
    if (!shares.world) return
    const { position, quaternion } = p.mesh
    p.lent = shares.world.loose({
      material: p.floats ? 'wood' : 'brick', size: p.half.clone().multiplyScalar(2), speed: p.speed.clone(), spin: p.spin.clone(), breaks: false,
      read(to, turn) { to.copy(position); turn.copy(quaternion) },
      write(to, turn) { position.copy(to); quaternion.copy(turn) },
    })
  }
  /** One that fell through the bottom of the world lies on the ground that is drawn. */
  function keep(p: Piece) {
    const { position } = p.mesh
    if (position.y > ground(position.x, position.z) - p.half.length() - LOST * metre()) return
    p.lent!.back()
    p.lent = null
    if (position.y < ground(position.x, position.z) - 1e5) p.mesh.visible = false
    position.y = ground(position.x, position.z) + p.half.length()
    p.speed.set(0, 0, 0)
  }

  function float(p: Piece, felt: { top: number; runX: number; runZ: number }, dt: number) {
    const ease = Math.min(1, 2.5 * dt)
    p.speed.x += (felt.runX * 0.85 - p.speed.x) * ease
    p.speed.z += (felt.runZ * 0.85 - p.speed.z) * ease
    p.speed.y += ((felt.top - p.mesh.position.y) * 6 - p.speed.y) * Math.min(1, 4 * dt)
    p.spin.multiplyScalar(1 - ease)
    lieOn(p, normal.set(0, 1, 0), ease)
  }
  /** Which of its faces is the nearest to the ground, and how flat it lies on it. */
  function face(way: Vector3) {
    let [which, much] = [0, 0]
    axes.forEach((a, i) => { const m = Math.abs(a.dot(way)); if (m > much) [which, much] = [i, m] })
    return { which, much }
  }
  /** Turns it by a share of the way to lying flat on that face. */
  function lieOn(p: Piece, way: Vector3, by: number) {
    look(p)
    const a = axes[face(way).which]!
    axis.copy(a).multiplyScalar(Math.sign(a.dot(way)) || 1)
    flat.setFromUnitVectors(axis, way)
    twist.set(flat.x, flat.y, flat.z).multiplyScalar(2 * by)
    turn(p, twist)
  }
  function turn(p: Piece, by: Vector3) {
    const much = by.length()
    if (much > 1e-7) p.mesh.quaternion.premultiply(flat.setFromAxisAngle(axis.copy(by).divideScalar(much), much)).normalize()
  }

  /** What the ground does to a piece that is on it: stops its fall, holds it, and turns it over the corner it stands on. */
  function strike(p: Piece, g: number, dt: number) {
    const m = metre()
    p.ground += dt
    const into = p.speed.dot(normal)
    if (into < 0) p.speed.addScaledVector(normal, -into * (1 + (into < -THUDS * m ? BOUNCES : 0)))
    const along = corner.copy(p.speed).addScaledVector(normal, -p.speed.dot(normal))
    const fast = along.length()
    if (fast > 0) p.speed.addScaledVector(along, -Math.min(1, (HOLDS * (Math.max(0, -into) + g * normal.y * dt)) / fast))
    // From its middle to its lowest corner, and the turn that the ground's push there gives it.
    corner.set(0, 0, 0)
    axes.forEach((a, i) => corner.addScaledVector(a, -Math.sign(a.dot(normal)) * p.half.getComponent(i)))
    const foot = axes.reduce((sum, a, i) => sum + (a.dot(normal) > 0 ? 1 << i : 0), 0)
    if (foot !== p.foot && p.foot >= 0) p.spin.multiplyScalar(1 - CLAPS)
    p.foot = foot
    const heavy = p.half.lengthSq() / 3
    const { which, much } = face(normal)
    const tall = p.half.getComponent(which)
    const [one, two] = [(which + 1) % 3, (which + 2) % 3]
    const narrow = Math.min(p.half.getComponent(one), p.half.getComponent(two))
    const slender = tall > TOPPLES * narrow
    if (slender && much > LEANS) {
      // Over its narrow side, the way it leans already.
      const over = axes[p.half.getComponent(one) === narrow ? two : one]!
      const up = axis.copy(axes[which]!).multiplyScalar(Math.sign(axes[which]!.dot(normal)))
      p.spin.addScaledVector(over, ((twist.crossVectors(normal, up).dot(over) < 0 ? -1 : 1) * g * dt) / Math.sqrt(heavy) / 2)
    } else if (much < FLAT) p.spin.addScaledVector(corner.cross(normal), (g * dt) / heavy)
    else {
      lieOn(p, normal, Math.min(1, LIES_DOWN * dt))
      p.spin.multiplyScalar(Math.max(0, 1 - LIES_DOWN * dt))
    }
    p.spin.multiplyScalar(ROLLS_ON ** dt)
    // On what is steeper than the ground can hold it only begins to slide.
    const held = Math.hypot(normal.x, normal.z) <= HOLDS * normal.y
    const settled = held && much >= LAID && !slender && p.spin.length() < STEADY && p.speed.length() < SLOW * m
    if (settled || p.ground > LONG_S) rest(p)
  }

  function move(p: Piece, dt: number) {
    const at = p.mesh.position
    const felt = shares.water?.(at.x, at.z)
    const thin = Math.min(p.half.x, p.half.y, p.half.z)
    const floats = p.floats && !!felt && felt.depth > thin && at.y < felt.top + thin
    if (p.still && !floats) return
    if (p.still) rise(p)
    const g = shares.gravity ?? FALLS * metre()
    if (floats) float(p, felt, dt)
    else p.speed.y -= g * dt
    const [wasX, wasY, wasZ] = [at.x, at.y, at.z]
    at.addScaledVector(p.speed, dt)
    if (inside(at.x, at.y, at.z) && !inside(wasX, wasY, wasZ) && inside(at.x, wasY, at.z)) {
      // It has come in from the side. What floats is carried along it, to one side until that is closed.
      const [x, z] = [wasX - p.speed.z * p.side * dt, wasZ + p.speed.x * p.side * dt]
      if (!floats) p.speed.set(-p.speed.x * BOUNCES, p.speed.y, -p.speed.z * BOUNCES)
      const slips = floats && !inside(x, wasY, z)
      if (floats && !slips) p.side = -p.side
      at.set(slips ? x : wasX, at.y, slips ? z : wasZ)
    }
    from = at.y + Math.max(0, -p.speed.y * dt)
    turn(p, twist.copy(p.spin).multiplyScalar(dt))
    look(p)
    const floor = surface(at.x, at.z)
    // Most are high in the air or far from any slope, and need no more.
    if (at.y - p.half.length() > floor) { p.spin.multiplyScalar(FLIES_ON ** dt); return }
    slopeAt(p)
    const high = reach(p, normal) / normal.y
    if (at.y - high > floor) return
    // One that is in a heap already, for it came in from the side or another came to rest where it was, lies among the rest: lifted onto them, pieces that fall
    // together would climb one another into a tower.
    const within = floor - (at.y - high) > high * AMONG + Math.max(0, -p.speed.y * dt)
    if (!within) at.y = floor + high
    else {
      const under = ground(at.x, at.z)
      if (at.y - high > under) return
      at.y = under + high
    }
    if (!floats) strike(p, g, dt)
  }

  return {
    get count() { return pieces.length },
    /** Lets a piece go where it is, after so many seconds. `half` is half its size each way, in its own frame. */
    add(mesh: Mesh, half: Vector3, speed: Vector3, spin: Vector3, floats: boolean, wait: number) {
      pieces.push({ mesh, half, speed, spin, floats, wait, still: false, ground: 0, lies: [], foot: -1, lent: null, own: false, side: mesh.position.z + 0.37 * mesh.position.x > 0 ? 1 : -1 })
    },
    step(dt: number, time: number) {
      if (pieces.length) solids.fresh(time)
      for (const p of pieces) {
        p.wait -= dt
        if (p.wait > 0) continue
        if (!p.own) lend(p)
        if (p.lent) keep(p)
        else move(p, dt)
      }
    },
    clear() {
      for (const p of pieces) p.lent?.back()
      pieces = []
      heap.clear()
    },
  }
}
