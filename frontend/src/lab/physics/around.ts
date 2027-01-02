import { Box3, type InstancedMesh, Matrix4, type Mesh, type Object3D, Quaternion, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { LabStage, LabSceneShares } from '../../types/lab'
import type { LabRoot } from '../../types/lab/land'
import type { LabEngine as Engine } from '../../types/lab/physics'
import type { LabSolid as LabBox } from '../../types/lab/solids'
import { ruinsOf } from '../events/ruin'
import { solidsOf } from '../field/solids'
import { wholeOf } from '../field/whole'
import { colliderOf } from './bodies'
import { GROUND } from './materials'
import { solidOf } from './parts'
import type { Thing } from './thing'

// What a loose thing meets that nobody gave to the world (ADR-0217): the ground as it is drawn, the trees, rocks and houses of the library, and whatever a page
// stands in its scene. All of it is there for the engine only near what is loose, so a wide land with a wood on it costs nothing where nothing happens.

/** So far beyond a thing all is made solid, in metres, and it is looked at again as soon as one may have come nearer the edge than its way in so many steps. */
const [ROOM, AHEAD] = [6, 3]
/** And every so many steps, for what was taken away, dug or moved. */
const LOOKS = 15
/** The ground is laid in squares of this many metres, or as wide as the widest loose thing, with at most so many cells along each side. */
const [SQUARE, CELLS] = [16, 32]
/** It is laid in as few triangles as come so near to it, in metres, straight out from its face. Each thing is held against every triangle under it: in cells of half a metre everywhere a
 * ship lay on thousands, and the wreckage of a flood on a shore took most of the time of a picture (ADR-0227). */
const WITHIN = 0.03
/** What lies this deep in a loose thing when it is first met, as a share of that thing's thinnest half, is a part of its looks or holds it, and stops nothing. */
const [INSIDE, LEAST] = [0.25, 0.02]
/** What sets off beside a loose thing at that thing's own speed, to this share, is carried by the page along with it. */
const ALONG = 0.4
/** A trunk gives way to so much weight times speed, in kilograms and metres a second, for each cubic metre of its half thickness; what is built to so much for
 *  each square metre it stands on, and no less than one of them. */
const [TRUNK, BUILT] = [2e6, 400]
/** Only what comes from the side brings down: the upright part of a hit's direction may be no more. */
const SIDEWAYS = 0.7
const UP = new Vector3(0, 1, 0)

/** The ground of a square as few triangles that come `within` so much of all of its `heights`, which lie `most` cells along each side (a power of 2): large ones where it is even, and small
 * ones only along a break in it, such as the edge of a road. Points are in those cells, each there once, for the engine to know which triangles go on into each other. */
export function groundOf(heights: Float32Array, most: number, side: number, within: number): { points: Float32Array; index: Uint32Array } {
  const n = most + 1
  const [points, index]: [number[], number[]] = [[], []]
  const known = new Map<number, number>()
  const corner = (a: number, b: number) => {
    const c = a * n + b
    const has = known.get(c)
    if (has !== undefined) return has
    known.set(c, points.length / 3)
    return points.push((a / most) * side, heights[c]!, (b / most) * side) / 3 - 1
  }
  const lay = (a: number, b: number, by: number) => {
    if (by > 1 && !isEven(heights, n, a, b, by, side / most, within)) {
      const half = by / 2
      for (const i of [a, a + half]) for (const k of [b, b + half]) lay(i, k, half)
      return
    }
    const [p, q, r, s] = [corner(a, b), corner(a + by, b), corner(a, b + by), corner(a + by, b + by)]
    index.push(p, s, q, p, r, s)
  }
  lay(0, 0, most)
  return { points: new Float32Array(points), index: new Uint32Array(index) }
}
/** Whether all of the heights of a part, `by` cells wide from `a`, `b` on, lie on the two triangles that its corners make. */
function isEven(heights: Float32Array, n: number, a: number, b: number, by: number, cell: number, within: number): boolean {
  const [p, q, r, s] = [heights[a * n + b]!, heights[(a + by) * n + b]!, heights[a * n + b + by]!, heights[(a + by) * n + b + by]!]
  const wide = 2 * by * cell
  // Straight out from a slope the ground is nearer than straight up.
  const off = within * Math.hypot(1, (q + s - p - r) / wide, (r + s - p - q) / wide)
  for (let i = 0; i <= by; i++) for (let k = 0; k <= by; k++) {
    const [u, v] = [i / by, k / by]
    const laid = u >= v ? p + (q - p) * u + (s - q) * v : p + (s - r) * u + (r - p) * v
    if (Math.abs(laid - heights[(a + i) * n + b + k]!) > off) return false
  }
  return true
}

interface Stood { c: RAPIER.Collider; state: number }
interface Page { c: RAPIER.Collider | null; of: Mesh }
interface Mover { mesh: Mesh; body: RAPIER.RigidBody | null; at: Vector3; turn: Quaternion; seen: number; frames: number }

const inWorld = (o: Object3D | null): boolean => { for (; o; o = o.parent) if (o.userData.inWorld) return true; return false }

/** `skips` names what else is nothing to run into: what the page has the world pull things to. */
export function aroundOf(R: Engine, world: RAPIER.World, stage: LabStage, metre: number, skips: (o: Object3D) => boolean) {
  const { scene } = stage
  const shares = scene.userData as LabSceneShares
  const solids = solidsOf(scene)
  const squares = new Map<number, RAPIER.Collider>()
  const stood = new Map<LabRoot, Stood>()
  const page = new Map<LabBox, Page>()
  const wide = new Map<Mesh, { c: RAPIER.Collider | null; version: number; was: number; at: Matrix4 }>()
  const movers = new Map<Mesh, Mover>()
  /** What each collider here is, for what runs into it. */
  const owners = new Map<number, LabRoot | Mesh>()
  /** What goes with a thing or holds it: it is never solid. */
  const passed = new WeakSet<Object3D>()
  let [side, dug, since, looks] = [0, NaN, Infinity, 0]
  /** Where each thing was when all round it was last made solid. */
  const known = new Map<Thing, { x: number; z: number }>()
  const extent = new Box3()
  const [place, frame, one, turned, scale, apart] = [new Matrix4(), new Matrix4(), new Vector3(), new Quaternion(), new Vector3(), new Vector3()]

  const like = (c: RAPIER.ColliderDesc) => c.setFriction(GROUND.grip).setRestitution(GROUND.bounce).setFrictionCombineRule(R.CoefficientCombineRule.Min).setRestitutionCombineRule(R.CoefficientCombineRule.Max)
  function off(c: RAPIER.Collider | null) {
    if (!c) return
    owners.delete(c.handle)
    world.removeCollider(c, true)
  }
  const loose = (things: readonly Thing[]) => things.filter((t) => !t.fixed && !t.gone && !t.broken && (t.rigid || t.gel))

  // ---- the ground

  const key = (i: number, k: number) => i * 131072 + k
  function lay(i: number, k: number, heightAt: (x: number, z: number) => number): RAPIER.Collider {
    const n = CELLS + 1
    const heights = new Float32Array(n * n)
    for (let a = 0; a < n; a++) for (let b = 0; b < n; b++) heights[a * n + b] = heightAt((i + a / CELLS) * side, (k + b / CELLS) * side)
    const { points, index } = groundOf(heights, CELLS, side, WITHIN * metre)
    return world.createCollider(like(R.ColliderDesc.trimesh(points, index, R.TriMeshFlags.FIX_INTERNAL_EDGES)).setTranslation(i * side, 0, k * side))
  }
  /** The bridges of the land, laid as they are drawn once there is anything that may cross one. */
  let bridges: { of: unknown; c: RAPIER.Collider | null } = { of: null, c: null }
  function span() {
    const made = shares.land?.decks?.() ?? null
    if (made?.index === bridges.of) return
    off(bridges.c)
    bridges = { of: made?.index, c: made && world.createCollider(like(R.ColliderDesc.trimesh(made.geometry.attributes.position!.array as Float32Array, made.index, R.TriMeshFlags.FIX_INTERNAL_EDGES))) }
  }
  function ground(things: readonly Thing[]) {
    const { city } = shares
    // A real place on its own hills is a land too, and its city is the ground there.
    const land = city?.ground.hilly ? city.ground : city?.ground.open ? null : shares.land
    if (!land) return
    if (things.length) span()
    const widest = things.reduce((most, t) => Math.max(most, t.radius), 0)
    if (land.dug !== dug || side < widest) {
      squares.forEach(off)
      squares.clear()
      dug = land.dug
      side = Math.max(SQUARE * metre, widest)
    }
    const wanted = new Set<number>()
    for (const t of things) {
      const room = t.radius + ROOM * metre
      for (let i = Math.floor((t.p.x - room) / side); i <= Math.floor((t.p.x + room) / side); i++) for (let k = Math.floor((t.p.z - room) / side); k <= Math.floor((t.p.z + room) / side); k++) {
        const at = key(i, k)
        if (wanted.has(at)) continue
        wanted.add(at)
        if (!squares.has(at)) squares.set(at, lay(i, k, (x, z) => land.heightAt(x, z)))
      }
    }
    for (const [at, c] of squares) if (!wanted.has(at)) { off(c); squares.delete(at) }
  }

  // ---- what the library stands there

  function build(root: LabRoot): RAPIER.Collider | null {
    const { what, high, thick } = root
    const desc = what === 'tree' ? R.ColliderDesc.cylinder(high / 2, thick).setTranslation(root.x, root.y + high / 2, root.z) : colliderOf(R, solidOf(root.shape, root.place(place)), true, UP, metre)
    if (!desc) return null
    const c = world.createCollider(like(desc))
    owners.set(c.handle, root)
    return c
  }
  function roots(things: readonly Thing[]) {
    const wanted = new Set<LabRoot>()
    const meet = (root: LabRoot) => {
      if (wanted.has(root)) return
      wanted.add(root)
      const was = stood.get(root)
      if (was?.state === root.state) return
      if (was) off(was.c)
      stood.delete(root)
      const c = build(root)
      if (c) stood.set(root, { c, state: root.state })
    }
    for (const t of things) for (const all of [shares.land?.roots, shares.city?.roots]) all?.(t.p.x, t.p.z, t.radius + ROOM * metre, meet)
    for (const [root, { c }] of stood) if (!wanted.has(root)) { off(c); stood.delete(root) }
  }

  // ---- what the page stands there

  /** Whether a shape lies in something loose, or that in it: the paint, the wheels or the shell of a thing, and no obstacle. */
  function holds(c: RAPIER.Collider, things: readonly Thing[]): Thing | null {
    for (const t of things) {
      if (!t.rigid) continue
      const deep = Math.max(LEAST * metre, INSIDE * Math.min(t.half.x, t.half.y, t.half.z))
      for (let i = 0; i < t.rigid.numColliders(); i++) if ((c.contactCollider(t.rigid.collider(i), 0)?.distance ?? 0) < -deep) return t
    }
    return null
  }
  /** What is drawn with a thing goes with all of its group that is about as near. */
  function pass(mesh: Mesh, t: Thing) {
    passed.add(mesh)
    const { parent } = mesh
    if (!parent || parent === scene) return
    for (const o of parent.children) if (o.getWorldPosition(one).distanceTo(t.p) < 2 * t.radius) passed.add(o)
  }
  const stops = (mesh: Mesh) => !passed.has(mesh) && !skips(mesh) && !inWorld(mesh)
  function shapeOf(solid: LabBox): RAPIER.ColliderDesc | null {
    const mesh = solid.of as InstancedMesh
    place.copy(mesh.matrixWorld)
    if (mesh.isInstancedMesh) { mesh.getMatrixAt(solid.copy ?? 0, place); place.premultiply(mesh.matrixWorld) }
    return colliderOf(R, solidOf(mesh.geometry, place), true, UP, metre)
  }
  function pages(things: readonly Thing[]) {
    const wanted = new Set<LabBox>()
    const own = solids.wide()
    const fresh: LabBox[] = []
    for (const t of things) solids.boxes(t.p.x, t.p.z, t.radius + ROOM * metre, (s) => {
      const mesh = s.of as Mesh
      if (wanted.has(s) || own.includes(mesh) || !stops(mesh)) return
      wanted.add(s)
      if (page.has(s)) return
      const desc = shapeOf(s)
      const c = desc && world.createCollider(like(desc))
      if (c) owners.set(c.handle, mesh)
      page.set(s, { c, of: mesh })
      fresh.push(s)
    })
    for (const s of fresh) {
      const { c, of } = page.get(s)!
      const t = c && holds(c, things)
      if (t) pass(of, t)
    }
    for (const [s, { c, of }] of page) if (!wanted.has(s) || passed.has(of)) { off(c); page.delete(s) }
    sheets(own, things)
  }
  /** Whole landscapes of the page, triangle by triangle. One whose points go on moving is water or cloth, and no ground. */
  function sheets(own: readonly Mesh[], things: readonly Thing[]) {
    for (const [mesh, { c }] of wide) if (!own.includes(mesh) || !stops(mesh)) { off(c); wide.delete(mesh) }
    if (!things.length) return
    for (const mesh of own) {
      if (!stops(mesh)) continue
      const version = (mesh.geometry.attributes.position as { version?: number }).version ?? 0
      const has = wide.get(mesh)
      if (has && has.version === version && has.at.equals(mesh.matrixWorld)) continue
      if (has?.c) off(has.c)
      if (has && has.was !== version) { wide.set(mesh, { c: null, version: NaN, was: version, at: has.at }); continue }
      const desc = colliderOf(R, solidOf(mesh.geometry, mesh.matrixWorld), true, UP, metre)
      const c = desc && world.createCollider(like(desc))
      wide.set(mesh, { c, version, was: version, at: mesh.matrixWorld.clone() })
      if (c && mesh !== shares.footing?.own() && holds(c, things)) passed.add(mesh)
    }
  }

  // ---- what the page moves

  /** Whether it goes along with a loose thing beside it. */
  function carried(m: Mover, run: Vector3, reach: number, things: readonly Thing[]): boolean {
    const fast = run.length()
    return things.some((t) => t.p.distanceTo(m.at) < t.radius + reach + metre && apart.copy(t.lin).sub(run).length() < ALONG * fast)
  }
  /** Follows what moves; called for each picture, before its steps. */
  function follow(things: readonly Thing[], dt: number) {
    looks++
    solids.movers((mesh, box) => {
      if (!stops(mesh) || (mesh as InstancedMesh).isInstancedMesh || !things.length) return
      let m = movers.get(mesh)
      if (!m) movers.set(mesh, (m = { mesh, body: null, at: new Vector3(NaN), turn: new Quaternion(), seen: looks, frames: 0 }))
      m.seen = looks
      mesh.matrixWorld.decompose(one, turned, scale)
      const [first, reach] = [Number.isNaN(m.at.x), Math.hypot(box.halfX, box.halfZ, (box.high - box.low) / 2)]
      const run = apart.copy(one).sub(m.at).divideScalar(dt || 1).clone()
      m.at.copy(one)
      m.turn.copy(turned)
      if (m.body || first || !(run.lengthSq() > 0)) return
      if (carried(m, run, reach, things)) { passed.add(mesh); return }
      frame.compose(one, turned, scale.set(1, 1, 1)).invert()
      const desc = colliderOf(R, solidOf(mesh.geometry, place.multiplyMatrices(frame, mesh.matrixWorld)), true, UP, metre)
      if (!desc) { passed.add(mesh); return }
      m.body = world.createRigidBody(R.RigidBodyDesc.kinematicPositionBased().setTranslation(one.x, one.y, one.z).setRotation(turned))
      const c = world.createCollider(like(desc), m.body)
      owners.set(c.handle, mesh)
      const t = holds(c, things)
      if (t) pass(mesh, t)
    })
    for (const [mesh, m] of movers) if (m.seen !== looks || passed.has(mesh)) {
      if (m.body) { owners.delete(m.body.collider(0).handle); world.removeRigidBody(m.body) }
      movers.delete(mesh)
    }
  }

  /** Whether one of the loose things may soon leave what is solid round it. */
  function leaves(t: Thing, dt: number): boolean {
    const was = known.get(t)
    return !was || Math.hypot(t.p.x - was.x, t.p.z - was.z) + Math.hypot(t.lin.x, t.lin.z) * dt * AHEAD > ROOM * metre * 0.6
  }

  return {
    follow(things: readonly Thing[], dt: number) { follow(loose(things), dt) },
    /** Called before each step, `left` with this one until the next picture. */
    step(all: readonly Thing[], left: number, dt: number) {
      for (const { body, at, turn } of movers.values()) if (body) {
        const now = body.translation()
        body.setNextKinematicTranslation(one.set(now.x, now.y, now.z).lerp(at, 1 / left))
        const r = body.rotation()
        body.setNextKinematicRotation(turned.set(r.x, r.y, r.z, r.w).slerp(turn, 1 / left))
      }
      if (++since < LOOKS && !all.some((t) => t.moves && !t.asleep && (t.rigid || t.gel) && leaves(t, dt))) return
      since = 0
      const things = loose(all)
      known.clear()
      for (const t of things) known.set(t, { x: t.p.x, z: t.p.z })
      ground(things)
      roots(things)
      pages(things)
    },
    /** Something of the world has run into what is here: a trunk breaks and a wall comes down when it was heavy and fast enough. */
    struck(collider: number, by: Thing, way: Vector3, speed: number) {
      const owner = owners.get(collider)
      if (!owner || Math.abs(way.y) > SIDEWAYS) return
      const push = by.kilos * speed
      if ('what' in owner) {
        const enough = owner.what === 'tree' ? TRUNK * (owner.thick / metre) ** 3 : BUILT * Math.max(1, (owner.reach / metre) ** 2 * 2)
        if (owner.what === 'rock' || push < enough) return
        owner.struck(by.lin.x || way.x, by.lin.z || way.z)
      } else {
        const whole = wholeOf(scene, owner, metre)
        if (!whole) return
        // The whole house bears it, and not the one wall that is met.
        const { x, z } = extent.setFromObject(whole).getSize(scale).divideScalar(metre)
        if (push < BUILT * Math.max(1, x) * Math.max(1, z) || !ruinsOf(stage).knock(whole, one.copy(by.lin).setY(0))) return
      }
      since = Infinity
    },
  }
}
