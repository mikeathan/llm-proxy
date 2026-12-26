import { BoxGeometry, CircleGeometry, Color, DodecahedronGeometry, Euler, Fog, Group, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, PlaneGeometry, Quaternion, Vector3, type BufferGeometry } from 'three'
import type { LabStage } from '../types/lab'
import type { CityPlan, CityStyle, LabCityBuilding, LabCityOptions } from '../types/labCity'
import { invent, randomOf } from './city/invent'
import { lookOf, tableOf } from './city/look'
import { carsOf, treesOf } from './city/moving'
import { flatOf, gridOf, insideRing, ribbonsOf, shapeOf, solidsOf } from './city/shapes'

// A city for any scene of the Lab (ADR-0192): fx.city(stage, options). It is a real one when the page found the place the experiment names and handed its map to
// the frame (labCity), and an invented one otherwise; both are the same plain plan, drawn and changed in the same way. All that a scene may want of it is here:
// its buildings and streets as numbers, the height at a place, and ways to harm, lower, colour and shake it. It works in metres inside and in the scene's units
// outside.

const STYLES: readonly CityStyle[] = ['modern', 'old', 'low']
const GROUND = '#6f6d68'
/** Beyond this harm a building comes down. */
const FALLS = 0.45
const RUBBLE = 4
const MOST_RUBBLE = 6000
const SHADOW_MAP = 4096
/** What lies flat is a little one above the other, in metres. */
const LEVEL = { ground: -0.1, green: 0.02, pavement: 0.12, water: 0.2, street: 0.32 }

const share = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : usual)
const amount = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : usual)

/** The square alone, for a city beside a sea or on a ground of the scene's own: nothing of it stands outside. */
function squareOf(plan: CityPlan): CityPlan {
  const within = (x: number, z: number) => Math.abs(x) <= plan.half && Math.abs(z) <= plan.half
  const all = (ring: readonly number[]) => ring.every((_v, i) => i % 2 === 1 || within(ring[i]!, ring[i + 1]!))
  const roads = plan.roads.flatMap(({ width, line }) => {
    const runs: number[][] = [[]]
    for (let i = 0; i < line.length; i += 2) {
      if (within(line[i]!, line[i + 1]!)) runs[runs.length - 1]!.push(line[i]!, line[i + 1]!)
      else runs.push([])
    }
    return runs.filter((run) => run.length > 2).map((run) => ({ width, line: run }))
  })
  return { ...plan, roads, parts: plan.parts.filter((p) => all(p.rings[0]!)), green: plan.green.filter((a) => all(a[0]!)), water: plan.water.filter((a) => all(a[0]!)) }
}

interface Fall { from: number; to: number; age: number; takes: number; leanX: number; leanZ: number }

function city(stage: LabStage, options: LabCityOptions = {}) {
  const given = (globalThis as { labCity?: CityPlan }).labCity
  const real = !!options.place && !!given
  const seed = Math.floor(amount(options.seed, 7))
  const random = randomOf(seed + 1000)
  const style = STYLES.includes(options.style!) ? options.style! : 'modern'
  const open = options.ground !== false
  const whole = real ? given : invent({ style, tallest: options.tallest ? amount(options.tallest, 190) : undefined, park: share(options.park, 0.07), river: !!options.river, seed })
  const plan = open ? whole : squareOf(whole)
  const size = amount(options.size, 150)
  const metre = size / (2 * plan.half)
  const root = new Group()
  root.scale.setScalar(metre)
  stage.scene.add(root)

  const solids = solidsOf(plan.parts)
  const table = tableOf(solids.length)
  const air = (stage.scene.userData.air as { top: Color; horizon: Color } | undefined) ?? { top: new Color('#2a68b8'), horizon: new Color('#bcd6e8') }
  const look = lookOf(table, air)
  look.night.value = share(options.night, 0)
  // The camera is framed by what may be asked for; the rest of the city goes on behind it.
  const within = (s: { x: number; z: number }) => Math.abs(s.x) < plan.half && Math.abs(s.z) < plan.half
  const usual = solids.filter(within).map((s) => s.height).sort((a, b) => b - a)[Math.floor(solids.length / 60)] ?? 20
  const walls = new Mesh(shapeOf(solids), look.walls)
  walls.customDepthMaterial = look.shadow
  walls.castShadow = walls.receiveShadow = true
  walls.frustumCulled = false
  walls.userData = { shadowed: true, backdrop: true, low: (on: boolean) => { look.low.value = on ? 1 : 0 } }
  root.add(walls)
  const frame = new Mesh(new BoxGeometry(plan.half * 2, usual, plan.half * 2).translate(0, usual / 2, 0), new MeshStandardMaterial({ colorWrite: false, depthWrite: false }))
  frame.userData.shadowed = true
  root.add(frame)

  const lay = (geometry: BufferGeometry, color: string, roughness = 0.95) => {
    const mesh = new Mesh(geometry, new MeshStandardMaterial({ color, roughness }))
    mesh.receiveShadow = true
    // Plain and flat as it is: streets and parks on a coarse grid would be gone.
    mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
    root.add(mesh)
  }
  lay((open ? new CircleGeometry(plan.half * 40, 64) : new PlaneGeometry(plan.half * 2, plan.half * 2)).rotateX(-Math.PI / 2).translate(0, LEVEL.ground, 0), GROUND)
  lay(flatOf(plan.green, LEVEL.green), '#55693a')
  lay(ribbonsOf(plan.roads.filter((r) => r.width >= 8), 6, LEVEL.pavement), '#8f8c85')
  lay(flatOf(plan.water, LEVEL.water), '#2b4c5c', 0.12)
  lay(ribbonsOf(plan.roads, 0, LEVEL.street), '#3b3d40')
  if (open && share(options.haze, 0.5) > 0 && !stage.scene.fog) stage.scene.fog = new Fog(air.horizon, size * 0.6, size * (0.9 + 0.55 / share(options.haze, 0.5)))

  const grid = gridOf<number>(50)
  const buildings: LabCityBuilding[] = []
  solids.forEach((s, index) => {
    if (!within(s)) return
    buildings.push({ x: s.x * metre, z: s.z * metre, width: s.width * metre, depth: s.depth * metre, height: s.height * metre, turn: s.turn, harm: 0, stands: s.height * metre, index })
  })
  const known = new Map(buildings.map((b) => [b.index, b]))
  solids.forEach((s, i) => { for (const part of s.parts) grid.add(i, part.rings[0]!) })
  const inside = (part: { rings: number[][] }, x: number, z: number) => insideRing(part.rings[0]!, x, z) && !part.rings.slice(1).some((hole) => insideRing(hole, x, z))
  const topAt = (x: number, z: number) => {
    let top = 0
    for (const i of grid.at(x, z)) {
      const gone = known.has(i) ? solids[i]!.height - known.get(i)!.stands / metre : 0
      for (const part of solids[i]!.parts) if (part.height - gone > top && inside(part, x, z)) top = part.height - gone
    }
    return top
  }
  const cars = carsOf(plan, share(options.traffic, 0.5), random)
  const trees = treesOf(plan, (x, z) => topAt(x, z) > 0, random)
  const rubble = new InstancedMesh(new DodecahedronGeometry(1, 0), new MeshStandardMaterial({ roughness: 1 }), Math.min(MOST_RUBBLE, buildings.length * RUBBLE))
  for (const mesh of [...cars.meshes, ...trees.meshes, rubble]) {
    mesh.frustumCulled = false
    mesh.castShadow = mesh.receiveShadow = true
    mesh.userData = { shadowed: true, backdrop: true }
    root.add(mesh)
  }
  const [m, q, none, stone] = [new Matrix4(), new Quaternion(), new Matrix4().makeScale(0, 0, 0), new Color()]
  const clean = () => { for (let i = 0; i < rubble.count; i++) rubble.setMatrixAt(i, none); rubble.visible = false }
  for (let i = 0; i < rubble.count; i++) rubble.setColorAt(i, stone.set(['#7d756b', '#5e5850', '#8f877b', '#4a453f', '#7a5646'][i % 5]!))
  clean()

  const falling = new Map<LabCityBuilding, Fall>()
  const show = (b: LabCityBuilding, leanX = 0, leanZ = 0) => table.set(b.index, b.harm, b.stands / b.height, leanX, leanZ)
  const own = new Map(buildings.map((b, k) => [b, k]))
  function pile(b: LabCityBuilding, grown: number) {
    const k = own.get(b)!
    const s = solids[b.index]!
    for (let r = 0; r < RUBBLE && k * RUBBLE + r < rubble.count; r++) {
      const [a, off] = [r * 2.4 + k, Math.sqrt((r + 0.5) / RUBBLE) * 0.6]
      const big = grown * Math.min(9, 2.2 + s.height * 0.05) * (0.7 + 0.3 * Math.sin(r * 5 + k))
      m.compose(new Vector3(s.x + Math.cos(a) * off * s.width, big * 0.2, s.z + Math.sin(a) * off * s.depth), q.setFromEuler(new Euler(a, a * 2, r)), new Vector3(big, big * 0.5, big * 0.8))
      rubble.setMatrixAt(k * RUBBLE + r, m)
    }
    // Until something has fallen, none of it is drawn at all.
    rubble.visible = rubble.instanceMatrix.needsUpdate = true
  }
  function fall(dt: number) {
    for (const [b, f] of falling) {
      f.age += dt
      const t = Math.min(1, f.age / f.takes)
      b.stands = f.from + (f.to - f.from) * t * t
      show(b, f.leanX * t * t, f.leanZ * t * t)
      pile(b, t)
      if (t >= 1) falling.delete(b)
    }
  }

  // The stage fits its shadow to the scene; the lift that keeps a surface from shading itself goes by the size of the shadow's own dots, or it eats every small one.
  let aimed = false
  stage.onFrame((dt) => {
    const shadow = stage.sun?.shadow
    if (!aimed && shadow) {
      aimed = true
      shadow.mapSize.set(SHADOW_MAP, SHADOW_MAP)
      shadow.map?.dispose()
      shadow.map = null
      shadow.normalBias = ((shadow.camera.right - shadow.camera.left) / SHADOW_MAP) * 1.5
    }
    cars.drive(dt)
    fall(dt)
  })

  /** Sets one building at once: how harmed it is, how much of its height stands, and a colour of the scene's own (null for its own again). */
  function change(b: LabCityBuilding, to: { harm?: number; height?: number; color?: string | number | null }) {
    if (!known.has(b?.index)) return
    falling.delete(b)
    if (to.harm !== undefined) b.harm = share(to.harm, b.harm)
    if (to.height !== undefined) b.stands = Math.max(0, Math.min(b.height, Number(to.height) || 0))
    if (to.color !== undefined) table.tint(b.index, to.color === null ? null : new Color(to.color))
    show(b)
  }
  /** Harms all that stands within a distance of a place, less the farther off; what is hit hard comes down as time goes on. Gives back what was newly harmed. */
  function hit(x: number, z: number, radius: number, power = 1, reach = Math.max(radius, size / 2)) {
    const force = (px: number, pz: number) => { const d = Math.hypot(px - x, pz - z); return d > radius ? 0 : power * (1 - 0.75 * Math.min(1, d / reach)) }
    const now: LabCityBuilding[] = []
    for (const b of buildings) {
      const luck = (own.get(b)! * 0.618034) % 1
      const hard = Math.min(1, force(b.x, b.z) * (0.85 + 0.3 * luck))
      if (hard <= b.harm + 0.02) continue
      b.harm = hard
      now.push(b)
      if (hard > FALLS) {
        const left = b.height * (hard > 0.8 ? 0.04 : hard > 0.6 ? 0.18 + 0.3 * luck : 0.6 + 0.35 * luck)
        const [dx, dz] = [b.x - x, b.z - z]
        const lean = (0.03 + 0.14 * ((own.get(b)! * 0.37) % 1)) / (Math.hypot(dx, dz) || 1)
        if (left < b.stands) falling.set(b, { from: b.stands, to: left, age: 0, takes: 0.8 + (b.height / metre) * 0.02, leanX: dx * lean, leanZ: dz * lean })
      }
      if (!falling.has(b)) show(b)
    }
    if (now.length) {
      cars.strike((px, pz) => force(px * metre, pz * metre) > 0.35)
      trees.strike((px, pz) => force(px * metre, pz * metre) > 0.4)
    }
    return now
  }

  const long = (r: { line: number[] }) => {
    const l = r.line
    return Math.hypot(l[l.length - 2]! - l[0]!, l[l.length - 1]! - l[1]!)
  }
  const roads = plan.roads.map((r) => ({ width: r.width * metre, points: Array.from({ length: r.line.length / 2 }, (_v, i) => [r.line[2 * i]! * metre, r.line[2 * i + 1]! * metre] as [number, number]) }))
  return {
    group: root, real, size, metre, buildings, roads, hit, change,
    /** How dark it is, 0 to 1: the windows light up. The light of the scene is the scene's own. */
    get night() { return look.night.value },
    set night(v: number) { look.night.value = share(v, 0) },
    /** How far what is 100 metres high is moved just now, in the scene's units: for a quake or a storm, at every step. */
    sway(x: number, z: number) { look.sway.value.set((Number(x) || 0) / metre, (Number(z) || 0) / metre) },
    heightAt: (x: number, z: number) => topAt(x / metre, z / metre) * metre,
    /** One of the longest streets near the middle, for a camera at eye height or for something that goes along it. */
    street(k = 0) {
      const near = plan.roads.filter((r) => r.width >= 8 && Math.hypot(r.line[0]!, r.line[1]!) < plan.half * 1.8).sort((a, b) => long(b) * b.width - long(a) * a.width)
      const line = near[Math.abs(Math.floor(k)) % (near.length || 1)]?.line ?? [-plan.half / 2, 0, plan.half / 2, 0]
      const inner = Array.from({ length: line.length / 2 }, (_v, i) => [line[2 * i]!, line[2 * i + 1]!] as const).filter(([x, z]) => Math.max(Math.abs(x), Math.abs(z)) < plan.half * 0.8)
      const [a, b] = inner.length > 1 ? [inner[0]!, inner[inner.length - 1]!] : [[line[0]!, line[1]!], [line[line.length - 2]!, line[line.length - 1]!]]
      return { from: [a![0]! * metre, 0, a![1]! * metre], to: [b![0]! * metre, 0, b![1]! * metre] }
    },
    reset() {
      falling.clear()
      table.clear()
      look.sway.value.set(0, 0)
      for (const b of buildings) { b.harm = 0; b.stands = b.height }
      cars.reset()
      trees.reset()
      clean()
    },
  }
}

Object.assign((globalThis as unknown as { fx: object }).fx, { city })
