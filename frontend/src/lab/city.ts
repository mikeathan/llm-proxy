import { type BufferGeometry, type ColorRepresentation, BoxGeometry, CircleGeometry, Color, Group, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, PlaneGeometry, Quaternion, Vector3 } from 'three'
import type { LabSceneShares, LabStage, LabWaterFelt } from '../types/lab'
import type { LabCityForce, LabLoose, LabStanding } from '../types/lab/physics'
import type { LabNet } from '../types/lab/hills'
import type { CityPlan, CityStyle, CityWaters, LabCityBuilding, LabCityOptions, SlabPlace } from '../types/lab/city'
import { blocksOf, NEAR } from './city/blocks'
import { streetEndsOf } from './city/ends'
import { debrisOf, pieceColour, SLAB, slabsOf } from './city/debris'
import { collapseOf } from './city/collapse'
import { cityDust } from './city/dust'
import { cityFires } from './city/fires'
import { groundOf } from './city/ground'
import { bareWithin, bears, crowdOf, densityOf, cutTo, fitted, liftOf, madeAt, pavedOf, placed } from './city/perch'
import { invent, randomOf, seedOf } from './city/invent'
import { outlineOf } from './land/outline'
import { lookOf, tableOf } from './city/look'
import { treesOf } from './city/trees'
import { CAR_ROOM, carsOf } from './city/street/cars'
import { folkOf } from './city/street/folk'
import { fieldOf, wrecksTo } from './field/field'
import { floodedCity } from './water/washaway'
import { ruinsOf } from './events/ruin'
import type { LabCause, LabHidden, LabReactor } from '../types/lab/field'
import { pathsOf } from './city/parks'
import { pave, streetsOf } from './city/streets'
import { isSmall } from './small'
import { NET } from './land/soil'
import { decksOf } from './city/hills/decks'
import { drape, drapeAreas } from './city/hills/drape'
import { footOf } from './city/hills/feet'
import { dressedFor } from './city/homes/climate'
import { CLIMATES, climateOf } from './land/climates'
import { groundUnder } from './city/hills/level'
import { footingOf } from './field/footing'
import { solidsOf as thingsOf } from './field/solids'
import { paintOf, areasOf, flatOf, gridOf, insideRing, ribbonsOf, solidsOf } from './city/shapes'
import { shakeOf } from './city/shake'
import { hazeOver, settleHaze } from './sky/haze'
import { noise } from './looks/noise'
import type { LabLandMaker } from '../types/lab/land'
import type { LabHerdMaker } from '../types/lab/life'

// A city for any scene of the Lab (ADR-0192): fx.city(stage, options). It is a real one when the page found the place the experiment names and handed its map to
// the frame (labCity), and an invented one otherwise; both are the same plain plan, drawn and changed in the same way. All that a scene may want of it is here:
// its buildings and streets as numbers, the height at a place, and ways to harm, lower, colour and shake it. It works in metres inside and in the scene's units
// outside.

/** So many houses at most are set alight by one cause. */
const FIRES = 90
/** How tall a tree is, in metres: what hides it has to be about as tall. */
const TREE_TALL = 6
/** So long after its last step a front that a page sends out is taken to have stopped, in seconds, and so many are followed at once. */
const [FRONT_S, FRONTS] = [0.5, 8]
const STYLES: readonly CityStyle[] = ['modern', 'old', 'low']
/** How many metres across an invented city may be. */
const WIDTHS = { least: 200, usual: 1500, most: 4000 }
const GROUND = '#6f6d68'
/** The land beyond the last houses, in halves of the city: where the built ground ends, and where the land begins to rise, which is behind what a
 * blast or a wave of a page sends out over level ground. How high it rises, in halves; a real
 * place has less of it, as nothing is known of its hills. */
const BUILT = 1.7
/** How far out its land is drawn, in metres: a great blast is looked at from tens of kilometres off (strike.ts). */
const AROUND = 150_000
const RISES_FROM = 4.5
const HIGH = { real: 0.15, invented: 0.42 }
/** Beyond this harm a building comes down. */
const FALLS = 0.45
const RUBBLE = 5
/** The first houses to fall have a pile worth the name, so many slabs each, from so many that are kept for them: a house that is broken by hand is looked at. */
const [PILE, PILES] = [12, 720]
const MOST_RUBBLE = { full: 14_000, few: 6000 }
/** Of the large houses that a great blast meets hardest, about so many in a hundred are left as shells. */
const SHELLS = 0.14
/** How burnt a great blast leaves the ground (ground.ts): grey-brown with what fell on it, black in patches. */
const BURIED = 0.8
/** How much farther its front has to have come for that to be worked out again. */
const GROWS = 1.08
/** What is left of a house that is hit hardest, in metres: a stump of its walls, no two alike. */
const STUMP = { least: 1.5, more: 3, share: 0.4 }
/** A crater without a depth of its own: a share of its radius. */
const DEEP = 0.32
/** The people on its pavements, all of them near the camera. */
const FOLK = { many: 170, few: 70 }
const SHADOW_MAP = 4096
/** On a land of the scene's own the ground is levelled under a city: over so much of its size it goes over into what it was, and what is this much higher or
 * lower stays a hillside. */
const [BLENDS, GRADED] = [0.25, 0.08]
/** What lies flat is a little one above the other, in metres. */
const LEVEL = { ground: -0.1, green: 0.02, bare: 0.04, path: 0.07, walk: 0.09, pavement: 0.12, water: 0.2, rails: 0.26, street: 0.32 }
/** From far off those levels are too near each other to tell apart, and a ground of the page's own just under them shows through in stripes: each is drawn this much nearer. */
const NEARER = { ground: 2, green: 4, bare: 4.5, path: 5, pavement: 6, water: 8, rails: 9, street: 10 }
/** The grass of its parks, and how much of that of a drier or colder country shows in it: a park is watered. */
const [GREEN, WATERED] = ['#55693a', 0.3]
const BRIDGE = '#8d8a82'
/** The squares in which the walls of its houses are looked up, in metres. */
const WALLS = 10
/** The air of a city, in its sizes: clear to behind its last house, which stands 0.875 from the middle, and gone some way beyond it. Thick haze begins nearer and ends sooner. */
const AIR = { clear: 1, fades: 3, thicker: 1.5 }
/** How wide what rises over the middle is taken to be for the camera, as a share of the city. */
const RISES = 0.4
/** A picture taller than wide looks down from higher up: from the usual side a city is a thin band across it. */
const TALL_VIEW = new Vector3(0.45, 0.95, 1)

/** How far beside a house a tap still means it, in metres, and how long one burns that was set alight by hand. */
const [TAP_NEAR, TAP_BURNS_S] = [3, 60]
const share = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : usual)
const amount = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : usual)

/** The square alone, for a city beside a sea or on a ground of the scene's own: nothing of it stands outside. */
function squareOf(plan: CityPlan): CityPlan {
  const within = (x: number, z: number) => Math.abs(x) <= plan.half && Math.abs(z) <= plan.half
  const all = (ring: readonly number[]) => ring.every((_v, i) => i % 2 === 1 || within(ring[i]!, ring[i + 1]!))
  return { ...plan, roads: cutTo(plan.roads, within), parts: plan.parts.filter((p) => all(p.rings[0]!)), green: plan.green.filter((a) => all(a[0]!)), yards: (plan.yards ?? []).filter((a) => all(a[0]!)), water: plan.water.filter((a) => all(a[0]!)), ...(plan.bare ? { bare: bareWithin(plan.bare, within) } : {}) }
}

/** Level under the city and its water, and low hills beyond its last house. */
function riseOf(half: number, high: number, seed: number, wet: (x: number, z: number) => boolean) {
  return (x: number, z: number) => {
    const t = wet(x, z) ? 0 : Math.max(0, Math.min(1, (Math.hypot(x, z) / half - RISES_FROM) / 6))
    return LEVEL.ground + (t ? high * half * t * t * (3 - 2 * t) * (0.5 + 0.5 * noise((x / half) * 0.42 + seed, 3.1, (z / half) * 0.42, 4)) * 2 : 0)
  }
}

function city(stage: LabStage, options: LabCityOptions = {}) {
  const given = (globalThis as { labCity?: CityPlan }).labCity
  const real = !!options.place && !!given
  const seed = seedOf(options.seed)
  const random = randomOf(seed + 1000)
  const outline = outlineOf(seed, false, real ? 1 : undefined)
  const style = STYLES.includes(options.style!) ? options.style! : 'modern'
  const open = options.ground !== false
  const shares = stage.scene.userData as LabSceneShares
  const size = amount(options.size, 150)
  // A made-up city is as wide as fits the scale the scene already has, so that its houses, its trees and its water are of one world.
  const declared = shares.metre ?? shares.land?.scaled
  const width = Math.max(WIDTHS.least, Math.min(WIDTHS.most, amount(options.width, declared ? size / declared : WIDTHS.usual)))
  const whole = real ? given : invent({ style, tallest: options.tallest ? amount(options.tallest, 190) : undefined, park: share(options.park, 0.07), river: !!options.river, seed, width })
  // One that a page asks for, or that of the place.
  const climate = climateOf(options.climate ?? whole.climate)
  const square = { ...(open ? whole : squareOf(whole)), climate }
  const metre = size / (2 * square.half)
  const root = new Group()
  root.scale.setScalar(metre)
  root.userData.yields = true
  stage.scene.add(root)
  shares.metre = metre
  /** The water of the scene (fx.water), or what is thick (fx.liquid), which may be made after the city, in metres from its middle and from its street. */
  const waterAt = (x: number, z: number): LabWaterFelt | null => {
    const at = root.position
    const felt = shares.water?.(x * metre + at.x, z * metre + at.z)
    for (const liquid of shares.liquids ?? []) {
      const thick = liquid(x * metre + at.x, z * metre + at.z)
      if (thick && thick.depth > (felt?.depth ?? 0)) return { top: (thick.top - at.y) / metre, land: (thick.floor - at.y) / metre, depth: thick.depth / metre, runX: thick.runX / metre, runZ: thick.runZ / metre, flood: true }
    }
    return felt ? { top: (felt.top - at.y) / metre, land: (felt.land - at.y) / metre, depth: felt.depth / metre, runX: felt.runX / metre, runZ: felt.runZ / metre, flood: felt.flood } : null
  }

  // Only where the page laid its own ground: a city with a ground of its own is the ground.
  const land = open ? undefined : shares.land
  // Water that lies on the land already knows its ground as it was, and reads it again as long as it has not moved.
  const { bed } = shares
  const grade = land && (!bed || bed.fresh) ? land.grade : undefined
  const highOver = (y: number) => (x: number, z: number) => { const h = land!.heightAt(x * metre, z * metre); return h < (land!.level ?? -Infinity) ? -Infinity : (h - y) / metre }
  const fit = (y: number) => (land ? fitted(square, highOver(y)) : square)
  const wanted = land ? solidsOf(square.parts) : []
  const ground = { half: size / 2, blend: size * BLENDS, most: size * GRADED }
  let lift = land ? liftOf(wanted, metre, land.heightAt, land.level) : 0
  grade?.({ ...ground, y: lift })
  let plan = fit(lift)
  if (land && grade && !placed(plan, square)) {
    lift = madeAt(wanted, metre, land.heightAt, land.level)
    grade({ ...ground, y: lift, fill: true })
    plan = fit(lift)
  }
  if (grade) bed?.relay?.()
  root.position.y = lift
  /** The triangles of its ground, for a real place on its own hills. */
  let net: LabNet | undefined
  /** How high the ground of the city lies over its middle, in metres: on the very triangle that is drawn. */
  const rise = (x: number, z: number) => (net ? net.heightAt(x, z) - LEVEL.ground : 0)
  const soil = groundOf(plan.half, rise)
  root.add(soil.group)
  const wet = areasOf(plan.water)
  const landOf = (globalThis as unknown as { fx: { land?: { of?: LabLandMaker } } }).fx.land?.of
  const country = real ? plan.land : undefined
  // A real place lies on its own hills, as far as the heights of its map are known (ADR-0229).
  const under = country && groundUnder(country, plan.half, plan.water, (plan.half * 2) / (NET[isSmall() ? 'few' : 'full'].inside - 1))
  const around = open && landOf ? landOf(stage, {
    size: plan.half * 2, reach: AROUND / (plan.half * 2), level: null, climate, seed: seed % 97, town: country ? plan.half : plan.half * BUILT, scale: metre, parent: root, colors: {}, paint: undefined,
    height: country ? (x: number, z: number) => LEVEL.ground + under!(x, z) : riseOf(plan.half, real ? HIGH.real : HIGH.invented, seed, wet), map: country, flat: plan.flat, ...(country ? { crowded: crowdOf(plan) } : {}), trees: 0.55, rocks: 0.1, grass: 0, treeHeight: 14, fields: 0.9, lakes: share(options.lakes, real ? 0 : 0.6), forests: share(options.forests, 0.5 * Math.min(1, CLIMATES[climate].grows)), parks: 0.5 * Math.min(1, CLIMATES[climate].grows), metre: 1, villages: country ? 0 : 1, suburbs: { seed, half: plan.half, mapped: real, flats: style === 'modern' || real, ...(country ? { dense: densityOf(plan) } : {}) },
    // Round a real city its real country begins at the edge of its square.
    allows: (x, z) => (country ? Math.max(Math.abs(x), Math.abs(z)) > plan.half * 1.03 : Math.hypot(x, z) > plan.half * (BUILT + 0.08) * outline.reach(x, z)) && !wet(x, z), dress: (m: MeshStandardMaterial) => soil.dress(m, 'land'),
  }) : null
  if (country?.rise && around) net = around.net
  const bare = plan.bare
  const decks = net && decksOf({ water: plan.water, roads: [...plan.roads, ...(bare ? [...bare.rails, ...bare.walks] : [])] }, rise)
  /** The same for who goes along its streets, and over its bridges. */
  const way = decks ? (x: number, z: number) => Math.max(rise(x, z), decks.at(x, z)) : rise
  const solids = dressedFor(solidsOf(plan.parts), climate, plan.flat)
  const table = tableOf(solids.length)
  const feet = net && solids.map((s) => footOf(s, rise))
  feet?.forEach((foot, who) => table.foot(who, foot))
  const air = (stage.scene.userData.air as { top: Color; horizon: Color } | undefined) ?? { top: new Color('#2a68b8'), horizon: new Color('#bcd6e8') }
  const look = lookOf(table, air, metre)
  look.night.value = share(options.night, 0)
  // The camera is framed by what may be asked for; the rest of the city goes on behind it.
  const within = (s: { x: number; z: number }) => Math.abs(s.x) < plan.half && Math.abs(s.z) < plan.half
  const usual = solids.filter(within).map((s) => s.height).sort((a, b) => b - a)[Math.floor(solids.length / 60)] ?? 20
  const blocks = blocksOf(solids, { walls: look.walls, shadow: look.shadow, low: (on) => { look.low.value = on ? 1 : 0 } }, isSmall() ? NEAR.few : NEAR.full, feet)
  root.add(blocks.group)
  const frame = new Mesh(new BoxGeometry(plan.half * 2, usual, plan.half * 2).translate(0, usual / 2, 0), new MeshStandardMaterial({ colorWrite: false, depthWrite: false }))
  frame.userData.shadowed = true
  root.add(frame)

  /** Laid on its hills where it has any. */
  const onHills = (geometry: BufferGeometry, over?: (x: number, z: number) => number) => (net ? drape(geometry, net, LEVEL.ground, over) : geometry)
  const areas = (of: readonly number[][][], y: number) => (net ? drapeAreas(of, y, net, LEVEL.ground) : flatOf([...of], y))
  const lay = (geometry: BufferGeometry, color: ColorRepresentation, nearer: number, look?: Parameters<typeof pave>[1], roughness = 0.95, as: 'town' | 'water' = 'town', thins = false) => {
    const material = soil.dress(new MeshStandardMaterial({ color, roughness, vertexColors: thins, transparent: thins, depthWrite: !thins, polygonOffset: true, polygonOffsetUnits: -nearer }), as)
    const mesh = new Mesh(geometry, look ? pave(material, look) : material)
    mesh.receiveShadow = true
    // Plain and flat as it is: streets and parks on a coarse grid would be gone.
    mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
    root.add(mesh)
  }
  if (land) lay(pavedOf(plan, (x, z) => bears(highOver(lift)(x, z))).translate(0, LEVEL.ground, 0), GROUND, NEARER.ground, undefined, 0.95, 'town', true)
  else if (!around) lay((open ? new CircleGeometry(plan.half * 40, 64) : new PlaneGeometry(plan.half * 2, plan.half * 2)).rotateX(-Math.PI / 2).translate(0, LEVEL.ground, 0), GROUND, NEARER.ground)
  // Where the summers are dry only a park is watered: other grass is as the land is, and laid on it was a lawn with straight edges.
  const grows = (CLIMATES[climate].dry && bare ? plan.green.filter((a) => !bare.wild.includes(a)) : plan.green)
  lay(areas([...grows, ...(plan.yards ?? [])], LEVEL.green), climate === 'meadow' ? GREEN : `#${new Color(GREEN).lerp(new Color(CLIMATES[climate].grass), WATERED).getHexString()}`, NEARER.green, 'park')
  if (bare?.sand.length) lay(areas(bare.sand, LEVEL.bare), CLIMATES[climate].sand, NEARER.bare, 'sand')
  if (bare?.rock.length) lay(areas(bare.rock, LEVEL.bare), CLIMATES[climate].rock, NEARER.bare, 'rock')
  const paths = bare ? bare.trails : !real && style !== 'low' ? pathsOf(plan.green) : []
  if (paths.length) lay(onHills(ribbonsOf(paths, 0, LEVEL.path)), '#a3937a', NEARER.path, 'path')
  if (bare?.walks.length) lay(onHills(ribbonsOf(bare.walks, 0, LEVEL.walk), decks?.at), '#8f8c85', NEARER.path, 'pavement')
  lay(onHills(ribbonsOf(plan.roads.filter((r) => r.width >= 8), 6, LEVEL.pavement), decks?.at), '#8f8c85', NEARER.pavement, 'pavement')
  lay(areas(plan.water, LEVEL.water), '#2b4c5c', NEARER.water, undefined, 0.12, 'water')
  if (plan.streams?.length) lay(onHills(ribbonsOf(plan.streams, 0, LEVEL.water)), '#2b4c5c', NEARER.water, undefined, 0.12, 'water')
  lay(onHills(streetsOf(plan.roads, LEVEL.street), decks?.at), '#46474a', NEARER.street, 'street')
  if (bare?.rails.length) lay(onHills(streetsOf(bare.rails, LEVEL.rails), decks?.at), '#6e6861', NEARER.rails, 'rails')
  const bridges = decks?.shape(rise)
  if (bridges) {
    const mesh = new Mesh(bridges, new MeshStandardMaterial({ color: BRIDGE, roughness: 0.9 }))
    mesh.castShadow = mesh.receiveShadow = true
    mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
    root.add(mesh)
  }
  const thicker = AIR.thicker * share(options.haze, 0)
  if (open && options.haze !== 0 && !stage.scene.fog) {
    hazeOver(stage.scene, root, air.horizon, size * (AIR.clear - thicker), size * (AIR.fades - thicker))
    settleHaze(stage.scene)
  }

  const buildings: LabCityBuilding[] = []
  /** Those of the setting round it: a page is not told of them, but what reaches them harms them too, or the ruin would end in a straight line. */
  const beyond: LabCityBuilding[] = []
  solids.forEach((s, index) => {
    (within(s) ? buildings : beyond).push({ x: s.x * metre, z: s.z * metre, width: s.width * metre, depth: s.depth * metre, height: s.height * metre, turn: s.turn, harm: 0, stands: s.height * metre, index, y: (feet?.[index]!.lift ?? 0) * metre })
  })
  const known = new Map(buildings.map((b) => [b.index, b]))
  const houses = [...buildings, ...beyond]
  const all = new Map(houses.map((b) => [b.index, b]))
  const inside = (part: { rings: number[][] }, x: number, z: number) => insideRing(part.rings[0]!, x, z) && !part.rings.slice(1).some((hole) => insideRing(hole, x, z))
  // The parts of the houses in small squares, each with the box round it: whoever goes about asks for the height ahead of it many times a picture.
  const walls = gridOf<{ house: LabCityBuilding; high: number; whole: number; rings: number[][]; x0: number; x1: number; z0: number; z1: number }>(WALLS)
  solids.forEach((s, i) => {
    for (const { height: high, rings } of s.parts) {
      const [xs, zs] = [0, 1].map((k) => rings[0]!.filter((_v, j) => j % 2 === k)) as [number[], number[]]
      walls.add({ house: all.get(i)!, high, whole: s.height, rings, x0: Math.min(...xs), x1: Math.max(...xs), z0: Math.min(...zs), z1: Math.max(...zs) }, rings[0]!)
    }
  })
  /** How high what stands at a place is over the ground there, and over its bridges. */
  const topAt = (x: number, z: number) => {
    let top = 0
    for (const w of walls.at(x, z)) {
      if (x < w.x0 || x > w.x1 || z < w.z0 || z > w.z1) continue
      const high = w.high - (w.whole - w.house.stands / metre) + (net ? w.house.y / metre - way(x, z) : 0)
      if (high > top && insideRing(w.rings[0]!, x, z) && !w.rings.some((hole, k) => k > 0 && insideRing(hole, x, z))) top = high
    }
    return top
  }
  const cars = carsOf(plan, share(options.traffic, 0.5), random, way)
  const trees = treesOf(plan, (x, z) => topAt(x, z) > 0, random, bare ? [...paths, ...bare.walks, ...bare.rails] : paths, rise)
  const debris = debrisOf(() => randomOf(seed + 2000))
  // Broken walls and floors, as slabs. A house has its share of them from when it first falls, so that they lie where houses came down.
  const most = Math.min(isSmall() ? MOST_RUBBLE.few : MOST_RUBBLE.full, houses.length * RUBBLE) + PILES
  const rubble = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial({ roughness: 1 }), most)
  const stones = Math.max(3, Math.min(RUBBLE, Math.floor((most - PILES) / (houses.length || 1))))
  /** Where the slabs of each house that has come down lie in the picture's list, and how many are its own. */
  const slots = new Map<LabCityBuilding, { first: number; n: number; lies: SlabPlace[] }>()
  let [laid, piled] = [0, 0]
  for (const mesh of [...cars.meshes, debris.mesh, rubble]) {
    mesh.frustumCulled = false
    mesh.castShadow = mesh.receiveShadow = true
    mesh.userData = { shadowed: true, backdrop: true }
    root.add(mesh)
  }
  const [m, slabAt, slabSize, none, stone] = [new Matrix4(), new Vector3(), new Vector3(), new Matrix4().makeScale(0, 0, 0), new Color()]
  const clean = () => { slots.clear(); laid = piled = 0; for (let i = 0; i < rubble.count; i++) rubble.setMatrixAt(i, none); rubble.visible = false }
  for (let i = 0; i < rubble.count; i++) rubble.setColorAt(i, pieceColour(stone, undefined, i))
  clean()

  /** Hands a box to the world of the scene, where there is one: the city works in metres round its own middle, the world in the scene's units. */
  const lend = (spec: LabLoose) => {
    const scaled = (v?: Vector3) => v?.clone().multiplyScalar(metre)
    const [p, turn] = [new Vector3(), new Quaternion()]
    return shares.world!.loose({
      ...spec, size: spec.size.clone().multiplyScalar(metre), ...(spec.speed ? { speed: scaled(spec.speed)! } : {}),
      read(to, q) { spec.read(to, q); to.multiplyScalar(metre).add(root.position) },
      write(to, q) { spec.write(p.copy(to).sub(root.position).divideScalar(metre), turn.copy(q)) },
    })
  }
  root.add(trees.stands.group)
  const makeHerd = (globalThis as unknown as { fx: { life?: { of?: LabHerdMaker } } }).fx.life?.of
  const many = Math.round((isSmall() ? FOLK.few : FOLK.many) * share(options.people, 0.5) * 2)
  const folk = makeHerd && many && stage.camera ? folkOf(makeHerd('person', many, 1, seed), plan, () => randomOf(seed + 3000), way) : null
  if (folk) root.add(folk.herd.mesh)
  const [eye, aim] = [new Vector3(), new Vector3()]
  /** What the page has set on the streets, who else goes about there, and the city's own people and cars for all the others. */
  const [things, footing] = [thingsOf(stage.scene), footingOf(stage.scene)]
  const ownCars = { count: cars.count, room: CAR_ROOM * metre, at(i: number) { const c = cars.whereIs(i); return c && { x: c.x * metre + root.position.x, z: c.z * metre + root.position.z, speed: c.speed * metre } } }
  const ownFolk = folk && { count: folk.herd.members.length, room: folk.herd.room * metre, at(i: number) { const m = folk.herd.members[i]!; return m.gone ? null : { x: m.x * metre + root.position.x, z: m.z * metre + root.position.z, speed: m.speed * metre } } }
  things.join(ownCars)
  if (ownFolk) things.join(ownFolk)
  const met: Pick<CityWaters, 'stands' | 'near'> = {
    stands: (x, z, room, tall) => { const [px, pz] = [x * metre + root.position.x, z * metre + root.position.z]; return things.at(px, pz, room * metre, footing(px, pz), tall * metre) },
    near: (x, z, far, to) => things.near(x * metre + root.position.x, z * metre + root.position.z, far * metre, (ox, oz, room, of, i) => {
      to(of === ownCars ? i >> 1 : -1, (of.at(i)?.speed ?? 0) / metre, (ox - root.position.x) / metre, (oz - root.position.z) / metre, room / metre)
    }),
  }
  if (stage.camera) {
    const before = stage.scene.onBeforeRender
    stage.scene.onBeforeRender = function (...drawn) {
      before.apply(this, drawn)
      if (drawn[2] !== (stage.camera as unknown)) return
      trees.stands.sort(stage.camera, stage.controls.target, root, shares.pace ?? 1)
      blocks.sort(root.worldToLocal(eye.setFromMatrixPosition(stage.camera.matrixWorld)))
    }
  }
  const fires = cityFires(stage, metre, root.position)
  /** Sets houses alight: they blacken as they burn. */
  const burnt = (some: readonly LabCityBuilding[], seconds?: number) => {
    for (const b of fires.light(some, seconds)) collapse.heat(b, 1)
  }
  const lending = () => (shares.world ? lend : undefined)
  const changed = new Set<number>()
  let [buried, buriedAt] = [0, '']
  const standing = buildings.map((b): LabStanding => ({ x: b.x, z: b.z, width: b.width, depth: b.depth, turn: b.turn, ...(net ? { foot: b.y } : {}), get height() { return b.stands } }))
  const own = new Map(houses.map((b, k) => [b, k]))
  const show = (b: LabCityBuilding, leanX = 0, leanZ = 0) => {
    table.set(b.index, b.harm, b.stands / b.height, leanX, leanZ)
    // While it falls, what is thrown about meets it as it stood: a new solid for each house in every picture held up the whole scene.
    if (!collapse.has(b) && known.has(b.index)) changed.add(own.get(b)!)
  }
  function pile(b: LabCityBuilding, grown: number) {
    const k = own.get(b)!
    const s = solids[b.index]!
    let heap = slots.get(b)
    if (!heap) {
      const n = piled + PILE <= PILES ? PILE : stones
      if (laid + n > rubble.count) return
      heap = { first: laid, n, lies: slabsOf(s, k, n, (x, z) => s.parts.some((part) => inside(part, x, z))) }
      laid += n
      if (n === PILE) piled += n
      slots.set(b, heap)
      const paint = paintOf(s)
      for (let r = 0; r < n; r++) rubble.setColorAt(heap.first + r, pieceColour(stone, paint, r + k))
      rubble.instanceColor!.needsUpdate = true
    }
    heap.lies.forEach(({ x, z, within, turn, size }, r) => {
      const big = grown * size
      // Within its walls on what still stands of the house, or it lies hidden inside it; outside them on the ground.
      const stump = within ? (b.y + b.stands) / metre : rise(x, z)
      rubble.setMatrixAt(heap.first + r, m.compose(slabAt.set(x, stump + big * SLAB.lies, z), turn, slabSize.set(big, big * SLAB.thick, big * SLAB.deep)))
    })
    // Until something has fallen, none of it is drawn at all.
    rubble.visible = rubble.instanceMatrix.needsUpdate = true
  }
  const dust = cityDust(stage, metre, root.position)
  const collapse = collapseOf({ show: (b, leanX, leanZ, fallen) => { show(b, leanX, leanZ); pile(b, fallen) }, wear: table.wear, dust: (b, fallen, many) => dust.at(b, fallen, many, b.y), metre, crowd: dust.crowd })

  // The stage fits its shadow to the scene; the lift that keeps a surface from shading itself goes by the size of the shadow's own dots, or it eats every small one.
  let aimed = false
  const shake = shakeOf(look.sway.value, metre)
  stage.onFrame((dt, time) => {
    const swings = shake.step(dt)
    if (swings) field.shake(swings, dt)
    const shadow = stage.sun?.shadow
    if (!aimed && shadow) {
      aimed = true
      shadow.mapSize.set(SHADOW_MAP, SHADOW_MAP)
      shadow.map?.dispose()
      shadow.map = null
      shadow.normalBias = ((shadow.camera.right - shadow.camera.left) / SHADOW_MAP) * 1.5
    }
    things.fresh(time)
    cars.drive(dt, { waterAt, topAt, alarm, lend: lending(), ...met })
    trees.stands.blow(time, shares.wind)
    folk?.step(dt, root.worldToLocal(eye.setFromMatrixPosition(stage.camera.matrixWorld)), root.worldToLocal(aim.copy(stage.controls.target)), { waterAt, topAt, alarm, shaken: field.shaking, ...met })
    collapse.step(dt)
    soil.step(dt)
    fires.step(dt, (b) => awash(b.x / metre, b.z / metre))
  })

  /** Sets one building at once: how harmed it is, how much of its height stands, and a colour of the scene's own (null for its own again). */
  function change(b: LabCityBuilding, to: { harm?: number; height?: number; color?: string | number | null }) {
    if (!all.has(b?.index)) return
    collapse.drop(b)
    // Made whole again: neither black nor broken any more, and no rubble lies on it.
    if (to.harm === 0) {
      collapse.mend(b)
      const heap = slots.get(b)
      if (heap) for (let r = 0; r < heap.n; r++) rubble.setMatrixAt(heap.first + r, none)
      rubble.instanceMatrix.needsUpdate = true
    }
    if (to.harm !== undefined) b.harm = share(to.harm, b.harm)
    if (to.height !== undefined) b.stands = Math.max(0, Math.min(b.height, Number(to.height) || 0))
    if (to.color !== undefined) table.tint(b.index, to.color === null ? null : new Color(to.color))
    show(b)
  }
  /** The harm the scene has known at a place, in the city's metres from its middle. */
  function alarm(px: number, pz: number) {
    const a = field.alarm(px * metre + root.position.x, pz * metre + root.position.z)
    return a && { ...a, x: (a.x - root.position.x) / metre, z: (a.z - root.position.z) / metre }
  }
  /** How hard a place is met by what harms all within a distance of another: less the farther off. */
  const forceOf = (x: number, z: number, radius: number, power: number, reach: number) => (px: number, pz: number) => {
    const d = Math.hypot(px - x, pz - z)
    return d > radius ? 0 : power * (1 - 0.75 * Math.min(1, d / reach))
  }
  /** Harms one house as hard as `force` says, away from x, z; what is hit hard comes down as time goes on. Says whether it was newly harmed. */
  function harm(b: LabCityBuilding, x: number, z: number, force: number, swept: boolean, shells = false): boolean {
    const luck = (own.get(b)! * 0.618034) % 1
    const hard = Math.min(1, force * (0.85 + 0.3 * luck))
    if (hard <= b.harm + 0.02) return false
    b.harm = hard
    if (hard > FALLS) {
      const stump = Math.min(STUMP.share, (STUMP.least + STUMP.more * luck) * metre / b.height)
      // Not every large house goes down to a stump, however hard it is met: walls and frames stand here and there.
      const shell = shells && b.height / metre > 8 && (own.get(b)! * 0.7548776662) % 1 < SHELLS
      const left = b.height * (shell ? 0.5 + 0.3 * luck : hard > 0.8 ? Math.max(0.04, stump) : hard > 0.6 ? 0.18 + 0.3 * luck : 0.6 + 0.35 * luck)
      const [dx, dz] = [b.x - x, b.z - z]
      const lean = (0.03 + 0.14 * ((own.get(b)! * 0.37) % 1)) / (Math.hypot(dx, dz) || 1)
      const give = lending()
      // What water brings down it takes with it: hundreds of pieces rolling under a flood hold the picture up and hardly show.
      if (give && known.has(b.index) && left < b.stands && !swept) debris.throwFrom({ ...solids[b.index]!, height: b.stands / metre }, { x: x / metre, z: z / metre }, hard, give, b.y / metre, paintOf(solids[b.index]!))
      if (left < b.stands) collapse.bring(b, { to: left, leanX: dx * lean, leanZ: dz * lean })
    }
    if (!collapse.has(b)) show(b)
    return true
  }
  const field = fieldOf(stage)
  // Page-built things standing in a city are met by what meets its houses.
  ruinsOf(stage)
  /** The fronts that a page's own `hit` sends out just now. */
  let fronts: { id: number; x: number; z: number; radius: number; left: number }[] = []
  /** The id of the front a hit is a step of: one that grows where it was is the same blast, or all that lies loose would be thrown again at each step. */
  function frontOf(x: number, z: number, radius: number): number {
    const at = fronts.find((f) => f.left > 0 && radius >= f.radius && Math.hypot(x - f.x, z - f.z) < metre)
    if (at) { Object.assign(at, { radius, left: FRONT_S }); return at.id }
    const id = field.next()
    fronts = [...fronts.filter((f) => f.left > 0), { id, x, z, radius, left: FRONT_S }].slice(-FRONTS)
    return id
  }
  stage.onFrame((dt) => { for (const f of fronts) f.left -= dt })
  const flees = (x: number, z: number, radius: number) => field.frighten(x + root.position.x, z + root.position.z, radius)
  /** Water that runs over a place: what stands in it does not burn, and has the water to do with. */
  const awash = (px: number, pz: number) => { const felt = waterAt(px, pz); return !!felt?.flood && felt.depth > 0 }
  /** Whether a blast reaches a place of the city, in its metres: nothing behind a hill or a wall is met. */
  const reachesAt = (hidden?: LabHidden, tall?: number) => (px: number, pz: number) =>
    !hidden?.(px * metre + root.position.x, pz * metre + root.position.z, undefined, tall && tall * metre)
  /** Harms all that stands within a distance of a place, less the farther off; what is hit hard comes down as time goes on. Gives back what was newly harmed. */
  function struck(x: number, z: number, radius: number, power: number | LabCityForce, reach: number, id?: number) {
    const blast = typeof power === 'function' ? power : null
    const force = blast ? (px: number, pz: number) => { const d = Math.hypot(px - x, pz - z); return d > radius ? 0 : blast(d) } : forceOf(x, z, radius, power as number, reach)
    const now: LabCityBuilding[] = []
    let any = false
    // A great blast given to `hit` itself is hidden from as one the field tells of. The function is the page's: nothing is written on it.
    const hidden = blast ? (blast.hidden ?? field.shelter(x + root.position.x, z + root.position.z, blast.near ?? radius, blast.up, id)) : undefined
    for (const b of houses) {
      const met = force(b.x, b.z)
      if (!harm(b, x, z, met > 0 && hidden?.(b.x + root.position.x, b.z + root.position.z, root.position.y + b.y, b.height) ? 0 : met, false, !!blast)) continue
      any = true
      if (known.has(b.index)) now.push(b)
    }
    // A blast's front comes by many times: ground, trees and cars are gone over again only when it is well beyond where it was, or each look holds up the picture.
    const reached = blast ? Math.min(radius, blast.ground ?? radius) : 0
    // Another blast elsewhere starts over, whatever its size.
    const at = `${blast?.id} ${x} ${z} ${blast?.up}`
    const again = !blast || at !== buriedAt || reached > buried * GROWS || reached < buried
    if (again) [buried, buriedAt] = [reached, at]
    // A blast wider than the city scorches the land beyond, also where no house is left to harm.
    if (again && (any || radius / metre > plan.half)) {
      const bare = reachesAt(hidden)
      cars.strike((px, pz) => !awash(px, pz) && force(px * metre, pz * metre) > 0.35 && bare(px, pz))
      // A blast buries rather than burns: only here and there, and in the crater's own reach, is the ground charred.
      soil.burn(x / metre, z / metre, radius / metre, (px, pz) => {
        const met = awash(px, pz) ? 0 : Math.min(BURIED, force(px * metre, pz * metre))
        return met > 0 && !bare(px, pz) ? 0 : met
      })
      const tree = reachesAt(hidden, TREE_TALL)
      trees.strike((px, pz) => !awash(px, pz) && force(px * metre, pz * metre) > 0.4 && tree(px, pz))
      if (!awash(x / metre, z / metre)) around?.burn(x / metre, z / metre, (blast ? reached : radius) / metre, blast ? 0.7 : Math.min(1, power as number), bare)
    }
    return now
  }
  /** How many houses of the newest cause have been set alight, up to so many. */
  let lit = { id: 0, count: 0 }
  const houseReactor: LabReactor = {
    react(cause: LabCause) {
      const [x, z] = [cause.x - root.position.x, cause.z - root.position.z]
      const force = Object.assign((far: number) => cause.force(far), { id: cause.id, ground: cause.ground, up: cause.up, near: wrecksTo(cause), hidden: cause.hidden })
      const newly = struck(x, z, cause.radius, force, cause.radius)
      if (lit.id !== cause.id) lit = { id: cause.id, count: 0 }
      if (!cause.heat || !newly.length) return
      // Heat scorches what it reaches, the nearer the more, and only close in to black; flames stand on only some of those.
      for (const b of newly) {
        const far = Math.hypot(b.x - x, b.z - z) / cause.heat
        if (far < 1) collapse.heat(b, (1 - far) ** 2)
      }
      if (lit.count >= FIRES) return
      const some = newly.filter((b, i) => i % 7 === 0 && Math.hypot(b.x - x, b.z - z) < cause.heat!).slice(0, FIRES - lit.count)
      lit.count += some.length
      burnt(some, 90)
    },
    dig: (x, z, radius) => crater(x - root.position.x, z - root.position.z, radius),
    // Brick and stone do not pass fire on: the house that is reached burns and is left standing.
    ignite(x, z) {
      const house = houseAt(x - root.position.x, z - root.position.z)
      if (house) burnt([house], TAP_BURNS_S)
    },
    burning: () => fires.burning > 0,
    fire(x, z, within) {
      const b = fires.near(x - root.position.x, z - root.position.z, within)
      return b && { x: b.x + root.position.x, z: b.z + root.position.z }
    },
  }
  field.add(houseReactor, true)
  const flooded = floodedCity({ get standing() { return standing }, wash }, () => shares.metre ?? metre)
  field.add(flooded)
  /** Harms all that stands within a distance of a place, less the farther off, and tells the rest of the scene of it. Gives back what was newly harmed. */
  function hit(x: number, z: number, radius: number, power: number | LabCityForce = 1, reach = Math.max(radius, size / 2)) {
    if ([x, z, radius, typeof power === 'function' ? 0 : power, reach].some((v) => Number.isNaN(Number(v)))) return []
    const id = frontOf(x, z, radius)
    const now = struck(x, z, radius, power, reach, id)
    const force = typeof power === 'function' ? power : (far: number) => (far > radius ? 0 : (power as number) * (1 - 0.75 * Math.min(1, far / reach)))
    field.without(houseReactor, () => field.strike({ id, x: x + root.position.x, z: z + root.position.z, radius, force }))
    return now
  }
  /** The house that stands at a place or a step from it, or none. */
  function houseAt(x: number, z: number) {
    const off = (b: LabCityBuilding) => Math.hypot(b.x - x, b.z - z) - Math.max(b.width, b.depth) / 2
    return houses.reduce<LabCityBuilding | null>((best, b) => (b.stands > 0 && off(b) < (best ? off(best) : TAP_NEAR * metre) ? b : best), null)
  }
  /** The house under a finger (touch.ts), of all that are drawn, also those round the city: brought down, or set alight. False where none stands there. */
  function tap(x: number, z: number, burn: boolean) {
    const house = houseAt(x, z)
    if (!house) return false
    if (burn) { burnt([house], TAP_BURNS_S); return true }
    const before = house.harm
    // Met at its own middle: a tap comes down on a roof or a wall, far from that in a large house.
    hit(house.x, house.z, TAP_NEAR * metre, 1)
    return house.harm > before
  }
  /** Water that brings down one house (washaway.ts): its number in `standing`, and the side the water comes from. No other house is looked at. */
  function wash(house: number, x: number, z: number, power: number) {
    const b = buildings[house]
    if (!b || !Number.isFinite(x + z + power)) return
    const radius = Math.hypot(b.x - x, b.z - z) * 2
    if (harm(b, x, z, forceOf(x, z, radius, power, size / 2)(b.x, b.z), true)) flees(x, z, radius)
  }

  /** Digs a hole with a rim into the ground, and takes away what stood in it. False beside a sea, where the ground is the page's own, or with too many. */
  function crater(x: number, z: number, radius: number, depth = radius * DEEP) {
    const [cx, cz, wide] = [x / metre, z / metre, amount(radius, 0) / metre]
    if (!open || !wide || !Number.isFinite(cx + cz) || !soil.dig(cx, cz, wide, amount(depth, radius * DEEP) / metre)) return false
    const within = (px: number, pz: number) => Math.hypot(px - cx, pz - cz) < wide * 1.05
    for (const b of houses) {
      if (!within(b.x / metre, b.z / metre)) continue
      change(b, { harm: 1, height: 0 })
      const at = slots.get(b)
      if (at) for (let r = 0; r < at.n; r++) rubble.setMatrixAt(at.first + r, none)
    }
    rubble.instanceMatrix.needsUpdate = true
    cars.lose(within)
    flees(x, z, radius * 1.9)
    trees.strike(within, true)
    return true
  }

  const surface = { half: size / 2, open, get dug() { return soil.dug }, hilly: !!net, heightAt: (x: number, z: number) => lift + (rise(x / metre, z / metre) + soil.heightAt(x / metre, z / metre)) * metre }
  const highest = (x: number, z: number) => lift + (way(x / metre, z / metre) + (topAt(x / metre, z / metre) || soil.heightAt(x / metre, z / metre))) * metre
  shares.city = {
    ground: surface, roots: trees.roots, trunk: (x, z, room) => trees.trunk((x - root.position.x) / metre, (z - root.position.z) / metre, room / metre), topAt: highest, standing, changed, hit, wash, crater, tap, reset: () => made.reset(),
    streetEnds: () => streetEndsOf(plan.roads).map(([x, z, wayX, wayZ]) => [x * metre + root.position.x, z * metre + root.position.z, wayX, wayZ]),
    burn: (some, seconds) => burnt((some as LabCityBuilding[]).filter((b) => known.has(b.index)), seconds),
  }

  const long = (r: { line: number[] }) => {
    const l = r.line
    return Math.hypot(l[l.length - 2]! - l[0]!, l[l.length - 1]! - l[1]!)
  }
  const roads = plan.roads.map((r) => ({ width: r.width * metre, points: Array.from({ length: r.line.length / 2 }, (_v, i) => [r.line[2 * i]! * metre, r.line[2 * i + 1]! * metre] as [number, number]) }))
  const made = {
    group: root, real, size, metre, buildings, roads, hit, change, crater,
    /** Sets some of these houses alight, with flames and a column of smoke each, for so many seconds. */
    burn: (houses: readonly LabCityBuilding[] = [], seconds?: number) => burnt(Array.isArray(houses) ? houses.filter((b) => known.has(b?.index)) : [], amount(seconds, 90)),
    /** How dark it is, 0 to 1: the windows light up. The light of the scene is the scene's own. */
    get night() { return look.night.value },
    set night(v: number) { look.night.value = share(v, 0) },
    /** Shakes all, by so much at 100 metres of height, in the scene's units: for a quake or a storm, at every step (city/shake.ts). */
    sway(x: number, z: number) { shake.set(x, z) },
    heightAt: highest,
    /** How high the ground is, also under a house: 0 but in a real place with hills. */
    groundAt: surface.heightAt,
    /** Stands the camera so that the city fills the picture, whatever its width, with room for what rises `above` units over its middle. */
    view(above = 0) {
      const seen = new Group()
      seen.add(new Mesh(new BoxGeometry(size, usual * metre, size).translate(0, (usual * metre) / 2, 0)))
      const high = amount(above, 0)
      if (high) seen.add(new Mesh(new BoxGeometry(size * RISES, high, size * RISES).translate(0, high / 2, 0)))
      stage.fit(seen, stage.camera.aspect < 1 ? TALL_VIEW : undefined)
      for (const o of seen.children) (o as Mesh).geometry.dispose()
    },
    /** One of the longest streets near the middle, for a camera at eye height or for something that goes along it. */
    street(k = 0) {
      // Only what lies in the city of each: one that only touched it had both of its ends out in the country.
      const near = cutTo(plan.roads.filter((r) => r.width >= 8), (x, z) => Math.max(Math.abs(x), Math.abs(z)) < plan.half * 0.8).sort((a, b) => long(b) * b.width - long(a) * a.width)
      const line = near[Math.abs(Math.floor(k)) % (near.length || 1)]?.line ?? [-plan.half / 2, 0, plan.half / 2, 0]
      const at = (x: number, z: number) => [x * metre, way(x, z) * metre, z * metre]
      return { from: at(line[0]!, line[1]!), to: at(line[line.length - 2]!, line[line.length - 1]!) }
    },
    reset() {
      collapse.clear()
      dust.reset()
      ;[buried, buriedAt] = [0, '']
      fronts = []
      table.clear()
      shake.reset()
      houses.forEach((b, k) => { if (b.stands !== b.height && k < buildings.length) changed.add(k); b.harm = 0; b.stands = b.height })
      soil.reset()
      fires.reset()
      debris.reset()
      cars.reset()
      trees.reset()
      around?.reset()
      folk?.reset()
      field.clear()
      // Built anew, the houses are as open to a flood that still runs as the first ones were.
      flooded.dry!()
      clean()
    },
  }
  return made
}

Object.assign((globalThis as unknown as { fx: object }).fx, { city })
