import { ruinsOf } from '../events/ruin'
import { fieldOf } from '../field/field'
import { floodedLand } from '../water/washaway'
import { wildfireOf } from './wildfire'
import { BufferAttribute, Box3, BoxGeometry, BufferGeometry, Float32BufferAttribute, Group, type InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, Object3D, type PerspectiveCamera, Vector3, DoubleSide } from 'three'
import type { LabSceneSetting, LabSceneShares, LabStage } from '../../types/lab'
import type { LabLandForm, LabLandOptions, LabLandPatch, LabLandPlan } from '../../types/lab/land'
import { isBackdrop } from '../camera/framing'
import { grounded } from '../stage/tones'
import { distanceOf, hazeOver } from '../sky/haze'
import { CLIMATES, climateOf, NEVER } from './climates'
import { FORMS, formShape, riverCurrent, shoreOf, summitOf } from './forms'
import { patchRadius } from './patches'
import { plantsOf } from './plants'
import { reliefOf } from './relief'
import { bedOf } from './road/bed'
import { isSmall } from '../small'
import { settleOf } from './settle'
import { soilOf, woodsOf } from './soil'
import { seedOf } from '../city/invent'
import { landUseOf } from './use'

// The land round any scene of the Lab (ADR-0195): fx.land(stage, options). A model writes its subject; what lies round it to the horizon, which it wrote as a
// bare sheet, is one call. A city stands on the same land (city.ts). The middle is the page's own: it says how high it is, and nothing grows on its things.

export const AROUND = ['plain', 'hills', 'mountains', 'sea'] as const
const SIZE = 40
/** The tallest of its own accord, in metres, and as a share of a small scene. */
const TREE = 8
const TREE_SHARE = 0.13
/** An island of the sea as wide as this, in units, is a whole one of some kilometres: with trees as high as elsewhere it read as a rock a few hundred metres
 * across (the owner's volcanic coast, 2026-12-29). */
const [WIDE_ISLE, ISLE_TREE] = [200, 3]
/** On a tropical one they are smaller still: jungle covers it all, and at the size of other trees it was a garden of shrubs. */
const JUNGLE_TREE = 2.6
/** The sky of a scene that gave only its light. */
const LIT: Partial<Record<LabSceneSetting['light'], object>> = {
  sunset: { top: '#3d5286', horizon: '#eda471', sunColor: '#ffb27a', clouds: 0.5, stars: 0 },
  night: { top: '#060b1a', horizon: '#1c2940', sunColor: '#b4c4ff', clouds: 0.2, stars: 0.8 },
  space: { top: '#000000', horizon: '#050506', sunColor: '#ffffff', clouds: 0, stars: 1 },
}
/** The forms that are land in the sea, with water all round. */
const ISLES: readonly LabLandForm[] = ['island', 'great-island', 'volcano', 'archipelago']
const AIR = { clear: 1.4, fades: 7 }
/** Squares along each side in which it is marked where the page's things stand, over so many sizes; a thing wider than this share of the scene is a floor. */
const MARKS = 96
/** The shore of an island is looked for this many ways round, in so many steps out from the middle; after so many of them in water it has ended. */
const [SHORE_WAYS, SHORE_STEPS, SHORE_GAP] = [72, 50, 9]
/** What stands so high over a city's ground is a house and no kerb, in metres. */
const HOUSE = 1
/** In metres: a road keeps so far from water the page filled. */
const SHORE_CLEAR = 30
const MARKED = 1.4
/** A scale that is so many times another is another. */
const OTHER_SCALE = 1.3
const FLOOR = 0.7
const COPIES = 3000

const share = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : usual)
const amount = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : usual)

/** The patches a page asked for that are some, the first of them only: each is planted anew. */
const PATCHES = 12
function patchesOf(given: unknown): LabLandPatch[] {
  if (!Array.isArray(given)) return []
  return (given as LabLandPatch[]).filter((p) => !!p && Number.isFinite(p.x) && Number.isFinite(p.z) && amount(p.radius, 0) > 0).slice(0, PATCHES)
    .map((p) => ({ ...p, density: share(p.density, 0.7) }))
}

/** The ground under a field of rocks is bare stone, with a ragged edge; a colour of the page's own wins. */
function stonyPaint(paint: LabLandOptions['paint'], outcrops: readonly LabLandPatch[], rock: string, seed: number): LabLandOptions['paint'] {
  if (!outcrops.length) return paint
  const stony = (x: number, z: number) => outcrops.some((p) => Math.hypot(x - p.x, z - p.z) < patchRadius(p, Math.atan2(z - p.z, x - p.x), seed))
  return (x, z) => paint?.(x, z) ?? (stony(x, z) ? rock : null)
}

/** Where snow lies, in sizes: as said, or as low as the mountains of a form have it where the climate has snow at all. */
const snowlineOf = (climate: number, said?: number, form?: number) => said ?? (form !== undefined && climate < NEVER ? Math.min(climate, form) : climate)

/** The opening view is kept free of trees: up to what the camera looks at, but no farther than so many tree heights, and so wide, as a share of a
 * tree's height and of how far off it is. */
const [OPEN_FAR, OPEN_CROWN, OPEN_WIDE] = [5, 0.4, 0.12]
/** Whether something as high as a tree would stand between the camera and what it looks at, as the scene opens. It is asked where things are planted, and not as the
 * camera moves: a tree that is there stays. */
function beforeView(camera: Object3D, target: Vector3, root: Object3D, tall: number, heightAt: (x: number, z: number) => number) {
  const from = root.worldToLocal(new Vector3().setFromMatrixPosition(camera.matrixWorld))
  const to = root.worldToLocal(target.clone()).sub(from)
  const long = Math.hypot(to.x, to.z)
  const far = Math.min(OPEN_FAR * tall, long)
  return (x: number, z: number) => {
    if (!(long > 0)) return false
    const along = ((x - from.x) * to.x + (z - from.z) * to.z) / long
    if (along < -OPEN_CROWN * tall || along > far) return false
    const off = Math.abs((x - from.x) * to.z - (z - from.z) * to.x) / long
    return off < OPEN_CROWN * tall + OPEN_WIDE * Math.max(0, along) && from.y + (to.y * along) / long < heightAt(x, z) + tall * 1.2
  }
}

/** Marks where the page's own things stand, so that nothing grows through them. */
function marksOf(scene: Object3D, root: Object3D, size: number) {
  const marks = new Uint8Array(MARKS * MARKS)
  const wide = size * MARKED
  const to = (v: number) => Math.floor(((v + wide / 2) / wide) * MARKS)
  const [box, place, back] = [new Box3(), new Matrix4(), new Matrix4().copy(root.matrixWorld).invert()]
  const mark = (geometry: Mesh['geometry'], world: Matrix4) => {
    if (!geometry.boundingBox) geometry.computeBoundingBox()
    box.copy(geometry.boundingBox!).applyMatrix4(place.multiplyMatrices(back, world))
    if (!(box.max.x - box.min.x < FLOOR * size) || !(box.max.z - box.min.z < FLOOR * size)) return
    for (let k = Math.max(0, to(box.min.z)); k <= Math.min(MARKS - 1, to(box.max.z)); k++) for (let i = Math.max(0, to(box.min.x)); i <= Math.min(MARKS - 1, to(box.max.x)); i++) marks[k * MARKS + i] = 1
  }
  const world = new Matrix4()
  const visit = (o: Object3D) => {
    if (isBackdrop(o) || !o.visible) return
    const mesh = o as InstancedMesh
    if (mesh.isMesh && mesh.geometry?.attributes?.position) {
      if (!mesh.isInstancedMesh) mark(mesh.geometry, mesh.matrixWorld)
      else for (let i = 0; i < Math.min(COPIES, mesh.count); i++) { mesh.getMatrixAt(i, world); mark(mesh.geometry, world.premultiply(mesh.matrixWorld)) }
    }
    o.children.forEach(visit)
  }
  scene.updateMatrixWorld()
  visit(scene)
  const { city } = scene.userData as LabSceneShares
  return (x: number, z: number, room: number) => {
    // A city is no thing of the page's, and may be wider than what counts as one.
    if (city && root.position.lengthSq() === 0 && !city.ground.open && Math.max(Math.abs(x), Math.abs(z)) < city.ground.half + room) return true
    for (let k = Math.max(0, to(z - room)); k <= Math.min(MARKS - 1, to(z + room)); k++) for (let i = Math.max(0, to(x - room)); i <= Math.min(MARKS - 1, to(x + room)); i++) if (marks[k * MARKS + i]) return true
    return false
  }
}

/** The outline of an island: how far its land reaches each way round its middle, and its highest place. It is what the camera fills the picture with; the box
 * round it would have corners far out over the water, and left the island small. Small islands lie off it and are not counted: only the land joined to the middle. */
function shorePoints(size: number, level: number, heightAt: (x: number, z: number) => number): number[] {
  const out: number[] = []
  let top = [0, -Infinity, 0]
  for (let k = 0; k < SHORE_WAYS; k++) {
    const [cos, sin] = [Math.cos((k / SHORE_WAYS) * Math.PI * 2), Math.sin((k / SHORE_WAYS) * Math.PI * 2)]
    let shore = 0
    let wet = 0
    for (let step = 0; step <= SHORE_STEPS && wet < SHORE_GAP; step++) {
      const far = (step / SHORE_STEPS / 2) * size
      const [x, z] = [cos * far, sin * far]
      const y = heightAt(x, z)
      if (y <= level) wet++
      else [wet, shore] = [0, far]
      if (y > top[1]!) top = [x, y, z]
    }
    if (shore) out.push(cos * shore, level, sin * shore)
  }
  return out.length ? [...out, ...top] : []
}

/** The lowest and the highest of the square, looked at so many times each way: the middle alone says nothing of a mountain beside it. */
const LOOKS = 24
function heightsOf(size: number, heightAt: (x: number, z: number) => number): [number, number] {
  let [low, high] = [Infinity, -Infinity]
  for (let i = -LOOKS; i <= LOOKS; i++) for (let k = -LOOKS; k <= LOOKS; k++) {
    const y = heightAt((i / LOOKS) * size * 0.4, (k / LOOKS) * size * 0.4)
    low = Math.min(low, y)
    high = Math.max(high, y)
  }
  return [Math.max(0, low), Math.max(0, high)]
}
/** What a scene of nothing but land is framed by: the middle of its square, from its lowest to its highest ground. */
const frameBox = (size: number, treeHeight: number, [low, high]: [number, number]) => new BoxGeometry(size * 0.8, high - low + treeHeight, size * 0.8).translate(0, (low + high + treeHeight) / 2, 0)

/** The land itself, for fx.land and for the city: made at once, and planted with the first picture, when the page has set up what it stands. */
export function landOf(stage: LabStage, plan: LabLandPlan) {
  const { scene } = stage
  const shares = scene.userData as LabSceneShares
  const few = isSmall()
  const woods = woodsOf(plan.size, plan.seed, plan.trees * CLIMATES[plan.climate].grows)
  let use = landUseOf(plan)
  let settled = settleOf(plan, use)
  const wooded = (x: number, z: number) => (plan.allows(x, z) && use.builtOn(x, z) === null && settled.builtAt(x, z) < 0.1 && Math.max(Math.abs(x), Math.abs(z)) > plan.size * 0.5 ? woods(x, z) : 0)
  const soil = soilOf(plan, few, wooded, settled, use)
  let plants = plantsOf(plan, few, woods, settled, use)
  let { stands } = plants
  plan.parent.add(soil.mesh, stands.group)
  // The mesh is there from the start, for a mesh and material made in the middle of a picture upset the textures of others; only its shape comes later. It is
  // not hidden meanwhile (a triangle of no size shows nothing): what warms the pictures up hides again what it found hidden (stage/warm.ts).
  const none = new BufferGeometry()
  for (const name of ['position', 'normal', 'color']) none.setAttribute(name, new BufferAttribute(new Float32Array(9), 3))
  const road = new Mesh(none, new MeshStandardMaterial({ vertexColors: true, roughness: 0.95, side: DoubleSide, polygonOffset: true, polygonOffsetFactor: -2, polygonOffsetUnits: -8 }))
  road.receiveShadow = true
  road.userData = { shadowed: true, backdrop: true, low: () => {} }
  plan.parent.add(road)
  const bed = bedOf(soil.heightAt, () => plan.metre)
  /** The scale of a land is guessed where none was said. What the page made after it, such as a city, may say it: all that people and time have put on the land is
   * then worked out anew, or its roads were as wide as ten streets of the city. Only before anything is planted. */
  function rescale(metre: number) {
    plan.treeHeight *= metre / plan.metre
    plan.metre = metre
    use = landUseOf(plan)
    settled = settleOf(plan, use)
    soil.settle(wooded, settled, use, metre)
    stands.group.removeFromParent()
    stands.dispose()
    plants = plantsOf(plan, few, woods, settled, use)
    stands = plants.stands
    plan.parent.add(stands.group)
  }
  /** The triangles of its bridges, and a count for those who keep a picture of the ground: it is another once its roads lie on it. */
  let decks: Uint32Array = new Uint32Array(0)
  let paved = 0
  /** Laid with the first picture, as the planting is: only then is it known what the page built, and where a city's streets end. */
  function pave(taken: (x: number, z: number, room: number) => boolean) {
    // Nor through water the page filled: a lake behind a dam, a tank. Nor close by it: a lake spreads through its hollow a picture or two from now.
    const { water } = shares
    // The water is asked first: a place's height costs far more, and most lands have no water that flows at all.
    const under = (x: number, z: number) => (water!(x, z)?.depth ?? 0) > 0 && soil.heightAt(x, z) > (plan.level ?? -Infinity)
    const clear = SHORE_CLEAR * (shares.metre ?? plan.metre)
    const flooded = (x: number, z: number) => [-clear, 0, clear].some((dx) => [-clear, 0, clear].some((dz) => under(x + dx, z + dz)))
    const { city } = shares
    const built = city ? (x: number, z: number) => city.topAt(x, z) - city.ground.heightAt(x, z) > HOUSE * plan.metre : undefined
    const roads = settled.roads(soil, water ? (x, z, room) => taken(x, z, room) || flooded(x, z) : taken, city?.streetEnds() ?? [], built)
    if (!roads) return
    road.geometry.dispose()
    road.geometry = roads.geometry
    bed.lay(roads)
    decks = roads.decks
    paved = 1
  }
  let planted = false
  /** Where the page's things stand as something asks first, such as a herd that begins among them: kept, so that it begins there again. */
  let taken: ReturnType<typeof marksOf> | null = null
  const marked = () => (taken ??= marksOf(scene, plan.parent, plan.size))
  /** What was struck before anything stood there: it is struck once it is planted. */
  let early: Parameters<typeof plants.burn>[] = []
  const scorch = (...where: Parameters<typeof plants.burn>) => {
    if (!planted) early.push(where)
    plants.burn(...where)
  }
  /** Those who chose their places before anything grew, and choose again once it has. */
  const waiting: (() => void)[] = []
  const before = scene.onBeforeRender
  scene.onBeforeRender = function (...drawn) {
    before.apply(this, drawn)
    if (drawn[2] !== (stage.camera as unknown)) return
    if (!planted) {
      planted = true
      const said = shares.metre
      if (plan.guessed && said && Math.abs(Math.log(said / plan.metre)) > Math.log(OTHER_SCALE)) {
        rescale(said)
        plan.guessed(said)
      }
      // Marked anew: a page may put its things in place with its first step.
      const marks = marksOf(scene, plan.parent, plan.size)
      pave(marks)
      const hides = beforeView(drawn[2] as unknown as Object3D, stage.controls.target, plan.parent, plan.treeHeight, soil.heightAt)
      plants.plant({ ...soil, banked: (x, z) => bed.heightAt(x, z) > soil.heightAt(x, z) }, (x, z, room) => marks(x, z, room) || hides(x, z))
      for (const where of early) plants.burn(...where)
      early = []
      for (const run of waiting.splice(0)) run()
    }
    stands.sort(drawn[2] as unknown as PerspectiveCamera, stage.controls.target, plan.parent, shares.pace ?? 1)
  }
  // The ground swings by so many metres at 100 m of height while a quake says so, and is soon still again.
  let quake = 0
  if (stands.group.children.length || settled.any || plan.guessed) stage.onFrame((dt, time) => { stands.blow(time, shares.wind, quake); quake = quake > 0.01 ? quake * Math.exp(-4 * dt) : 0 })
  return {
    mesh: soil.mesh,
    net: soil.net,
    heightAt: bed.heightAt,
    decks: () => (decks.length ? { geometry: road.geometry, index: decks } : null),
    taken: (x: number, z: number, room: number) => marked()(x, z, room),
    get dug() { return soil.dug + paved },
    grade: soil.grade,
    cover: (x: number, z: number) => (bed.on(x, z) ? 'paved' as const : soil.cover(x, z)),
    get plants() { return stands.count },
    burn(x: number, z: number, radius: number, power = 1, open?: (x: number, z: number) => boolean) {
      if (!(radius > 0) || !Number.isFinite(x + z + radius + power)) return
      soil.burn(x, z, radius, power, open)
      scorch(x, z, radius, power, open)
    },
    shake(metres: number) { quake = metres },
    fell: (...at: Parameters<typeof plants.fell>) => plants.fell(...at),
    one: (x: number, z: number) => plants.one(x, z),
    wash: (...at: Parameters<typeof plants.wash>) => plants.wash(...at),
    stands: (x: number, z: number, room: number) => plants.standsAt(x, z, room),
    lake: (x: number, z: number) => use.wetAt(x, z),
    roots: plants.roots,
    planted(run: () => void) { if (!planted) waiting.push(run) },
    eachTree: (to: (x: number, z: number) => void) => plants.eachTree(to),
    /** Burns the ground at a place without harm to what stands there, which the fire sees to. */
    scorch: (x: number, z: number, radius: number) => soil.burn(x, z, radius, 1),
    char: (burnt: (x: number, z: number) => boolean) => plants.char(burnt),
    dig(x: number, z: number, radius: number, depth: number) {
      if (!(radius > 0) || !Number.isFinite(x + z + radius + depth)) return
      bed.dug(x, z, radius, () => soil.dig(x, z, radius, depth))
      scorch(x, z, radius * 2.4, 1.4)
    },
    reset() { early = []; soil.reset(); bed.reset(); stands.reset() },
  }
}

/** Called by a scene without a sky of its own, which is made to suit the land. */
type Sky = (stage: LabStage, options: object) => unknown

export function land(stage: LabStage, sky: Sky, given: LabLandOptions = {}) {
  const options = given ?? {}
  const { scene } = stage
  const shares = scene.userData as LabSceneShares
  const size = amount(options.size, SIZE)
  const seed = seedOf(options.seed) % 1000
  const said = typeof options.level === 'number' && Number.isFinite(options.level) ? options.level : null
  // A height of the page's own wins over a form.
  const form = typeof options.height === 'function' ? undefined : FORMS.find((f) => f === options.form)
  const shape = form ? formShape(form, size, said ?? 0, seed, amount(options.peak, 0) || undefined, options) : null
  const around = AROUND.find((a) => a === options.around) ?? shape?.around ?? 'hills'
  const climate = climateOf(options.climate)
  const level = said ?? ((shape && !shape.dry) || around === 'sea' ? 0 : null)
  const [woods, outcrops] = [patchesOf(options.woods), patchesOf(options.outcrops)]
  const root = new Group()
  root.userData.yields = true
  scene.add(root)
  const metre = shares.metre
  const usual = shape && around === 'sea' && size >= WIDE_ISLE ? (CLIMATES[climate].lush ? JUNGLE_TREE : ISLE_TREE) : Math.min(TREE, TREE_SHARE * size)
  let treeHeight = amount(options.treeHeight, metre ? TREE * metre : usual)
  const { clear } = options
  // Land with villages is lived in: it has a lake or two and woods of its own, where none are said. A form and a coast have their own shape.
  const lived = share(options.villages, 0) > 0 && level === null && !shape
  const burns = () => wildfireOf(stage, { size, level, treeHeight, bare: ['desert', 'snow', 'volcanic', 'moon', 'mars'].includes(climate), heightAt: made.heightAt, eachTree: made.eachTree, scorch: made.scorch, char: made.char })
  const made = landOf(stage, {
    guessed: metre || amount(options.treeHeight, 0) ? undefined : (said) => { treeHeight = TREE * said; fire = burns() },
    size, level, climate, seed, treeHeight, fine: form === 'great-island', wild: !!shape, isle: ISLES.includes(form!), woods, outcrops, snowline: snowlineOf(CLIMATES[climate].snowline, amount(options.snow, 0) / size || undefined, shape?.snow), town: 0, villages: share(options.villages, 0), lakes: level === null && !shape ? share(options.lakes, lived ? 0.35 : 0) : 0, forests: share(options.forests, lived ? 0.4 : 0), metre: treeHeight / TREE, scale: 1, parent: root, paint: stonyPaint(options.paint, outcrops, String(options.colors?.rock ?? CLIMATES[climate].rock), seed), colors: grounded(options.colors ?? {}),
    height: reliefOf({ size, height: shape?.height ?? (typeof options.height === 'function' ? options.height : undefined), level, around, seed, pits: CLIMATES[climate].pits ?? 0, dunes: CLIMATES[climate].dunes, beyond: shape?.beyond, endless: shape?.endless }),
    trees: share(options.trees, 0.5), rocks: share(options.rocks, 0.4), grass: share(options.grass, 0.6),
    allows: (x, z) => !(typeof clear === 'function' && clear(x, z)),
  })
  const scaled = amount(options.treeHeight, 0) / TREE || undefined
  let fire = burns()
  // What a blast or a crater has blackened has nothing left for a fire: it would else run back over it. Its rim is only scorched.
  const burn = (x: number, z: number, radius: number, power = 1, open?: (x: number, z: number) => boolean) => {
    made.burn(x, z, radius, power, open)
    if (power >= 0.5) fire.spent(x, z, radius * 0.75, open)
  }
  const dig = (x: number, z: number, radius: number, depth: number) => {
    made.dig(x, z, radius, depth)
    fire.spent(x, z, radius * 1.8)
  }
  const flooded = floodedLand(shares, { wash: made.wash, get metre() { return treeHeight / TREE } })
  /** As it was made: what grows stands again, as open to a flood that still runs as before. */
  const reset = () => { fire.reset(); made.reset(); flooded.dry!() }
  shares.land = { cover: made.cover, decks: made.decks, reset, grade: made.grade, stands: made.stands, roots: made.roots, lake: made.lake, planted: made.planted, ignite: (x, z) => fire.ignite(x, z), current: form === 'river' ? riverCurrent(size, seed, treeHeight / TREE) : undefined, size, level, get metre() { return treeHeight / TREE }, scaled, taken: made.taken, get dug() { return made.dug }, heightAt: made.heightAt, burn, crater: (x, z, radius) => { dig(x, z, radius, radius * 0.32) }, fell: made.fell, wash: made.wash, one: made.one }
  // The page's own houses on this ground are part of the world too: what burns beside them takes them.
  ruinsOf(stage)
  fieldOf(stage).add(flooded)
  fieldOf(stage).add({
    // Without heat nothing of the land catches: what a city does to the land round it, it does itself.
    react: ({ x, z, radius, heat, hidden }) => { if (heat) burn(x, z, Math.min(radius, heat), 1, hidden && ((px, pz) => !hidden(px, pz))) },
    dig: (x, z, radius) => { dig(x, z, radius, radius * 0.32); return true },
    ignite: (x, z) => { fire.ignite(x, z) },
    fire: (x, z, within) => fire.near(x, z, within),
    burning: () => fire.burning > 0,
    shake: made.shake,
    scorched: (x, z) => fire.scorched(x, z),
  })
  // A scene of nothing but its land is framed by this; where the page has a thing of its own, that is. It is no mesh: nothing draws it, points at it or lies under it.
  // An island in the sea is framed by its shores and its summit, not by the square of water it lies in.
  const shore = form === 'island' || form === 'volcano' || form === 'great-island' ? shorePoints(size, level ?? 0, made.heightAt) : []
  const geometry = shore.length
    ? new BufferGeometry().setAttribute('position', new Float32BufferAttribute(shore, 3))
: frameBox(size, treeHeight, form ? heightsOf(size, made.heightAt) : [made.heightAt(0, 0), made.heightAt(0, 0)])
  const frame = Object.assign(new Object3D(), { geometry })
  frame.userData = { backdrop: true, frames: true, shore: shore.length > 0 }
  root.add(frame)

  const before = scene.onBeforeRender
  let begun = false
  scene.onBeforeRender = function (...drawn) {
    // A look at the scene from above, for the rain, is not its first picture: taken for one, it left the sky black (weather.ts has no background then).
    if (!begun && drawn[2] === (stage.camera as unknown)) {
      begun = true
      const own = shares.setting
      if (!shares.air && own?.plain) {
        const from = stage.sun ? new Vector3().copy(stage.sun.position).sub(stage.sun.target.position).normalize() : undefined
        sky(stage, { ...(LIT[own.light] ?? CLIMATES[climate].sky), ...(from ? { sun: from } : {}) })
      }
      const far = distanceOf(scene)
      if (!scene.fog && far) hazeOver(scene, root, far, size * AIR.clear, size * AIR.fades)
    }
    before.apply(this, drawn)
  }
  return {
    group: root, size, level, get treeHeight() { return treeHeight },
    /** The highest place, and the radius of the crater there for a volcano. */
    summit: summitOf(form, size, made.heightAt),
    /** Where the land begins, coming in from the edge of the square so far round. */
    shoreAt: (angle: number) => shoreOf(size, level ?? 0, made.heightAt, angle, shape?.inner),
    /** The height of the ground, in the square and beyond it. */
    heightAt: made.heightAt,
    /** Burns the ground and what grows on it, within a distance of a place. */
    burn,
    /** Digs a hole with a rim, and burns what is round it. */
    crater: (x: number, z: number, radius: number, depth = radius * 0.32) => dig(x, z, radius, amount(depth, radius * 0.32)),
    /** Lights a fire at a place: it runs through the woods and grass by itself, with the wind, until nothing is left or rain puts it out. */
    ignite: (x: number, z: number) => fire.ignite(x, z),
    /** How many squares of it burn now; 0 when it is out. */
    get burning() { return fire.burning },
    reset,
  }
}
