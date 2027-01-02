import { type InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, type Object3D, Quaternion, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { LabFrameClock, LabSceneShares, LabStage } from '../../types/lab'
import type { LabAround as Around, LabBlastOptions, LabBreaking, LabBroken, LabEngine as Engine, LabHit, LabJoined as Joined, LabJoinOptions, LabKeeper as Keeper, LabLoose, LabLooseHandle, LabPart, LabPiece, LabPoint, LabPull as Pull, LabStanding, LabThing, LabThingOptions, LabWallPart, LabWorld, LabWorldOptions } from '../../types/lab/physics'
import type { LabThickFelt } from '../../types/lab/liquid'
import { vec } from '../vec'
import { colliderOf, eased, PLAY, slipOf, thickened } from './bodies'
import { damsOf } from './dams'
import { firesOf } from './fire'
import { fieldOf } from '../field/field'
import { footingOf } from '../field/footing'
import { solidsOf } from '../field/solids'
import { ruinsOf } from '../events/ruin'
import type { LabReactor } from '../../types/lab/field'
import { aroundOf } from './around'
import { act, actSoft, miredIn } from './forces'
import { glowingOf } from './glowing'
import { joinedBy } from './joins'
import { chanceOf, GROUND, PLACES } from './materials'
import { copyOf, looseOf, partOf } from './parts'
import { piecesOf } from './pieces'
import { fallen, putIn, wallOf } from './walls'
import { softOf } from './soft'
import { Thing } from './thing'

// The world of a scene (ADR-0193): fx.world(stage, options). The page says what is in it and what it is made of; here it is moved, by one set of rules for
// every scene. It takes whole steps of a sixtieth of a second and draws between the last two, so that the same scene ends the same each time. Bodies are made at
// the step after they are asked for, from the place their mesh then has: a page may go on placing them, and need not wait for the engine.

export const STEP = 1 / 60
/** A thick liquid as hot as this sets things alight. */
const LIGHTS = 0.3
const MOST_LOOSE = 1000
/** Points of soft things count for so many loose ones each. */
const POINTS_A_THING = 6
/** What goes further than this share of its thinnest half in one step is fast: it is stopped on its way, and not only where a step ends. */
const FAR = 0.4
/** Things at rest are looked at once in so many steps, each at its turn. */
const TURNS = 8
/** What has gone farther than this, in metres, since it was looked at so many steps ago has not come to rest: the engine lays to sleep what is slow for half a second, and so
 * what set off slowly down a slope stopped there, and what rose slowly in water hung in it. */
const [CREEPS, SINCE] = [0.0015, 12]
/** Squares along each side of the ground of a city once there is a crater in it, and how far that ground reaches, in halves of the city. */
const DUG_CELLS = 160
const DUG_REACH = 1.4
/** A hit slower than this, in metres a second, is a touch; and two that lie on each other are not told of again for so long, in steps. */
const TOUCH = 0.35
const AGAIN = 8
/** A thing that comes down into water slower than this, in metres a second, makes no splash. */
const SPLASHES = 1.5
/** A small thing harms a large one less than its speed says, by this power of the share of the weight. */
const LIGHTER = 0.3
/** The most pieces of pieces, and the smallest that breaks again, in metres. */
const GENERATIONS = 2
const SMALLEST = 0.06
/** A blast of power 1 a metre away: the push on each square metre, in newtons for a second, and the speed of a hit it is like. */
const BLAST = 1500
const BLAST_HITS = 28
const FASTEST_BLOWN = 45
const SHIELDED = 0.15
const REACH = 8
/** What one hit throws apart, as a share of its speed. */
const BURSTS = 0.12
/** What stands fixed breaks only where it is hit: into so many pieces, the smallest near by, those within so many times the size of what hit it, at the usual
 *  speed that breaks it and at most, and never less than this in metres. What a hand breaks out is so large. */
const WALL_PIECES = 26
/** What is broken out of a wall, and what broke it, does not catch on the rim of its hole for so many steps: cut to fit, it stuck there and stopped what had made the hole. The two
 *  masks are how the engine is told who meets whom: whose, and with whom. */
const CLEARS = 12
const [RIM, PAST_RIM, ALL] = [0x0001ffff, 0xfffffffe, 0xffffffff]
const [HOLE, WIDEST_HOLE, LEAST_HOLE, HAND_HOLE] = [1.1, 3, 0.25, 0.8]

/** How long the water takes to make room, in seconds, and how much of the room a thing needs it makes: the rest goes under it. */
const PARTS = 0.12
const ASIDE = 0.5

/** So many shapes make a thing that was built, and not a slab or a rock. */
const BUILT = 4
/** What a thing does that its mesh does for it as well. */
const LENT = ['kick', 'force', 'hold', 'burn', 'putOut', 'break', 'move'] as const satisfies readonly (keyof LabThing)[]

type Host = Pick<Window, 'reportError'>
interface Plan { half: Vector3; at: Vector3; turn: Quaternion }

/** Adds a world to a stage. `starting` is the engine on its way. */
export function worldOf(starting: Promise<Engine>, stage: LabStage, options: LabWorldOptions = {}, clock?: LabFrameClock, host: Host = globalThis as unknown as Host): LabWorld {
  const shares = stage.scene.userData as LabSceneShares
  const name = options.place && options.place in PLACES ? options.place : 'earth'
  const place = PLACES[name]
  let R: Engine | null = null
  let world: RAPIER.World | null = null
  let events: RAPIER.EventQueue | null = null
  let metre = options.metre ?? shares.metre ?? 1
  const down = new Vector3()
  const wind = (shares.wind ??= new Vector3())
  const dams = damsOf(shares)
  if (options.wind) vec(options.wind, wind)
  const firstWind = wind.clone()
  const around: Around = { metre, gravity: 0, air: options.air ?? place.air, submerged: !!place.water, wind, water: null, thick: null }

  let things: Thing[] = []
  const known = new Map<Object3D, Thing | Thing[]>()
  let byCollider = new Map<number, Thing>()
  let pulls: Pull[] = []
  let joins: Joined[] = []
  let floors: { y: number; later: boolean }[] = []
  const hitters: ((hit: LabHit) => void)[] = []
  const breakers: ((thing: LabThing, pieces: LabThing[]) => void)[] = []
  /** What the page asked for before there was anything to do it to. */
  let waiting: (() => void)[] = []
  /** Of that, what it asked for before the opening: it is done again at each start, as the page's own code is not run again. */
  const firsts: (() => void)[] = []
  const later = (run: () => void) => { waiting.push(run); if (!opened) firsts.push(run) }
  let touched = new Map<string, number>()
  /** What has just been broken out of a wall, and at which step it meets the rest of it again. */
  let clearing: { thing: Thing; until: number }[] = []
  let standing: (RAPIER.Collider | null)[] = []
  let bedded = false
  /** What stands about that nobody gave to the world. */
  let about: ReturnType<typeof aroundOf> | null = null
  /** What the city stands on, the floors of the page, and how many craters were in it when it was laid. */
  let soil: RAPIER.Collider[] = []
  let laid: { y: number; floor: RAPIER.Collider }[] = []
  let dug = 0
  /** How many holes its land had when the page laid its floors on it. */
  let holes: number | null = null
  let opened = false
  let ids = 0
  let firstIds = 0
  let steps = 0
  let owed = 0

  const say = sayer(stage)
  const safely = (run: () => void) => { try { run() } catch (e) { host.reportError(e) } }
  const cost = (t: Thing) => (t.gone || t.broken ? 0 : t.gel ? Math.ceil(t.gel.body.numParticles() / POINTS_A_THING) : t.fixed ? 0 : 1)
  const loose = () => things.reduce((sum, t) => sum + cost(t), 0)
  const field = fieldOf(stage, clock)
  // What a page built beside its world meets what the world sends out, and what is sent out at all: a fire that runs on from here, a blast, a quake.
  ruinsOf(stage)
  const fires = firesOf(stage, burntOut, (x, z) => field.without(loose3, () => field.ignite(x, z)))
  if (around.air <= 0) shares.vacuum = true
  const shove3 = new Vector3()
  /** What a cause that goes out has met already: each thing is thrown once. */
  let met = { id: 0, things: new Set<number>() }
  const loose3: LabReactor = {
    ignite(x, z) {
      for (const t of things) if (!t.gone && !t.broken && Math.hypot(t.p.x - x, t.p.z - z) < t.radius + metre) fires.light(t, around)
    },
    fire: (x, z, within) => fires.near(x, z, within),
    burning: () => fires.burning(),
    shake(metres, seconds) {
      if (!world) return
      // What lies or stands loose is shifted to and fro by the ground under it.
      const push = Math.min(3, metres) * metre * seconds * 2
      const turn = steps * STEP * 9
      for (const t of things) if (!t.gone && !t.broken && !t.fixed && t.moves) t.kick(shove3.set(Math.sin(turn + t.id) * push, 0, Math.cos(turn * 1.3 + t.id) * push))
    },
    react({ id, x, z, radius, force, heat, hidden }) {
      if (!world) return
      if (met.id !== id) met = { id, things: new Set() }
      for (const t of [...things]) {
        if (t.gone || t.broken || t.fixed || met.things.has(t.id)) continue
        const at = t.position
        const far = Math.hypot(at.x - x, at.z - z)
        const hard = far > radius ? 0 : Math.min(1, force(far))
        if (!hard || hidden?.(at.x, at.z, at.y - t.half.y, t.half.y * 2, new Set(t.mesh ? [t.mesh] : []))) continue
        met.things.add(t.id)
        shove(t, new Vector3(x, at.y, z), radius, hard * hard, !!heat && far < heat)
      }
    },
  }
  field.add(loose3)
  const glowing = glowingOf()
  const keeper: Keeper = {
    get metre() { return metre },
    breakUp: (thing, fast) => breakUp(thing, fast),
    light: (thing) => { if (world) fires.light(thing, around); else later(() => fires.light(thing, around)) },
    drop: (thing) => drop(thing),
    remake: (thing) => { if (thing.rigid) { takeOut(thing); build(thing) } },
  }

  /** How fast things fall here, in the scene's units. It is told to the water of the scene, which falls in the same way. */
  function setPlace() {
    metre = around.metre = options.metre ?? shares.metre ?? 1
    if (options.metre) shares.metre ??= options.metre
    const { gravity } = options
    if (gravity === 'none') down.set(0, 0, 0)
    else if (gravity && gravity !== 'down') vec(gravity, down).multiplyScalar(metre)
    else down.set(0, -place.gravity * metre, 0)
    around.gravity = Math.max(0, -down.y)
    if (around.gravity > 0) shares.gravity = around.gravity
  }
  setPlace()

  // ---- bodies

  function build(thing: Thing) {
    const { part } = thing
    if (thing.rigid || thing.gel || thing.gone || thing.broken) return
    part.read(thing.p, thing.q)
    thing.p0.copy(thing.p)
    thing.q0.copy(thing.q)
    thing.start ??= { p: thing.p.clone(), q: thing.q.clone(), lin: thing.lin.clone(), ang: thing.ang.clone(), fixed: thing.fixed, pushes: thing.pushes }
    thing.fresh = true
    thing.drawn = thing.asleep = false
    thing.seen.p.setScalar(Infinity)
    thing.measure()
    if (thing.soft) buildSoft(thing)
    else buildSolid(thing)
  }
  function buildSoft(thing: Thing) {
    const mesh = thing.part.look()
    const holder = (thing.options.pinnedTo as Thing | undefined)?.rigid ?? null
    const gel = mesh ? softOf(R!, world!, mesh, thing.stuff, thing.options, metre, thing.material !== 'jelly', holder) : 'a soft thing needs a mesh'
    if (typeof gel === 'string') {
      say(`Not moved: ${gel}.`)
      thing.gone = true
      return
    }
    thing.gel = gel
    thing.kilos = gel.weight
    gel.body.userData = thing
    // From here on its place is its middle: its mesh stands still, and the points of that go.
    gel.body.centerOfMass(thing.p)
    for (let i = 0; i < gel.body.numMeshes(); i++) {
      const c = gel.body.meshCollider(i)
      if (c) byCollider.set(c.handle, thing)
    }
    if (thing.lin.lengthSq()) thing.speed = thing.lin
  }
  function buildSolid(thing: Thing) {
    const { fixed, carried, stuff, options: o } = thing
    const E = R!
    const desc = fixed ? E.RigidBodyDesc.fixed() : carried ? E.RigidBodyDesc.kinematicPositionBased() : E.RigidBodyDesc.dynamic()
    desc.setTranslation(thing.p.x, thing.p.y, thing.p.z).setRotation(thing.q)
    // Where nothing pulls it to rest, what goes slowly still goes.
    if (!fixed && !carried) desc.setLinvel(thing.lin.x, thing.lin.y, thing.lin.z).setAngvel(thing.ang).setAngularDamping(Math.min(0.5, around.air * 0.05)).setCanSleep(down.lengthSq() > 0 && !pulls.length)
    const rigid = world!.createRigidBody(desc)
    const up = new Vector3(0, 1, 0).applyQuaternion(thing.q.clone().invert())
    const loosened = !fixed && !carried && o.fixed === true
    // It weighs what it did.
    const dense = stuff.dense / metre ** 3 / (loosened ? PLAY ** 3 : 1)
    for (const solid of loosened ? eased(thing.solids) : thing.solids) {
      const c = colliderOf(E, solid, fixed, up, metre)
      if (!c) continue
      c.setDensity(dense).setFriction(o.grip ?? stuff.grip).setRestitution(o.bounce ?? stuff.bounce)
      c.setFrictionCombineRule(E.CoefficientCombineRule.Min).setRestitutionCombineRule(E.CoefficientCombineRule.Max).setActiveEvents(E.ActiveEvents.CONTACT_FORCE_EVENTS)
      byCollider.set(world!.createCollider(c, rigid).handle, thing)
    }
    thing.rigid = rigid
    rigid.userData = thing
    thing.slip = slipOf(thing.solids)
    weigh(thing)
    hasten(thing)
  }
  /** What is thinner than its way in a step would fly through what it hits. Only while it is fast: two things that are both looked after so do not stop each other, and with all of them so
   * from the first, a ball flew through every loose wall. The look ahead is for two that are both fast. */
  function hasten(thing: Thing) {
    const { rigid, half } = thing
    if (!rigid || thing.fixed) return
    const { x, y, z } = rigid.linvel()
    const way = Math.hypot(x, y, z) * STEP
    const swift = way > FAR * Math.min(half.x, half.y, half.z)
    if (swift) rigid.setSoftCcdPrediction(way)
    if (swift === thing.swift) return
    thing.swift = swift
    rigid.enableCcd(swift)
    if (!swift) rigid.setSoftCcdPrediction(0)
  }
  function weigh(thing: Thing) {
    const rigid = thing.rigid!
    const all = Array.from({ length: rigid.numColliders() }, (_v, i) => rigid.collider(i))
    const total = all.reduce((sum, c) => sum + c.volume() * c.density(), 0)
    thing.volume = all.reduce((sum, c) => sum + c.volume(), 0)
    thing.kilos = thing.options.weight ?? thing.loose?.weight ?? total
    for (const c of all) {
      const own = total > 0 ? (c.volume() * c.density() * thing.kilos) / total : 0
      if (thing.kilos !== total) c.setMass(own)
      c.setContactForceEventThreshold((TOUCH * metre * (thing.kilos || 1)) / STEP)
    }
    if (!thing.fixed) rigid.recomputeMassPropertiesFromColliders()
  }
  function unbuild(thing: Thing) {
    const aside = thing.pushedAside
    if (aside) shares.displace?.(aside.x, aside.z, aside.radius, -aside.volume)
    thing.pushedAside = null
    takeOut(thing)
    joins = joins.filter((j) => !j.later || (j.a !== thing && j.b !== thing))
  }
  /** Takes its body out of the engine; what it is joined to is joined again when it has another. */
  function takeOut(thing: Thing) {
    if (world) {
      if (thing.rigid) {
        for (let i = 0; i < thing.rigid.numColliders(); i++) byCollider.delete(thing.rigid.collider(i).handle)
        world.removeRigidBody(thing.rigid)
      }
      if (thing.gel) world.removeSoftBody(thing.gel.body)
    }
    thing.rigid = null
    thing.gel = null
    for (const j of joins) if (j.a === thing || j.b === thing) j.joint = null
  }

  /** A box nobody made as a thing: a floor, a house. */
  function stand({ half, at, turn }: Plan): RAPIER.Collider {
    const c = R!.ColliderDesc.cuboid(half.x, half.y, half.z).setTranslation(at.x, at.y, at.z).setRotation(turn).setFriction(GROUND.grip).setRestitution(GROUND.bounce)
    c.setFrictionCombineRule(R!.CoefficientCombineRule.Min).setRestitutionCombineRule(R!.CoefficientCombineRule.Max)
    return world!.createCollider(c)
  }
  const layFloor = (y: number, wide = 2000 * metre) => stand({ half: new Vector3(wide, 50 * metre, wide), at: new Vector3(0, y - 50 * metre, 0), turn: new Quaternion() })
  const planOf = (s: LabStanding, floor = 0): Plan => ({ half: new Vector3(s.width / 2, s.height / 2, s.depth / 2), at: new Vector3(s.x, floor + s.height / 2, s.z), turn: new Quaternion().setFromAxisAngle(new Vector3(0, 1, 0), s.turn) })
  /** The ground of a city: flat, or with its craters in it. A floor the page laid at the same height would close them. */
  function layGround({ ground }: NonNullable<LabSceneShares['city']>) {
    for (const part of soil) world!.removeCollider(part, true)
    dug = ground.dug
    if (!dug) { soil = [layFloor(0, ground.open ? undefined : ground.half)]; return }
    for (const { y, floor } of laid) if (Math.abs(y) < metre) world!.removeCollider(floor, true)
    laid = laid.filter(({ y }) => Math.abs(y) >= metre)
    const [half, wide, deep] = [ground.half * DUG_REACH, 2000 * metre, 50 * metre]
    const [n, side] = [DUG_CELLS + 1, 2 * half]
    const heights = new Float32Array(n * n)
    for (let i = 0; i < n; i++) for (let k = 0; k < n; k++) heights[i * n + k] = ground.heightAt((i / DUG_CELLS) * side - half, (k / DUG_CELLS) * side - half)
    const slab = (x: number, z: number, hx: number, hz: number) => stand({ half: new Vector3(hx, deep, hz), at: new Vector3(x, -deep, z), turn: new Quaternion() })
    const off = half + wide
    soil = [
      world!.createCollider(R!.ColliderDesc.heightfield(DUG_CELLS, DUG_CELLS, heights, { x: side, y: 1, z: side }).setFriction(GROUND.grip)),
      slab(off, 0, wide, off), slab(-off, 0, wide, off), slab(0, off, half, wide), slab(0, -off, half, wide),
    ]
  }
  /** The city of the scene, whenever it is made: its ground, and its houses as high as they stand. */
  function meetCity() {
    const { city } = shares
    if (!city) return
    // On a land of the page's own the land is the ground (around.ts): the city lays none, and its houses stand on what it stands on.
    const onLand = !!city.ground.hilly || (!city.ground.open && !!shares.land)
    if (!onLand && (!soil.length || city.ground.dug !== dug)) layGround(city)
    const floorOf = (s: LabStanding) => s.foot ?? (onLand ? city.ground.heightAt(s.x, s.z) : 0)
    if (!standing.length) {
      standing = city.standing.map((s) => (s.height > 0.02 * s.width ? stand(planOf(s, floorOf(s))) : null))
      city.changed.clear()
      return
    }
    for (const i of city.changed) {
      if (standing[i]) world!.removeCollider(standing[i]!, true)
      const s = city.standing[i]!
      standing[i] = s.height > 0.02 * s.width ? stand(planOf(s, floorOf(s))) : null
    }
    city.changed.clear()
  }

  /** A flat floor of the page on a land would close the holes that are dug in it. */
  function meetHoles() {
    const { land, city } = shares
    // Level as it is, it would lie over the valleys of a place with hills.
    if (city?.ground.hilly) {
      for (const { floor } of laid) world!.removeCollider(floor, true)
      laid = []
      return
    }
    if (!land || city?.ground.open || !laid.length) return
    holes ??= land.dug
    if (land.dug === holes) return
    for (const { floor } of laid) world!.removeCollider(floor, true)
    laid = []
  }

  /** The land under the water of the scene, which a page often draws and seldom adds. */
  function meetBed() {
    const { bed } = shares
    // A land that is drawn is the ground, under its water too (around.ts).
    if (!bed || bedded || shares.land) return
    bedded = true
    const { size, cells, land } = bed
    const heights = new Float32Array(cells * cells)
    for (let k = 0; k < cells; k++) for (let i = 0; i < cells; i++) heights[i * cells + k] = land[k * cells + i]!
    world!.createCollider(R!.ColliderDesc.heightfield(cells - 1, cells - 1, heights, { x: size, y: 1, z: size }).setFriction(GROUND.grip))
  }
  function begin() {
    setPlace()
    world = new R!.World(down)
    world.timestep = STEP
    world.lengthUnit = metre
    events ??= new R!.EventQueue(true)
    byCollider = new Map()
    touched = new Map()
    clearing = []
    standing = []
    soil = []
    dug = 0
    laid = floors.map(({ y }) => ({ y, floor: layFloor(y) }))
    bedded = false
    holes = null
    about = aroundOf(R!, world, stage, metre, (o) => pulls.some((p) => p.of === o))
    steps = 0
  }
  /** Makes what was asked for since the last step. Soft things last: they may hang on others. */
  function ready() {
    if (!world) begin()
    // What the page took away before the opening was never there.
    if (!opened) things = things.filter((t) => !t.gone)
    meetCity()
    meetBed()
    meetHoles()
    if (!opened) fires.prepare()
    for (const soft of [false, true]) for (const t of things) if (t.soft === soft) build(t)
    for (const j of joins) j.joint ??= joinedBy(R!, world!, j)
    const asked = waiting
    waiting = []
    for (const run of asked) safely(run)
    if (!opened) firstIds = ids
    opened = true
  }

  // ---- what the page did to its meshes since they were last drawn

  const next = { at: new Vector3(), turn: new Quaternion() }
  function follow(thing: Thing) {
    const { rigid, part } = thing
    if (!rigid || (!thing.carried && !part.moved())) return
    part.read(next.at, next.turn)
    if (thing.carried || thing.fixed) {
      if (!rigid.isKinematic()) rigid.setBodyType(R!.RigidBodyType.KinematicPositionBased, true)
      thing.goal = { at: next.at.clone(), turn: next.turn.clone() }
    } else {
      thing.p.copy(next.at)
      thing.p0.copy(next.at)
      thing.q.copy(next.turn)
      thing.q0.copy(next.turn)
      thing.lin.set(0, 0, 0)
      thing.ang.set(0, 0, 0)
      thing.place()
    }
  }
  /** What the page moves goes there within the steps of this picture, and takes along what it meets. */
  function toward(thing: Thing, left: number) {
    const { goal, rigid } = thing
    if (!goal || !rigid) return
    next.at.copy(thing.p).lerp(goal.at, 1 / left)
    thing.lin.copy(next.at).sub(thing.p).divideScalar(STEP)
    thing.p.copy(next.at)
    thing.q.slerp(goal.turn, 1 / left)
    rigid.setNextKinematicTranslation(thing.p)
    rigid.setNextKinematicRotation(thing.q)
    if (left === 1) thing.goal = null
  }

  // ---- a step

  function step(left: number) {
    steps++
    if (clearing.length) clearing = clearing.filter(({ thing, until }) => {
      if (steps < until && thing.rigid) return true
      meetsRim(thing, ALL)
      return false
    })
    for (const t of things) if (t.goal) toward(t, left); else if (t.fixed && t.lin.lengthSq()) t.lin.set(0, 0, 0)
    around.water = shares.water ?? shares.sea ?? null
    if (around.water && shares.water && shares.sea) { const { water, sea } = shares; around.water = (x, z) => water(x, z) ?? sea(x, z) }
    around.thick = shares.liquids?.length ? thickAt : null
    dams(things, metre)
    about?.step(things, left, STEP)
    things.forEach((t, i) => {
      if ((steps + i) % TURNS === 0) scorch(t)
      if (!t.moves) return
      const was = t.wet
      if (t.gel) actSoft(t, around, pulls, STEP, steps + i)
      else act(t, around, pulls, STEP, (steps + i) % TURNS === 0)
      if (!t.asleep) hasten(t)
      // It has just come into the water, and fast enough to throw it up: the speed is still the one it came with.
      if (!was && t.wet && t.lin.y < -SPLASHES * metre) shares.splash?.({ x: t.p.x, y: Number.isFinite(t.waterline) ? t.waterline : t.p.y, z: t.p.z, speed: -t.lin.y, radius: (t.half.x + t.half.z) / 2 })
    })
    world!.step(events!)
    const broken = meet()
    // Told of a hit, the page may have put all back.
    if (!world) return
    for (const t of things) note(t)
    for (const [whole, hits] of broken) for (const { fast, hit, by, went, keeps } of hits.sort((a, b) => b.fast - a.fast)) {
      if (!world) break
      // Struck twice in one step, it is what is left of it that the second one meets.
      const t = whole.broken ? partAt(whole, hit.at) : whole
      const out = t ? breakUp(t, fast, hit).filter((p) => p.moves) : []
      if (!t || !out.length || !by?.moves || !went || by.gel) continue
      // What broke did not hold it back as what stands does: it goes on, slower by what the breaking took, and takes what it broke out of a wall along.
      const taken = t.fixed ? out.reduce((sum, p) => sum + p.kilos, 0) : 0
      by.speed = went.multiplyScalar((keeps * by.kilos) / (by.kilos + taken || 1))
      if (!t.fixed) continue
      goesThrough(by)
      for (const p of out) p.kick(went)
    }
    if (!world) return
    fires.step(things, around, shares.rain ?? 0, STEP)
    glowing.step(things, STEP)
  }
  /** The deepest of the thick liquids at a place. */
  const thickAt = (x: number, z: number) => {
    let most: LabThickFelt | null = null
    for (const at of shares.liquids!) { const felt = at(x, z); if (felt && felt.depth > (most?.depth ?? 0)) most = felt }
    return most
  }
  /** What is hot lights what can burn. */
  function scorch(t: Thing) {
    if (t.burning || t.gone || t.broken || !t.stuff.burns || !t.radius) return
    // A fire that runs over the ground lights what stands by it.
    if (field.burning() && t.p.y - t.half.y < footingOf(stage.scene)(t.p.x, t.p.z) + 2 * metre) {
      let near = false
      field.without(loose3, () => { near = !!field.fire(t.p.x, t.p.z, t.radius) })
      if (near) return void fires.light(t, around)
    }
    const felt = around.thick && thickAt(t.p.x, t.p.z)
    if (felt && felt.heat > LIGHTS && miredIn(t, felt)) fires.light(t, around)
  }
  /** Reads where a thing is now. */
  function note(t: Thing) {
    if (!t.moves) return
    if (t.gel) {
      t.p0.copy(t.p)
      t.gel.keep()
      t.gel.body.centerOfMass(t.p)
      t.lin.copy(t.p).sub(t.p0).divideScalar(STEP)
      t.asleep = t.gel.body.isSleeping()
      return
    }
    if (!t.rigid) return
    const sleeps = t.rigid.isSleeping()
    if (sleeps && t.asleep) return
    t.p0.copy(t.p)
    t.q0.copy(t.q)
    t.rigid.translation(t.p)
    t.rigid.rotation(t.q)
    t.felt()
    t.asleep = sleeps
    t.drawn = false
    // What acted on it last would meet it once more as it wakes.
    if (sleeps) t.rigid.resetForces(false)
    if ((steps + t.id) % SINCE) return
    if (!sleeps && t.seen.p.distanceTo(t.p) + t.seen.q.angleTo(t.q) * t.radius > CREEPS * metre) t.rigid.wakeUp()
    t.seen.p.copy(t.p)
    t.seen.q.copy(t.q)
  }

  const [push, spot, one, two, arm] = [new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Vector3()]
  /** How fast a thing went at a place before the step. */
  const wentAt = (t: Thing | undefined, into: Vector3) => (t && !t.gel ? into.crossVectors(t.ang, arm.copy(spot).sub(t.p)).add(t.lin) : into.copy(t?.lin ?? into.set(0, 0, 0)))
  /** Tells of the hits of a step; gives back what breaks by them. */
  function meet(): Map<Thing, LabBreaking[]> {
    const broken = new Map<Thing, LabBreaking[]>()
    const hits: LabHit[] = []
    events!.drainContactForceEvents((e) => {
      const [ca, cb] = [e.collider1(), e.collider2()]
      const [a, b] = [byCollider.get(ca), byCollider.get(cb)]
      if (!a && !b) return
      e.maxForceDirection(push)
      const [x, y] = [world!.getCollider(ca), world!.getCollider(cb)]
      if (!x || !y) return
      spot.copy(a?.p ?? b!.p)
      world!.contactPair(x, y, (m) => { if (m.numSolverContacts()) spot.copy(m.solverContactPoint(0)!) })
      const speed = Math.abs(wentAt(a, one).sub(wentAt(b, two)).dot(push)) / metre
      if (!(speed > TOUCH)) return
      const hitter = a ?? b!
      if ((!a || !b) && hitter.moves) about?.struck(a ? cb : ca, hitter, one.copy(hitter.lin).normalize(), speed)
      const pair = `${Math.min(ca, cb)}/${Math.max(ca, cb)}`
      const last = touched.get(pair)
      touched.set(pair, steps)
      for (const [own, other] of [[a, b], [b, a]] as const) {
        if (!own || !other || !own.carried || other.fixed || speed < 2) continue
        free(own)
      }
      for (const [own, other] of [[a, b], [b, a]] as const) {
        if (!own || own.gel || own.breaks === Infinity) continue
        const heavy = other && !other.fixed && !other.carried ? other.kilos / (other.kilos + own.kilos) : 1
        const hard = speed * (own.fixed ? Math.min(1, ((other?.kilos ?? own.kilos) / (own.kilos || 1)) ** LIGHTER) : heavy ** LIGHTER)
        if (hard < own.breaks) continue
        const by = other?.moves ? other : null
        const all = broken.get(own) ?? []
        // Two shapes of one thing touch at two places, and make one hole.
        if (!all.some((hit) => hit.by === by)) broken.set(own, [...all, { fast: speed, by, went: other?.lin.clone() ?? null, keeps: Math.sqrt(1 - (own.breaks / hard) ** 2), hit: holeAt(spot, (other?.radius ?? 0) * HOLE * Math.min(WIDEST_HOLE, Math.sqrt(hard / own.breaks))) }])
      }
      if (last === undefined || steps - last > AGAIN) hits.push(a ? { a, b: b ?? null, speed } : { a: b!, b: null, speed })
    })
    if (steps % 600 === 0) for (const [pair, when] of touched) if (steps - when > AGAIN) touched.delete(pair)
    for (const hit of hits) for (const run of hitters) safely(() => run(hit))
    return broken
  }

  // ---- breaking, burning, blasts

  /** What still stands of a broken wall at a place. */
  function partAt(whole: Thing, at: Vector3): Thing | null {
    const left = things.filter((t) => t.wall && t.fixed && !t.gone && !t.broken && t.origin === (whole.origin ?? whole))
    const off = (t: Thing) => nearestOn(t, at).distanceTo(at)
    return left.reduce<Thing | null>((best, t) => (off(t) < (best ? off(best) : LEAST_HOLE * metre) ? t : best), null)
  }
  const meetsRim = ({ rigid }: Thing, groups: number) => { for (let i = 0; i < (rigid?.numColliders() ?? 0); i++) rigid!.collider(i).setCollisionGroups(groups) }
  function goesThrough(thing: Thing) {
    meetsRim(thing, PAST_RIM)
    clearing = [...clearing.filter((c) => c.thing !== thing), { thing, until: steps + CLEARS }]
  }
  /** A hole round a place, as wide as `radius` or as the least there is. */
  function holeAt(place: Vector3, radius: number): LabBroken {
    const [at, reach] = [place.clone(), Math.max(radius, LEAST_HOLE * metre)]
    return { at, reach, loosens: (p) => p.distanceTo(at) < reach }
  }
  /** Whether it breaks only where it is hit: what stands fixed and is one solid without hollows. A pane goes as a whole. */
  const standsOn = (t: Thing) => t.fixed && t.solids.length === 1 && t.stuff.into !== 'shards' && (!!t.solids[0]!.form || !!t.wall)
  /** `hit` is where; without it all of the thing comes apart. */
  function breakUp(thing: Thing, fast: number, hit?: LabBroken): Thing[] {
    if (thing.broken || thing.gone) return []
    if (!world) { later(() => { breakUp(thing, fast, hit) }); return [] }
    const local = hit && standsOn(thing) ? hit : null
    if (thing.gel || (thing.generation >= GENERATIONS && !thing.wall) || thing.radius < SMALLEST * metre) return []
    const chance = chanceOf(thing.id + 1)
    const large = thing.solids.reduce<Float32Array>((most, s) => (s.points.length > most.length ? s.points : most), new Float32Array())
    // Of a group, each shape is a piece by itself, and the largest breaks further.
    const room = MOST_LOOSE - loose()
    if (room < 2) return []
    const back = thing.q.clone().invert()
    const struck = local && { at: local.at.clone().sub(thing.p).applyQuaternion(back), reach: Math.min(local.reach, thing.radius / 4) }
    const cuts = struck ? piecesOf(thickened(large, metre), thing.stuff.into, Math.min(room, WALL_PIECES), chance, struck) : piecesOf(thickened(large, metre), thing.stuff.into, Math.min(room, thing.generation ? 4 : 14), chance)
    for (const s of thing.solids) if (s.points !== large && cuts.length < room) cuts.push(...piecesOf(s.points, thing.stuff.into, 1, chance))
    if (cuts.length < 2) return []
    // The piece that was struck comes out whatever its size.
    const closest = struck && cuts.reduce((best, one) => (one.at.distanceTo(struck.at) < best.at.distanceTo(struck.at) ? one : best))
    const comesOut = (cut: LabPiece) => !local || cut === closest || local.loosens(cut.at.clone().applyQuaternion(thing.q).add(thing.p))
    const plan = local && cuts.some((cut) => !comesOut(cut)) ? wallOf(cuts, thing.q) : null
    thing.broken = true
    thing.burning = false
    const look = thing.part.look()
    const material = thing.part.paint?.() ?? look?.material ?? new MeshStandardMaterial({ color: '#8d8780', roughness: 0.9 })
    const fit = (globalThis as { fx?: { fit?: (g: Mesh['geometry']) => void } }).fx?.fit
    const [lin, ang] = [thing.lin.clone(), thing.fixed ? new Vector3() : thing.ang.clone()]
    if (thing.fixed) lin.set(0, 0, 0)
    const pieces = cuts.map((cut) => {
      // Laid on where the piece was in the whole, or the bricks of a wall that still stands would shift against each other.
      if (fit) {
        fit(cut.geometry.translate(cut.at.x, cut.at.y, cut.at.z))
        cut.geometry.translate(-cut.at.x, -cut.at.y, -cut.at.z)
      }
      const mesh = new Mesh(cut.geometry, material)
      const away = cut.at.clone().sub(thing.middle).applyQuaternion(thing.q)
      mesh.quaternion.copy(thing.q)
      mesh.position.copy(cut.at).applyQuaternion(thing.q).add(thing.p)
      mesh.castShadow = mesh.receiveShadow = true
      mesh.userData.inWorld = true
      stage.scene.add(mesh)
      const speed = lin.clone().add(new Vector3().crossVectors(ang, away)).addScaledVector(away.normalize(), BURSTS * fast * metre * (0.5 + chance()))
      const stays = !!plan && !comesOut(cut)
      const given: LabThingOptions = { ...(stays ? { fixed: true } : { speed, spin: ang }), grip: thing.options.grip, bounce: thing.options.bounce, breaks: thing.options.breaks === undefined ? undefined : thing.breaks }
      const piece = new Thing(partOf(mesh), { ...given, ...(thing.material === 'ground' ? { material: 'stone' } : { material: thing.material }) }, keeper, ids++, true)
      piece.generation = stays ? Math.max(1, thing.generation) : thing.generation + 1
      piece.origin = thing.origin ?? thing
      piece.fuel = thing.fuel
      piece.heat = thing.heat
      return piece
    })
    unbuild(thing)
    thing.part.show(false)
    things.push(...pieces)
    for (const piece of pieces) build(piece)
    // One that is hollow, or was given a weight, has pieces that weigh as much as it did, and not as much as solid ones.
    const given = thing.options.weight ?? thing.loose?.weight
    const solid = given === undefined ? 0 : pieces.reduce((sum, p) => sum + p.kilos, 0)
    if (solid > 0) for (const piece of pieces) {
      piece.options.weight = (piece.kilos * given!) / solid
      if (piece.rigid) weigh(piece)
    }
    if (plan) {
      const parts = pieces.map((piece, i): LabWallPart => ({ thing: piece, founded: plan[i]!.founded, beside: new Set() }))
      plan.forEach(({ beside }, i) => { for (const k of beside) parts[i]!.beside.add(parts[k]!) })
      const all = thing.wall?.all ?? new Set<LabWallPart>()
      putIn(all, thing.wall?.part ?? null, parts)
      pieces.forEach((piece, i) => {
        if (piece.fixed) { meetsRim(piece, RIM); piece.wall = { all, part: parts[i]! } } else goesThrough(piece)
      })
    }
    comeDown(thing.wall ?? pieces.find((p) => p.wall)?.wall)
    for (const run of breakers) safely(() => run(thing, pieces))
    return pieces
  }
  /** What of a wall is held by nothing any more falls. */
  function comeDown(wall: Thing['wall'] | undefined) {
    if (!wall) return
    for (const part of fallen(wall.all)) {
      part.thing.hold(false)
      part.thing.wall = null
    }
    for (const part of wall.all) if (!part.thing.fixed || part.thing.gone || part.thing.broken) wall.all.delete(part)
  }
  /** What has burnt to its end falls apart, or is gone where nothing of it is left. */
  function burntOut(thing: Thing) {
    if (thing.gel || thing.material === 'paper' || thing.material === 'foam') return drop(thing)
    thing.part.char(1)
    for (const piece of breakUp(thing, 0)) { piece.fuel = 0; piece.part.char(1) }
  }
  /** `hide` is for what the world takes away; what the page took out of its scene is not in it anyway, and it may put it back. */
  function drop(thing: Thing, hide = true) {
    if (thing.gone) return
    unbuild(thing)
    thing.gone = true
    thing.burning = false
    if (hide) thing.part.show(false)
    comeDown(thing.wall)
  }
  function free(thing: Thing, speed?: Vector3) {
    if (!thing.carried || !thing.rigid) return
    thing.carried = false
    if (speed) thing.lin.copy(speed)
    thing.rigid.setBodyType(R!.RigidBodyType.Dynamic, true)
    thing.place()
    thing.loose?.freed?.()
  }

  /** The place of a thing that a blast meets it at: its middle, or of what stands fixed, which may be long, the nearest there is. */
  function nearestOn(t: Thing, from: Vector3): Vector3 {
    let best: Vector3 | null = null
    if (t.fixed && t.rigid) for (let i = 0; i < t.rigid.numColliders(); i++) {
      const met = t.rigid.collider(i).projectPoint(from, true)
      if (met && !(best && best.distanceTo(from) <= from.distanceTo(spot.copy(met.point)))) best = new Vector3().copy(met.point)
    }
    return best ?? t.position.add(t.gel ? push.set(0, 0, 0) : push.copy(t.middle).applyQuaternion(t.q))
  }
  const farFrom = (t: Thing, from: Vector3) => Math.max(0, nearestOn(t, from).distanceTo(from) - (t.fixed ? 0 : t.radius * 0.5))
  function blast(at: LabPoint, { reach = REACH * metre, power = 1, fire = true }: LabBlastOptions = {}): LabThing[] {
    const from = vec(at).clone()
    if (!world) { later(() => { blast(from, { reach, power, fire }) }); return [] }
    fires.ball(from, reach, fire && !around.submerged && around.air > 0)
    const struck: Thing[] = []
    for (const t of [...things]) {
      if (t.gone || t.broken || (t.fixed && t.breaks === Infinity)) continue
      const near = 1 - farFrom(t, from) / reach
      if (near <= 0) continue
      struck.push(t)
      shove(t, from, reach, near * near * power, fire && near > 0.45)
    }
    // The rest of the scene is told of it; the things of this world have had it.
    field.without(loose3, () => {
      field.strike({ id: field.next(), x: from.x, z: from.z, radius: reach, up: Math.max(0, from.y - footingOf(stage.scene)(from.x, from.z)), heat: fire && !around.submerged && around.air > 0 ? reach * 0.55 : 0, force: (far) => (far > reach ? 0 : power * (1 - (0.75 * far) / reach)) })
    })
    return struck.filter((t) => !t.gone)
  }
  /** Meets one thing with a blast from a place, as hard as `hard`: less behind something fixed. */
  function shove(t: Thing, from: Vector3, reach: number, hard: number, sets: boolean) {
    if (!world) return
    const nearest = nearestOn(t, from)
    const away = nearest.clone().sub(from)
    const far = away.length()
    const way = far > 1e-6 ? away.clone().divideScalar(far) : new Vector3(0, 1, 0)
    const wall = far > 0.1 * metre ? world.castRay(new R!.Ray(from, way), far, true, undefined, undefined, undefined, t.rigid ?? undefined, (c) => { const o = byCollider.get(c.handle); return !o || (o.fixed && o !== t) }) : null
    const share = wall && wall.timeOfImpact > 0 ? hard * SHIELDED : hard
    free(t)
    // From below, as the ground gives it back.
    way.y += 0.25
    const area = Math.PI * (t.radius / metre) ** 2 * 0.6
    const fast = Math.min(FASTEST_BLOWN, (BLAST * share * area) / (t.kilos || 1)) * metre
    const spin = chanceOf(t.id + 77)
    // Of a wall only so much as the blast is strong enough for.
    const whole = share / Math.max(1e-6, (1 - far / reach) ** 2)
    const hit = { at: nearest, reach: reach / 4, loosens: (p: Vector3) => BLAST_HITS * whole * Math.max(0, 1 - p.distanceTo(from) / reach) ** 2 >= t.breaks }
    if (BLAST_HITS * share >= t.breaks) for (const p of breakUp(t, 0, hit)) hurl(p, from, reach, fast)
    else if (t.moves) {
      t.kick(way.multiplyScalar(fast))
      if (t.rigid) t.spin = t.ang.clone().add(new Vector3(spin() - 0.5, spin() - 0.5, spin() - 0.5).multiplyScalar(Math.min(12, fast / (t.radius || 1))))
    }
    if (sets && !wall) fires.light(t, around)
  }
  function hurl(piece: Thing, from: Vector3, reach: number, fast: number) {
    const away = piece.position.sub(from)
    const near = Math.max(0.1, 1 - away.length() / reach)
    piece.kick(away.normalize().setY(away.y + 0.25).multiplyScalar(fast * near * 1.2))
  }

  // ---- the page

  function known1(mesh: Object3D): Thing | null {
    const t = known.get(mesh)
    return t && !Array.isArray(t) && !t.gone && !t.broken ? t : null
  }
  /** Takes a thing in; when there is no room it is one that never moves. */
  function enter(part: LabPart, given: LabThingOptions, spec: LabLoose | null = null): Thing {
    const thing = new Thing(part, given, keeper, ids++, opened, spec)
    if (!thing.fixed && things.length >= MOST_LOOSE && loose() >= MOST_LOOSE) {
      say(`At most ${MOST_LOOSE.toLocaleString('en')} things can move at once; the rest stay where they are.`)
      thing.gone = true
      return thing
    }
    things.push(thing)
    return thing
  }
  /** A page that keeps its mesh and not what add gave it means the thing all the same: `mesh.force(…)` ended a whole scene (2026-12-27). What three.js has under
   * the same name (remove, position), or the page has put there itself, stays. */
  function lend(mesh: Object3D) {
    for (const name of LENT) {
      if (name in mesh) continue
      const run = (...given: unknown[]) => { const thing = known1(mesh); if (thing) (thing[name] as (...given: unknown[]) => void).apply(thing, given) }
      Object.defineProperty(mesh, name, { value: run, configurable: true, writable: true })
    }
  }
  function add(what: Object3D, given: LabThingOptions = {}): Thing | Thing[] {
    const before = known.get(what)
    if (Array.isArray(before) && before.some((t) => !t.gone)) return before
    const same = known1(what)
    if (same) return same
    if (!what.parent) stage.scene.add(what)
    // What is in the world is moved and broken by it, not by what breaks plain meshes (ruin.ts).
    what.userData.inWorld = true
    const copies = what as InstancedMesh
    const [m, none] = [new Matrix4(), 1e-12]
    const made = copies.isInstancedMesh
      ? Array.from({ length: copies.count }, (_v, i) => i).filter((i) => { copies.getMatrixAt(i, m); return Math.abs(m.determinant()) > none }).map((i) => enter(copyOf(copies, i), given))
      : enter(partOf(what), given)
    if (!Array.isArray(made)) {
      lend(what)
      if (!made.gone) glowing.add(made, given.hot)
    }
    if (copies.isInstancedMesh) copies.frustumCulled = false
    known.set(what, made)
    return made
  }
  /** Takes a piece the world made itself out of the scene for good. */
  function discard(piece: Thing) {
    const mesh = piece.part.mesh as Mesh
    mesh.removeFromParent()
    mesh.geometry.dispose()
  }
  function reset() {
    for (const t of things) {
      if (t.pushedAside) shares.displace?.(t.pushedAside.x, t.pushedAside.z, t.pushedAside.radius, -t.pushedAside.volume)
      t.rigid = null
      if (t.gel) t.gel.restore()
      t.gel = null
      const { mesh } = t.part
      if (t.loose) t.loose.reset?.()
      else if (t.later && mesh) {
        if (t.generation) discard(t)
        else { known.delete(mesh); if ((mesh as InstancedMesh).isInstancedMesh !== true) mesh.removeFromParent() }
      }
    }
    glowing.reset()
    // What came in after the opening is not there at the opening.
    things = things.filter((t) => !t.later && !t.loose)
    for (const t of things) {
      const stayed = t.fixed
      const fixed = t.start?.fixed ?? t.fixed
      Object.assign(t, { gone: false, broken: false, heat: 0, burning: false, fuel: t.stuff.burns, wet: 0, goal: null, pushes: t.start?.pushes ?? null, pushedAside: null, waterline: -Infinity, fixed })
      t.part.show(true)
      t.part.char(0)
      if (t.part.mesh && !t.part.mesh.parent) stage.scene.add(t.part.mesh)
      if (!t.start) continue
      t.lin.copy(t.start.lin)
      t.ang.copy(t.start.ang)
      // What stays, and stayed, is where the page itself puts it.
      if (!fixed || !stayed) t.part.write(t.start.p, t.start.q)
    }
    joins = joins.filter((j) => !j.later)
    pulls = pulls.filter((p) => !p.later)
    floors = floors.filter((f) => !f.later)
    for (const j of joins) j.joint = null
    world?.free()
    world = null
    about = null
    wind.copy(firstWind)
    waiting = [...firsts]
    ids = firstIds
    owed = 0
    fires.clear()
  }

  const drawP = new Vector3()
  const drawQ = new Quaternion()
  function draw() {
    const share = Math.min(1, owed / STEP)
    for (const t of things) {
      if (t.gel && t.moves) t.gel.draw(t.asleep ? 1 : share)
      else if (t.rigid && (t.moves || (t.fixed && !t.options.fixed)) && !t.drawn) {
        t.part.write(drawP.lerpVectors(t.p0, t.p, t.asleep ? 1 : share), drawQ.slerpQuaternions(t.q0, t.q, t.asleep ? 1 : share))
        t.drawn = t.asleep
      }
    }
  }
  /** What lies in the water pushes it aside, and lets it back when it leaves: little by little, or the water would jump up and throw what lies in it. */
  function parted(dt: number) {
    if (!shares.displace) return
    const share = 1 - Math.exp(-dt / PARTS)
    for (const t of things) {
      const was = t.pushedAside
      if (!t.rigid || t.fixed || t.carried || (!was && !t.wet)) continue
      const volume = (was?.volume ?? 0) + (t.wet * t.volume * ASIDE - (was?.volume ?? 0)) * share
      const [near, same] = [was && Math.hypot(t.p.x - was.x, t.p.z - was.z) < 0.1 * was.radius, was && Math.abs(volume - was.volume) < 0.002 * t.volume]
      if (near && same) continue
      const radius = 1.4 * Math.max(t.half.x, t.half.y, t.half.z)
      if (was && near) shares.displace(was.x, was.z, was.radius, volume - was.volume)
      else {
        if (was) shares.displace(was.x, was.z, was.radius, -was.volume)
        shares.displace(t.p.x, t.p.z, radius, volume)
      }
      t.pushedAside = volume > 1e-3 * t.volume || t.wet ? (was && near ? { ...was, volume } : { x: t.p.x, z: t.p.z, radius, volume }) : null
    }
  }
  function frame(dt: number, time: number) {
    if (!R) { owed += dt; return }
    for (const t of things) if (!t.gone && t.part.gone()) drop(t, false)
    ready()
    owed += dt
    const due = Math.floor(owed / STEP + 1e-6)
    if (due) {
      for (const t of things) if (!t.gone && !t.broken) follow(t)
      solidsOf(stage.scene).fresh(time)
      about?.follow(things, due * STEP)
    }
    for (let k = due; k > 0 && world; k--) step(k)
    // Put back by the page from within a step: it begins anew with the next picture.
    if (!world) return
    owed = Math.max(0, owed - due * STEP)
    if (due) parted(due * STEP)
    draw()
    if (things.some((t) => t.gone && t.later && !t.loose)) things = things.filter((t) => {
      if (!t.gone || !t.later || t.loose) return true
      if (t.generation) discard(t)
      else if (t.mesh && known.get(t.mesh) === t) known.delete(t.mesh)
      return false
    })
  }

  const settled = starting.then((engine) => { R = engine }, () => { host.reportError(new Error('this browser cannot run the physics of this experiment')) })
  clock?.waitFor(settled)
  clock?.beforeRestart(reset)
  stage.onFrame(frame)

  /** The widest a house built of parts is, in metres. */
  const HOUSE_WIDE = 22
  const DOWNWIND = new Vector3(1, 0, 0)
  function look(from: LabPoint, way: LabPoint, far = 1e4 * metre) {
    if (!world || !R) return null
    const [start, dir] = [vec(from), vec(way).normalize()]
    const hit = world.castRay(new R.Ray(start, dir), far, true)
    return hit && { thing: byCollider.get(hit.collider.handle) ?? null, at: start.addScaledVector(dir, hit.timeOfImpact), away: hit.timeOfImpact }
  }

  // A house added only as something fixed to bump into is made of no material that breaks: built of parts, it is a house all the same.
  shares.sturdy = () => things.filter((t) => t.fixed && !t.gone && !t.broken && t.options.breaks !== false && (t.breaks !== Infinity || (t.material === 'ground' && t.solids.length >= BUILT)))
    .map((t) => ({ id: t.id, x: t.p.x, z: t.p.z, width: t.half.x * 2, depth: t.half.z * 2, height: t.half.y * 2, break: () => t.break(),
      // What is built of parts comes apart into its own parts, which look like it (ruin.ts); the world's own pieces of one shape did not.
      ...(t.solids.length >= BUILT && t.part.mesh ? { root: t.part.mesh, take: () => { unbuild(t); t.gone = true } } : {}) }))
  /** A tap on a thing (touch.ts). What the world holds to be unbreakable stays; a house built of parts comes apart as a flood or a blast has it. */
  function smash(of: LabThing, at?: Vector3): boolean {
    const thing = of as Thing
    const sturdy = shares.sturdy?.().find((s) => s.id === thing.id)
    if (sturdy?.root && sturdy.take && Math.max(sturdy.width, sturdy.depth) <= HOUSE_WIDE * metre) {
      if (!ruinsOf(stage).knock(sturdy.root, DOWNWIND)) return false
      sturdy.take()
      return true
    }
    return thing.breaks !== Infinity && breakUp(thing, 0, at && holeAt(at, HAND_HOLE * metre)).length > 0
  }
  shares.world = {
    look,
    smash,
    light: (thing) => { thing.burn(); return thing.burning },
    loose(spec): LabLooseHandle | null {
      const thing = enter(looseOf(spec), { material: spec.material, weight: spec.weight, speed: spec.speed, spin: spec.spin, breaks: spec.breaks }, spec)
      return thing.gone ? null : { thing, free: (speed) => free(thing, speed), back: () => { for (const t of things) if (t === thing || t.origin === thing) drop(t) } }
    },
    outOf(x, y, z, out, goes) {
      if (!world) return false
      let inside: RAPIER.Collider | null = null
      spot.set(x, y, z)
      world.intersectionsWithPoint(spot, (c) => { inside = c; return false })
      const met = (inside as RAPIER.Collider | null)?.projectPoint(spot, false)
      if (!met) return false
      out.copy(met.point)
      goes.copy(byCollider.get((inside as unknown as RAPIER.Collider).handle)?.lin ?? one.set(0, 0, 0))
      return true
    },
  }

  return {
    get things() { return things.filter((t) => !t.gone && !t.broken) },
    get ready() { return world !== null },
    place: name,
    get metre() { return metre },
    get wind() { return wind },
    set wind(to: Vector3) { vec(to, wind) },
    add: add as LabWorld['add'],
    floor(y = 0) { floors.push({ y, later: opened }); if (world) laid.push({ y, floor: layFloor(y) }) },
    pull(to, strength) {
      const from = to instanceof Thing ? to : !Array.isArray(to) && 'isObject3D' in to ? known1(to as Object3D) : null
      const place = new Vector3()
      const object = !from && !Array.isArray(to) && 'isObject3D' in to ? (to as Object3D) : null
      if (!from && !object) vec(to as LabPoint, place)
      pulls.push({ strength, from, of: object, later: opened, radius: () => (from ? Math.min(from.half.x, from.half.y, from.half.z) : 0), to: () => (from ? (from.gone || from.broken ? null : from.p) : object ? object.getWorldPosition(place) : place) })
      for (const t of things) t.rigid?.wakeUp()
    },
    join(a, b = null, given: LabJoinOptions = {}) {
      if (a instanceof Thing) joins.push({ a, b: b instanceof Thing ? b : null, options: given, joint: null, later: opened })
    },
    blast,
    onHit: (run) => { hitters.push(run) },
    onBreak: (run) => { breakers.push(run) },
    look,
    reset,
  }
}

/** Says something once in a line at the foot of the picture. */
function sayer(stage: LabStage) {
  const said = new Set<string>()
  return (line: string) => {
    const host = stage.renderer?.domElement?.parentElement
    if (said.has(line) || !host) return
    said.add(line)
    const note = document.createElement('div')
    note.textContent = line
    note.setAttribute('role', 'status')
    note.style.cssText = 'position:absolute;left:50%;bottom:8px;transform:translateX(-50%);max-width:90%;padding:4px 10px;border-radius:6px;background:rgb(16 20 28 / 80%);color:#d6dbe4;font:12px/1.4 system-ui,sans-serif;pointer-events:none'
    host.appendChild(note)
  }
}
