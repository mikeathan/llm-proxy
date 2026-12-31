import { BackSide, Box3, type InstancedMesh, type Material, Matrix4, type Mesh, type Object3D, type Scene, Vector3 } from 'three'
import { topsOf } from '../camera/groundIndex'
import { footingOf } from './footing'
import type { LabSceneShares } from '../../types/lab'
import type { LabComing, LabMovers, LabSolid, LabSolids } from '../../types/lab/solids'

// What stands in a scene and who goes about in it (ADR-0217): one answer for the people, the animals and the cars, whatever the page built its things of and
// whether or not it told anyone of them. A house, a wall or a parked thing of the page is a box for each of its parts, so that a door or an arch stays open;
// what the library builds itself (the city's houses, the land's trees, rocks and houses) says so on its own.

/** The page's things are looked at again so often, in seconds: some are moved by it, or come and go. */
const LOOKS = 0.25
/** What is no higher over the ground is stepped over, in metres. */
const STEP = 0.4
/** Of the copies of one shape so many are looked at. */
const COPIES = 4000
/** A thing wider than this both ways, in metres, that is made of more than a few faces is a landscape or a whole village in one piece, and no box. */
const [WIDE, PLAIN] = [22, 60]
/** What is seen through more than this is a light, a haze or a sign and not in anyone's way; nor is what is drawn only from within, a sky or the inside of a room. */
const SOLID = 0.35
/** So upright a thing keeps its own turn; one that leans is the box round it. */
const UPRIGHT = 0.99
/** Squares by which things and those who go about are looked up, in metres. */
const [SQUARE, STEPS] = [8, 2]
const KEPT = 4096
/** What is thinner than the first and lower than the second, in metres, is grass, a flower or a paper: one goes through it. */
const [BLADE, WAIST] = [0.03, 1.2]
/** So many things that move are followed from picture to picture, each until it has stood still for so many seconds; what goes slower than so many metres a
 *  second is stepped away from and strikes nobody. */
const [FOLLOWED, STILL, CREEPS] = [64, 1, 0.3]
/** The shapes that are as flat above as their box. */
const FLAT = new Set(['BoxGeometry', 'CylinderGeometry'])
/** Round a place within so many ways it is asked whether a house of the city is there. */
const ROUND = 6

/** What is drawn without light is a sign, a zone or a glow. */
const isMark = (m: Material) => !!(m as { isMeshBasicMaterial?: boolean }).isMeshBasicMaterial
const seenThrough = (mesh: Mesh) => ([mesh.material].flat() as Material[]).every((m) => !m || !m.visible || isMark(m) || (m.transparent && m.opacity < SOLID) || m.side === BackSide)
/** What is of a scene's air, water or light, or is the library's own and speaks for itself. */
const noThing = ({ userData: own }: Object3D) => !!(own.backdrop || own.water || own.weather || own.afloat || own.yields || own.shadowed || own.unsolid)

/** Things by the squares they lie over. */
function squaresOf<T>(wide: number) {
  const cells = new Map<number, T[]>()
  const to = (v: number) => Math.floor(v / wide)
  const key = (i: number, k: number) => i * 131072 + k
  return {
    /** Empties all of them; the squares themselves are kept for the next time, unless they have become many. */
    clear() { if (cells.size > KEPT) cells.clear(); else for (const cell of cells.values()) cell.length = 0 },
    add(item: T, x: number, z: number, far: number) {
      for (let i = to(x - far); i <= to(x + far); i++) for (let k = to(z - far); k <= to(z + far); k++) {
        const cell = cells.get(key(i, k))
        if (cell) cell.push(item)
        else cells.set(key(i, k), [item])
      }
    },
    at: (x: number, z: number): readonly T[] => cells.get(key(to(x), to(z))) ?? [],
    /** Calls with those of all squares within so far; one that lies over several comes more than once. */
    near(x: number, z: number, far: number, act: (item: T) => void) {
      for (let i = to(x - far); i <= to(x + far); i++) for (let k = to(z - far); k <= to(z + far); k++) cells.get(key(i, k))?.forEach(act)
    },
  }
}

const [box, size, middle, up, place] = [new Box3(), new Vector3(), new Vector3(), new Vector3(), new Matrix4()]

/** A shape at a place, as an upright box; null for what is no box, or nothing at all. */
function boxOf(mesh: Mesh, world: Matrix4, metre: number): LabSolid | null {
  const { geometry } = mesh
  if (!geometry.boundingBox) geometry.computeBoundingBox()
  const e = world.elements
  up.set(e[4]!, e[5]!, e[6]!)
  const tall = up.length()
  if (Math.abs(up.y) < UPRIGHT * tall) {
    box.copy(geometry.boundingBox!).applyMatrix4(world)
    box.getSize(size)
    box.getCenter(middle)
    if (!Number.isFinite(size.x + size.y + size.z + middle.x + middle.z)) return null
    if (landscape(mesh, size.x, size.z, metre)) return null
    return { x: middle.x, z: middle.z, halfX: size.x / 2, halfZ: size.z / 2, cos: 1, sin: 0, low: box.min.y, high: box.max.y, of: mesh, flat: false }
  }
  const [alongX, alongZ] = [Math.hypot(e[0]!, e[2]!), Math.hypot(e[8]!, e[10]!)]
  geometry.boundingBox!.getSize(size)
  geometry.boundingBox!.getCenter(middle).applyMatrix4(world)
  const [halfX, halfZ, half] = [(size.x * alongX) / 2, (size.z * alongZ) / 2, (size.y * tall) / 2]
  if (!Number.isFinite(halfX + halfZ + half + middle.x + middle.z) || !(alongX > 0)) return null
  if (landscape(mesh, 2 * halfX, 2 * halfZ, metre)) return null
  return { x: middle.x, z: middle.z, halfX, halfZ, cos: e[0]! / alongX, sin: -e[2]! / alongX, low: middle.y - half, high: middle.y + half, of: mesh, flat: FLAT.has(geometry.type) }
}
const landscape = (mesh: Mesh, x: number, z: number, metre: number) => Math.min(x, z) > WIDE * metre && mesh.geometry.attributes.position!.count > PLAIN

const thin = (s: LabSolid, metre: number) => s.high <= s.low || (Math.min(s.halfX, s.halfZ) < (BLADE / 2) * metre && s.high - s.low < WAIST * metre)

/** How far a place is from a box, seen from above; 0 inside it. */
function offBox(s: LabSolid, x: number, z: number): number {
  const [dx, dz] = [x - s.x, z - s.z]
  return Math.hypot(Math.max(0, Math.abs(dx * s.cos - dz * s.sin) - s.halfX), Math.max(0, Math.abs(dx * s.sin + dz * s.cos) - s.halfZ))
}

/** The tops of things that are not as flat as their box, a cone or a rock, by their own faces; null where a place is beside them. */
function roofsOf() {
  const known = new WeakMap<Object3D, ReturnType<typeof topsOf>>()
  return (s: LabSolid, x: number, z: number): number | null => {
    if (s.flat) return offBox(s, x, z) === 0 ? s.high : null
    const mesh = s.of as InstancedMesh
    // Of one of many copies only its box is known.
    if (mesh.isInstancedMesh || offBox(s, x, z) > 0) return null
    if (!known.has(mesh)) known.set(mesh, topsOf())
    return known.get(mesh)!(mesh, x, z)
  }
}

interface Walker { of: LabMovers; i: number; x: number; z: number }
/** One that moves, as it was last seen; `still` is for how long it has not moved, in seconds. */
interface Moving { solid: LabSolid; runX: number; runZ: number; still: number }

export function solidsOf(scene: Scene): LabSolids {
  const shares = scene.userData as LabSceneShares
  if (shares.solids) return shares.solids
  const footing = footingOf(scene)
  const roofOf = roofsOf()
  const metreOf = () => shares.metre ?? shares.land?.metre ?? 1
  let things: ReturnType<typeof squaresOf<LabSolid>> | null = null
  let walkers: ReturnType<typeof squaresOf<Walker>> | null = null
  const groups: Walker[][] = []
  /** Half of the widest of those who go about. */
  let widest = 0
  let [looked, told] = [NaN, NaN]
  /** What the page moves, or the world of the scene: where it is now and how fast it goes. */
  const moving = new Map<Mesh, Moving>()
  /** The boxes of each thing as it was last seen: most never change, and those that do not are not worked out again. */
  const known = new Map<Object3D, { world: Matrix4; geometry: unknown; count: number; version: number; solids: LabSolid[]; seen: number }>()
  let looks = 0
  /** How often what stands still was found to be another. */
  let changes = 0
  function boxesOf(mesh: InstancedMesh, metre: number): LabSolid[] {
    if (!mesh.isInstancedMesh) return [boxOf(mesh, mesh.matrixWorld, metre)].filter((s): s is LabSolid => !!s)
    return Array.from({ length: Math.min(COPIES, mesh.count) }, (_v, i) => {
      mesh.getMatrixAt(i, place)
      const solid = boxOf(mesh, place.premultiply(mesh.matrixWorld), metre)
      if (solid) solid.copy = i
      return solid
    }).filter((s): s is LabSolid => !!s)
  }
  /** Where one that moves has got to since the last time. */
  function follow(mesh: Mesh, one: Moving, dt: number, metre: number) {
    const now = mesh.visible && mesh.parent ? boxOf(mesh, mesh.matrixWorld, metre) : null
    if (!now) return moving.delete(mesh)
    const { solid } = one
    if (dt > 0) Object.assign(one, { runX: (now.x - solid.x) / dt, runZ: (now.z - solid.z) / dt })
    one.still = now.x === solid.x && now.z === solid.z && now.high === solid.high ? one.still + dt : 0
    one.solid = now
    return false
  }
  /** Looks at one thing; true where it is not as it was. */
  function meet(mesh: InstancedMesh, metre: number): boolean {
    if (moving.has(mesh)) return false
    const [count, version] = mesh.isInstancedMesh ? [mesh.count, mesh.instanceMatrix.version] : [1, 0]
    const was = known.get(mesh)
    if (was && was.geometry === mesh.geometry && was.count === count && was.version === version && was.world.equals(mesh.matrixWorld)) {
      was.seen = looks
      return false
    }
    if (was && !mesh.isInstancedMesh && was.solids[0] && was.geometry === mesh.geometry && moving.size < FOLLOWED) {
      // It is a moving one from here on, and no longer among those that stand.
      moving.set(mesh, { solid: was.solids[0], runX: 0, runZ: 0, still: 0 })
      return known.delete(mesh)
    }
    known.set(mesh, { world: mesh.matrixWorld.clone(), geometry: mesh.geometry, count, version, solids: boxesOf(mesh, metre), seen: looks })
    return true
  }
  function look() {
    const metre = metreOf()
    looks++
    let changed = !things
    scene.updateMatrixWorld()
    const own = footing.own()
    for (const [mesh, { still }] of moving) if (still > STILL) moving.delete(mesh)
    const visit = (o: Object3D) => {
      if (!o.visible || noThing(o)) return
      const mesh = o as InstancedMesh
      if (mesh.isMesh && mesh !== own && mesh.geometry?.attributes?.position && !seenThrough(mesh) && meet(mesh, metre)) changed = true
      o.children.forEach(visit)
    }
    scene.children.forEach(visit)
    for (const [mesh, { seen }] of known) if (seen !== looks) { known.delete(mesh); changed = true }
    if (!changed) return
    changes++
    things = squaresOf(SQUARE * metre)
    for (const { solids } of known.values()) for (const s of solids) if (!thin(s, metre)) things.add(s, s.x, s.z, Math.hypot(s.halfX, s.halfZ))
  }
  /** Whether it is no box for its size, and not for having none. */
  function landscapeOf(mesh: Mesh): boolean {
    if ((mesh as InstancedMesh).isInstancedMesh) return false
    box.copy(mesh.geometry.boundingBox!).applyMatrix4(mesh.matrixWorld).getSize(size)
    return Number.isFinite(size.x + size.y + size.z) && landscape(mesh, size.x, size.z, metreOf())
  }
  /** Whether a house of the city stands there: its real walls, which are no box. */
  function inCity(x: number, z: number, room: number, foot: number): boolean {
    const { city } = shares
    if (!city) return false
    const step = STEP * metreOf()
    // Where no house is, the top is that of the city's ground, and beyond the city that is no one's.
    const stands = (px: number, pz: number) => { const top = city.topAt(px, pz); return top > foot + step && top > (city.ground.heightAt(px, pz) ?? top) + step }
    if (stands(x, z)) return true
    for (let k = 0; k < ROUND; k++) if (stands(x + room * Math.cos((k / ROUND) * Math.PI * 2), z + room * Math.sin((k / ROUND) * Math.PI * 2))) return true
    return false
  }
  const inWay = (s: LabSolid, x: number, z: number, room: number, over: number, top: number) => s.high > over && s.low < top && offBox(s, x, z) < room
  return (shares.solids = {
    fresh(time) {
      if (time === told) return
      const [dt, metre] = [time - told, metreOf()]
      told = time
      for (const [mesh, one] of moving) {
        mesh.updateWorldMatrix(true, false)
        follow(mesh, one, dt, metre)
      }
      if (!(Math.abs(time - looked) < LOOKS)) { looked = time; look() }
      walkers ??= squaresOf<Walker>(STEPS * metre)
      walkers.clear()
      for (const group of groups) for (const one of group) {
        const at = one.of.at(one.i)
        if (!at) continue
        ;[one.x, one.z] = [at.x, at.z]
        walkers.add(one, at.x, at.z, 0)
      }
    },
    at(x, z, room, foot, tall) {
      if (!things) look()
      const [over, top] = [foot + STEP * metreOf(), foot + tall]
      let met = false
      things!.near(x, z, room, (s) => { met ||= inWay(s, x, z, room, over, top) })
      if (!met) for (const { solid } of moving.values()) if (inWay(solid, x, z, room, over, top)) return true
      return met || inCity(x, z, room, foot) || !!shares.land?.stands?.(x, z, room) || !!shares.city?.trunk?.(x, z, room)
    },
    rise(x, z, ground, foot) {
      if (!things) look()
      const over = Math.max(foot, ground) + STEP * metreOf()
      let high = ground
      for (const s of things!.at(x, z)) if (s.flat && s.high <= over && s.high > high && offBox(s, x, z) === 0) high = s.high
      return high
    },
    topAt(x, z, from = Infinity) {
      if (!things) look()
      const [ground, house] = [footing(x, z), shares.city?.topAt(x, z) ?? -Infinity]
      let high = house <= from ? Math.max(ground, house) : ground
      const over = (s: LabSolid) => {
        if (s.high <= high || s.low > from) return
        const top = roofOf(s, x, z)
        if (top !== null && top <= from && top > high) high = top
      }
      things!.at(x, z).forEach(over)
      for (const { solid } of moving.values()) over(solid)
      return high
    },
    within(x, y, z) {
      if (!things) look()
      const holds = (s: LabSolid) => y > s.low && y < s.high && y < (roofOf(s, x, z) ?? -Infinity)
      if (things!.at(x, z).some(holds)) return true
      for (const { solid } of moving.values()) if (holds(solid)) return true
      const { city } = shares
      return !!city && y < city.topAt(x, z) && y > city.ground.heightAt(x, z)
    },
    each(to) {
      if (!things) look()
      for (const { solids } of known.values()) for (const s of solids) if (!thin(s, metreOf())) to(s)
    },
    get changed() { return changes },
    boxes(x, z, far, to) {
      if (!things) look()
      things!.near(x, z, far, (s) => { if (offBox(s, x, z) < far) to(s) })
    },
    wide() {
      if (!things) look()
      const own = footing.own()
      const uneven = [...known].filter(([o, { solids, count }]) => count > 0 && !solids.length && landscapeOf(o as Mesh)).map(([o]) => o as Mesh)
      return own ? [own, ...uneven] : uneven
    },
    movers(to) { for (const [mesh, { solid }] of moving) to(mesh, solid) },
    comes(x, z, room, foot, tall) {
      let [fastest, found] = [CREEPS * metreOf(), null as LabComing | null]
      for (const { solid, runX, runZ } of moving.values()) {
        const speed = Math.hypot(runX, runZ)
        if (speed > fastest && inWay(solid, x, z, room, foot, foot + tall)) { fastest = speed; found = { x: solid.x, z: solid.z, runX, runZ, bulk: 4 * solid.halfX * solid.halfZ * (solid.high - solid.low) } }
      }
      return found
    },
    stir() { told = NaN },
    join(movers) {
      groups.push(Array.from({ length: movers.count }, (_v, i) => ({ of: movers, i, x: 0, z: 0 })))
      widest = Math.max(widest, movers.room)
    },
    near(x, z, far, to) { walkers?.near(x, z, far + widest, (w) => { if (Math.hypot(w.x - x, w.z - z) < far + w.of.room) to(w.x, w.z, w.of.room, w.of, w.i) }) },
  })
}
