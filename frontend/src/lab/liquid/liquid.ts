import { ruinsOf } from '../events/ruin'
import { fieldOf } from '../field/field'
import { BufferAttribute, Color, Mesh, MeshStandardMaterial, PlaneGeometry } from 'three'
import type { LabSceneShares, LabStage } from '../../types/lab'
import type { LabStanding } from '../../types/lab/physics'
import type { LabLiquid, LabLiquidOptions, LabLiquidSource, LabPourOptions, LabThickFelt } from '../../types/lab/liquid'
import { HEAT_GLSL } from '../looks/heat'
import { thickFlow } from './flow'
import { KINDS } from './kinds'
import { strandOf } from './strand'
import { noisePicture } from '../looks/noise'
import { particles } from '../looks/particles'
import { isSmall } from '../small'
import { footingOf } from '../field/footing'
import { solidsOf } from '../field/solids'
import type { LabSolid } from '../../types/lab/solids'

// Thick liquids for the Lab's stage (ADR-0197): fx.liquid(stage, options). Lava, molten metal, mud, oil, honey or slime that comes out where the page says, finds
// its own way over whatever ground there is, and hardens where it is hot. The page writes no blobs of its own.

const CELLS = { full: 176, few: 112 } as const
const SIZE = 40
/** Seconds a flow may be let run ahead, and in what steps: longer than those of a picture, which nobody sees. */
const LONGEST = 60
const AHEAD = 1 / 30
/** What is thinner than this share of a usual stream is not drawn, and what is not there lies so far under the ground, which rounds its edge. */
const THINNEST = 0.1
const SUNK = 0.35
/** Ground is burnt in squares of so many cells, so often in seconds. */
const BLOCK = 4
const EVERY = 0.4
const BURNS = 0.35
/** Steam where it meets water: puffs a second at most, and their size for a scene of size 1. */
const STEAMS = 14
const STEAM = 0.014
/** As heavy as this, in kilograms a cubic metre, and as deep as this share of a usual stream, it knocks trees over. */
const FELLS = 1500
const FELLS_DEEP = 0.4
/** A house comes down in what is so many metres deep, and sooner in what runs fast. */
const WRECKS = 5
/** A block whose foot is no higher over the ground than this share of the square is in its way. */
const OVERHANGS = 0.004
/** How fast a strand falls where the scene has no gravity of its own, for a size of 1, and how much wider than itself it lands. */
const FALLS = 0.5
const LANDS = 1.8

const VERTEX = `
attribute vec4 thick; attribute float shines; varying vec4 vThick; varying float vShines; varying vec3 vPlace; varying vec3 vUpward;`
const FRAGMENT = `
uniform sampler2D grain; uniform float wide; uniform float time; uniform float hot; uniform float thinnest;
varying vec4 vThick; varying float vShines; varying vec3 vPlace; varying vec3 vUpward;
${HEAT_GLSL}
// The skin goes with the flow, for a moment at a time: two of them take turns, so that neither is seen to start again.
vec4 skinAt(vec2 p, vec2 runs, float often) {
  const float TURN = 2.5; float t = time / TURN; vec2 phase = fract(vec2(t, t + 0.5));
  vec4 a = texture2D(grain, (p - runs * TURN * (phase.x - 0.5)) * often), b = texture2D(grain, (p - runs * TURN * (phase.y - 0.5)) * often + 0.43);
  return mix(a, b, abs(phase.x * 2.0 - 1.0));
}`
const PAINT = `#include <color_fragment>
  // On a steep side the pattern goes down it, and is not drawn out into threads.
  vec2 onto = (vPlace.xz - vUpward.xz * vPlace.y * 0.8) / wide;
  vec2 runs = vThick.yz / wide;
  vec4 skin = skinAt(onto, runs, 2.1), fine = skinAt(onto, runs, 7.3);
  if (vThick.x < thinnest * (0.4 + 1.6 * fine.g)) discard;
  float hardened = vThick.w;
  float plate = skin.r * 0.6 + fine.r * 0.4;
  float crack = 1.0 - smoothstep(0.0, 0.035 + 0.12 * vShines, abs(plate - 0.5));
  float open = smoothstep(0.5, 1.15, vShines + (fine.g - 0.5) * 1.1 + (skin.g - 0.5) * 0.7);
  float glows = hot * vShines * max(open, crack * smoothstep(0.03, 0.4, vShines) * 0.9);
  diffuseColor.rgb *= mix(1.0, 0.55 + 0.9 * fine.g, hot > 0.5 ? 1.0 : 0.25) * ownColour(glows);
  diffuseColor.a = mix(diffuseColor.a, 1.0, smoothstep(0.0, 1.0, vThick.x));`
const BEND = `#include <normal_fragment_maps>
  float rough = hot > 0.5 ? 0.9 + 1.2 * hardened : 0.12;
  normal = normalize(normal + mat3(viewMatrix) * vec3(skin.b + fine.b - 1.0, 0.0, skin.a + fine.a - 1.0) * rough);`
const SHINE = `#include <emissivemap_fragment>
  totalEmissiveRadiance += heatColour(glows);`

/** How many of its places a look for steam goes through at the most: hot liquid far from any water would else be searched whole at every picture. */
const SEARCHED = 400

const share = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : usual)

/** How high the houses of a city, and the boxes of the page, stand at each point of a square grid. */
function housesOn(city: LabSceneShares['city'], tall: Float32Array, n: number, size: number, boxes: readonly LabStanding[]) {
  tall.fill(0)
  const cell = size / (n - 1)
  const at = (v: number) => (v + size / 2) / cell
  for (const b of [...(city?.standing ?? []), ...boxes]) {
    const reach = Math.hypot(b.width, b.depth) / 2
    const [cos, sin] = [Math.cos(b.turn), Math.sin(b.turn)]
    for (let k = Math.max(0, Math.ceil(at(b.z - reach))); k <= Math.min(n - 1, at(b.z + reach)); k++) for (let a = Math.max(0, Math.ceil(at(b.x - reach))); a <= Math.min(n - 1, at(b.x + reach)); a++) {
      const [dx, dz] = [a * cell - size / 2 - b.x, k * cell - size / 2 - b.z]
      if (Math.abs(dx * cos - dz * sin) <= b.width / 2 && Math.abs(dx * sin + dz * cos) <= b.depth / 2) tall[k * n + a] = Math.max(tall[k * n + a]!, b.height)
    }
  }
}

export function liquid(stage: LabStage, given: LabLiquidOptions = {}): LabLiquid {
  const options = given ?? {}
  const shares = stage.scene.userData as LabSceneShares
  const kind = KINDS[options.kind as keyof typeof KINDS] ?? KINDS.lava
  const size = share(options.size, 0) || shares.land?.size || SIZE
  const n = Math.max(24, Math.min(256, Math.round(share(options.cells, 0) || (isSmall() ? CELLS.few : CELLS.full))))
  const [footing, solids] = [footingOf(stage.scene), solidsOf(stage.scene)]
  const bare = typeof options.ground === 'function' ? options.ground : footing
  /** It goes round what stands of a city, and over what has come down. */
  const tall = new Float32Array(n * n)
  const point = (v: number) => Math.round(((v + size / 2) / size) * (n - 1))
  const ground = (x: number, z: number) => bare(x, z) + tall[point(z) * n + point(x)]!
  /** The walls and blocks a page has set on the ground: what hangs over it lets the liquid through below, and what is hollow or round may be what holds it. */
  function boxesOf(): LabStanding[] {
    const found: LabStanding[] = []
    solids.each((s: LabSolid) => {
      const y = bare(s.x, s.z)
      if ((s.of as Mesh).geometry.type !== 'BoxGeometry' || !(s.low < y + OVERHANGS * size) || !(s.high > y)) return
      found.push({ x: s.x, z: s.z, width: 2 * s.halfX, depth: 2 * s.halfZ, height: s.high - y, turn: Math.atan2(s.sin, s.cos) })
    })
    return found
  }
  housesOn(shares.city, tall, n, size, boxesOf())
  let met = solids.changed
  const cools = share(options.cools, kind.cools)
  const flow = thickFlow({ size, cells: n, ground, speed: share(options.speed, kind.speed), stands: share(options.stands, kind.stands), cools })
  const waterAt = (x: number, z: number) => shares.water?.(x, z) ?? shares.sea?.(x, z)
  flow.wet = (x, z, y) => { const water = waterAt(x, z); return !!water && water.depth > 0 && water.top > y }

  const geometry = new PlaneGeometry(size, size, n - 1, n - 1).rotateX(-Math.PI / 2)
  const at = geometry.attributes.position as BufferAttribute
  const normal = geometry.attributes.normal as BufferAttribute
  const thick = new BufferAttribute(new Float32Array(n * n * 4), 4)
  const shines = new BufferAttribute(new Float32Array(n * n), 1)
  geometry.setAttribute('thick', thick)
  geometry.setAttribute('shines', shines)
  const uniforms = { grain: { value: noisePicture() }, wide: { value: size / 4 }, time: { value: 0 }, hot: { value: cools ? 1 : 0 }, thinnest: { value: THINNEST } }
  const material = new MeshStandardMaterial({
    color: new Color(options.color ?? kind.color), roughness: kind.roughness, metalness: 0, transparent: kind.opacity < 1, opacity: kind.opacity,
    // It lies on a ground that is drawn with other squares than its own.
    polygonOffset: true, polygonOffsetFactor: -2, polygonOffsetUnits: -24,
  })
  material.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', `#include <common>${VERTEX}`).replace('#include <begin_vertex>', '#include <begin_vertex>\nvThick = thick; vShines = shines; vPlace = position; vUpward = normal;')
    s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>${FRAGMENT}`).replace('#include <color_fragment>', PAINT).replace('#include <normal_fragment_maps>', BEND).replace('#include <emissivemap_fragment>', SHINE)
  }
  material.customProgramCacheKey = () => 'lab-liquid'
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  mesh.receiveShadow = true
  // It throws no shadow: the part of it that is not drawn would.
  mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
  stage.scene.add(mesh)

  const total = new Float32Array(n * n)
  /** What it is drawn on: a house in its way is no hill. */
  const base = new Float32Array(n * n)
  const measure = () => { for (let i = 0; i < base.length; i++) { const y = tall[i]! > 0 ? bare(flow.xOf(i), flow.zOf(i)) : flow.ground[i]!; base[i] = Number.isFinite(y) ? y : 0 } }
  const { depth, rock, heat, usual, cell } = flow
  /** Between two of its points a round ground stands higher than the sheet, which would be lost in it: so much. */
  const rise = new Float32Array(n * n)
  function rises() {
    measure()
    const y = base
    for (let i = n; i < y.length - n; i++) {
      const [a, b] = [2 * y[i]! - y[i - 1]! - y[i + 1]!, 2 * y[i]! - y[i - n]! - y[i + n]!]
      rise[i] = Math.min(usual, Math.max(0, a, b) / 4)
    }
  }
  rises()
  const standing = () => shares.city?.standing.reduce((sum, b) => sum + b.height, 0) ?? 0
  let stood = standing()
  /** Looks at the ground again, with what stands on it. */
  function survey() {
    housesOn(shares.city, tall, n, size, boxesOf())
    met = solids.changed
    stood = standing()
    flow.survey()
    rises()
  }
  /** Whether anything of it is hot enough to burn, until it is drawn anew. */
  let hot: boolean | null = null
  function draw() {
    hot = null
    // Rounded a little, so that its edge does not follow the squares.
    for (let i = 0; i < total.length; i++) {
      const x = i % n
      if (x === 0 || x === n - 1 || i < n || i >= n * (n - 1)) { total[i] = 0; continue }
      const own = (j: number) => depth[j]! + rock[j]!
      total[i] = own(i) * 0.4 + (own(i - 1) + own(i + 1) + own(i - n) + own(i + n)) * 0.15
    }
    for (let i = 0; i < total.length; i++) {
      const all = total[i]!
      const over = all / usual
      // What has come over a wall or a block lies on it.
      at.setY(i, base[i]! + (depth[i]! + rock[i]! > 0 ? tall[i]! : 0) + rise[i]! + all - SUNK * usual * Math.max(0, 1 - over * 3))
      thick.setXYZW(i, over, flow.runX[i]!, flow.runZ[i]!, all > 0 ? rock[i]! / (rock[i]! + depth[i]! + 1e-9) : 0)
      // A dry point beside the flow is as hot, or the edge would be dark.
      let warm = heat[i]!
      if (!(depth[i]! + rock[i]! > 0) && all > 0) warm = Math.max(heat[i - 1]!, heat[i + 1]!, heat[i - n]!, heat[i + n]!)
      shines.setX(i, warm)
    }
    const y = at.array as Float32Array
    for (let k = 1; k < n - 1; k++) for (let a = 1; a < n - 1; a++) {
      const i = k * n + a
      const [dx, dz] = [(y[3 * i + 4]! - y[3 * i - 2]!) / (2 * cell), (y[3 * (i + n) + 1]! - y[3 * (i - n) + 1]!) / (2 * cell)]
      const long = 1 / Math.hypot(dx, 1, dz)
      normal.setXYZ(i, -dx * long, long, -dz * long)
    }
    for (const a of [at, normal, thick, shines]) a.needsUpdate = true
  }

  // ---- what it does to what is there

  const blocks = Math.ceil(n / BLOCK)
  let burnt = new Uint8Array(blocks * blocks)
  const heavy = kind.dense >= FELLS
  function reachLand() {
    const land = shares.land
    if (!land || (!cools && !heavy)) return
    for (let i = 0; i < depth.length; i++) {
      if (cools ? heat[i]! < BURNS || depth[i]! < THINNEST * usual : depth[i]! < FELLS_DEEP * usual || !(flow.runX[i] || flow.runZ[i])) continue
      const block = Math.floor(i / n / BLOCK) * blocks + Math.floor((i % n) / BLOCK)
      if (burnt[block]) continue
      burnt[block] = 1
      if (cools) {
        // Lit before the ground is blackened: nothing catches on what is black already.
        shares.field?.ignite(flow.xOf(i), flow.zOf(i))
        land.burn?.(flow.xOf(i), flow.zOf(i), BLOCK * cell * 1.3)
      }
      else land.fell?.(flow.xOf(i), flow.zOf(i), BLOCK * cell * 1.1, flow.runX[i]!, flow.runZ[i]!)
    }
  }
  /** What a house of the city has borne of it so far. */
  let borne = new Map<number, number>()
  function reachCity() {
    const { city, metre = 1 } = shares
    if (!city) return
    if (Math.abs(standing() - stood) > 1e-6) survey()
    if (!heavy) return
    city.standing.forEach((b, k) => {
      if (!(b.height > 0) || !over(b.x, b.z)) return
      let [deep, fast, x, z] = [0, 0, 0, 0]
      const [w, d] = [b.width / 2 + cell, b.depth / 2 + cell]
      const [cos, sin] = [Math.cos(b.turn), Math.sin(b.turn)]
      for (const [u, v] of [[w, 0], [-w, 0], [0, d], [0, -d]] as const) {
        const [px, pz] = [b.x + u * cos + v * sin, b.z - u * sin + v * cos]
        const i = flow.indexOf(px, pz)
        if (!over(px, pz) || depth[i]! <= deep) continue
        ;[deep, fast, x, z] = [depth[i]!, Math.hypot(flow.runX[i]!, flow.runZ[i]!), px, pz]
      }
      const power = Math.min(1, (deep / metre / WRECKS) * (0.6 + fast / metre / 10))
      if (power < 0.1 || power < (borne.get(k) ?? 0) + 0.08) return
      borne.set(k, power)
      // From the side it came: the house leans away from it. Only this one is hit.
      const far = Math.hypot(x - b.x, z - b.z) || 1
      const near = 0.05 * metre
      // As water brings one down: a thick liquid is no blast.
      city.wash(k, b.x + ((x - b.x) / far) * near, b.z + ((z - b.z) / far) * near, power)
    })
  }
  // Made at once: the first of it would hold the picture up.
  const steam = cools ? particles(stage, { kind: 'smoke', max: 400 }) : null
  let looked = 0
  /** Some of the places where it is hot and wet, another few each time. */
  function hiss(dt: number) {
    if (!steam || !(shares.water ?? shares.sea)) return
    const most = Math.max(1, Math.round(STEAMS * dt))
    if (Math.random() > STEAMS * dt) return
    let made = 0
    for (let tries = 0; tries < SEARCHED && made < most; tries++) {
      looked = (looked + 7919) % depth.length
      if (heat[looked]! < BURNS || depth[looked]! <= 0) continue
      const [x, z] = [flow.xOf(looked), flow.zOf(looked)]
      const water = waterAt(x, z)
      if (!water?.depth || water.top < flow.ground[looked]! + rock[looked]!) continue
      steam.emit({ position: [x, water.top, z], velocity: [0, size * 0.03, 0], count: 2, spread: cell, scatter: size * 0.006, size: size * STEAM, life: 3.5, grow: 2.5, color: '#e6ecee', opacity: 0.5 })
      made++
    }
  }

  let since = 0
  let dug = shares.land?.dug ?? 0
  // ---- what is poured from a height

  const poured: { given: LabLiquidSource & { from?: number }; into: LabLiquidSource; strand: ReturnType<typeof strandOf> }[] = []
  const strandColour = material.color
  const dropOf = (p: (typeof poured)[number]) => (p.given.from ?? 0) - bare(p.given.x, p.given.z) - total[flow.indexOf(p.given.x, p.given.z)]!
  const falls = () => shares.gravity || FALLS * size
  function feed(p: (typeof poured)[number], lands: boolean) {
    const { x, z, radius } = p.given
    Object.assign(p.into, { x, z, radius: radius * LANDS, rate: lands ? p.given.rate : 0 })
  }
  function pourOn(dt: number, time: number) {
    for (const p of poured) {
      const { given, strand } = p
      const high = dropOf(p)
      const lands = strand.step(dt, given.rate > 0, high, falls())
      // What still falls after it was shut is only drawn.
      feed(p, lands && given.rate > 0)
      strand.draw(given.x, given.from ?? 0, given.z, high, given.radius * Math.min(1.5, Math.max(0.5, Math.sqrt(given.rate > 0 ? given.rate : 1))), falls(), time)
    }
  }
  function source(x: number, z: number, settings: LabPourOptions = {}) {
    const { from, ...rest } = settings
    if (typeof from !== 'number' || !Number.isFinite(from)) return flow.source(x, z, rest)
    const into = flow.source(x, z, { ...rest, rate: 0 })
    const given = { x, z, from, radius: share(rest.radius, 0) || size * 0.012, rate: rest.rate ?? 1 }
    const strand = strandOf(kind, strandColour, cools > 0)
    stage.scene.add(strand.mesh)
    poured.push({ given, into, strand })
    return given
  }

  const over = (x: number, z: number) => Math.abs(x) <= size / 2 && Math.abs(z) <= size / 2
  /** The flow gives all that is new a heat; of a kind that never hardens it means nothing. */
  const warmth = (i: number) => (cools ? heat[i]! : 0)
  const felt = (x: number, z: number): LabThickFelt | null => {
    if (!over(x, z)) return null
    const i = flow.indexOf(x, z)
    if (!(depth[i]! + rock[i]! > THINNEST * usual)) return null
    const floor = flow.ground[i]! + rock[i]!
    return { top: floor + depth[i]!, floor, depth: Math.max(depth[i]!, rock[i]! * 1e-3), runX: flow.runX[i]!, runZ: flow.runZ[i]!, heat: warmth(i), dense: kind.dense }
  }
  ;(shares.liquids ??= []).push(felt)
  // What is hot enough to burn is feared as fire is.
  if (cools) ruinsOf(stage)
  if (cools) fieldOf(stage).add({
    // Asked for by every loose thing in turn: looked for once for each drawing of the flow.
    burning: () => (hot ??= depth.some((d, i) => d > THINNEST * usual && warmth(i) >= BURNS)),
    fire(x, z, within) {
      for (const [u, v] of [[0, 0], [1, 0], [-1, 0], [0, 1], [0, -1]] as const) {
        const [px, pz] = [x + u * within, z + v * within]
        if (over(px, pz) && depth[flow.indexOf(px, pz)]! > THINNEST * usual && warmth(flow.indexOf(px, pz)) >= BURNS) return { x: px, z: pz }
      }
      return null
    },
  })

  // The city may be made after it.
  let towns = !!shares.city
  stage.onFrame((dt, time) => {
    uniforms.time.value = time
    pourOn(dt, time)
    if (!!shares.city !== towns) { towns = !towns; survey() }
    // It fills a hole that is dug in its way.
    const holes = shares.land?.dug ?? 0
    solids.fresh(time)
    const other = holes !== dug || solids.changed !== met
    if (other) { dug = holes; survey() }
    const changed = flow.advance(dt)
    if (changed) hiss(dt)
    if (changed || other) draw()
    since += dt
    if (since < EVERY) return
    since = 0
    reachLand()
    reachCity()
  })
  draw()

  const from = (x: number, z: number, of: (i: number) => number) => (over(x, z) ? of(flow.indexOf(x, z)) : 0)
  return {
    mesh,
    source,
    pour(x, z, radius, deep) { flow.pour(x, z, radius, deep); draw() },
    run(seconds) {
      for (const p of poured) { p.strand.full(p.given.rate > 0); feed(p, true) }
      for (let left = Math.min(LONGEST, share(seconds, 0)); left > 1e-9; left -= AHEAD) flow.advance(AHEAD, AHEAD)
      reachLand()
      reachCity()
      draw()
      pourOn(0, uniforms.time.value)
    },
    depthAt: (x, z) => from(x, z, (i) => depth[i]! + rock[i]!),
    heightAt: (x, z) => (over(x, z) ? from(x, z, (i) => flow.ground[i]! + depth[i]! + rock[i]!) : bare(x, z)),
    heatAt: (x, z) => from(x, z, warmth),
    /** Drawn at once, since a paused stage does not call for the next step. */
    reset() {
      flow.reset()
      survey()
      steam?.clear()
      borne = new Map()
      for (const p of poured) { p.strand.reset(); p.strand.mesh.visible = false; p.into.rate = 0 }
      burnt = new Uint8Array(blocks * blocks)
      since = 0
      draw()
    },
  }
}
