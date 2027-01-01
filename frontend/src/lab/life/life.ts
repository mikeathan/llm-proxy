import { bowled, knocked, upright } from './knock'
import type { LabSceneShares, LabStage } from '../../types/lab'
import type { LabLifeOptions, LabMember, LabSteered } from '../../types/lab/life'
import { randomOf, seedOf } from '../city/invent'
import { GAIT, isBeing } from './bodies'
import { herdOf } from './herd'
import { steered, wayRound } from './steer'
import { footingOf } from '../field/footing'
import { solidsOf } from '../field/solids'

// People and animals for any scene of the Lab (ADR-0196): fx.life(stage, options). They go about a place, or along a way, on the ground of the scene, keep out
// of water and off steep ground, go round what stands there and each other, rest and graze, and run from what they are told to fear. The people of a city are its own (city/street/folk.ts).

const MOST = 400
const AT_ONCE = 12
const SPREAD = 14
/** In metres: how near they come to where they go, and how high birds fly. */
const THERE = 0.6
const FLIES = 16
const TURNS = 2.6
/** The steepest they go up, as height over way. */
const STEEP = 0.75
const FEARS_S = 7
/** Who runs already turns from a new danger only within about so many seconds: with fire on every side, one that ran from the nearest flame of the moment went to and fro. */
const TURNS_FROM_S = 1.2
/** How deep water and how deep a thick liquid they still walk through, in metres. */
const [WADES, MIRE] = [0.25, 0.05]
/** How far ahead they look, in seconds of their way and at the least in times their own room, and how often, in seconds. */
const [LOOKS_S, LOOKS_ROOMS, LOOKS] = [1.2, 3, 0.2]
/** Who has come no nearer to where they go for so long, in seconds, gives it up. */
const GIVES_UP_S = 4
/** What goes faster than the first, in metres a second, and is larger than such a share of the body, throws one down who is in its way; else one makes room for a moment. */
const [BOWLS, BULK, MAKES_ROOM_S] = [1.5, 0.02, 0.8]
/** So many places are tried for each to begin at: about the place asked for, then ever farther round it, and at last standing close. */
const [TRIES, CLOSE] = [24, 0.5]

/** Animals that graze keep together within so many times their own room, for the square root of how many they are; they go on to another place after so long, in
 * seconds; and one that takes fright takes along those within so many times its room. */
const [HERDS, STAYS_S, TELLS] = [3, [25, 55], 12] as const

interface Mind { goalX: number; goalZ: number; rests: number; fear: number; fromX: number; fromZ: number; awayX: number; awayZ: number; leg: number; way: number; aside: number; steer: LabSteered; heads: number; looks: number; nearest: number; stuck: number }
const amount = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : usual)
const place = (v: unknown): v is readonly [number, number] => Array.isArray(v) && v.length >= 2 && Number.isFinite(v[0]) && Number.isFinite(v[1])

export function life(stage: LabStage, given: LabLifeOptions = {}) {
  const options = given ?? {}
  const shares = stage.scene.userData as LabSceneShares
  const kind = isBeing(options.kind) ? options.kind : 'person'
  const count = Math.max(1, Math.min(MOST, Math.floor(amount(options.count, AT_ONCE))))
  const metre = amount(options.metre, shares.metre ?? shares.land?.metre ?? 1)
  const [middleX, middleZ] = place(options.at) ? options.at : [0, 0]
  const spread = amount(options.spread, SPREAD * metre)
  const path = Array.isArray(options.path) ? options.path.filter(place) : []
  const goes = options.walks !== false
  const flies = kind === 'bird'
  const seed = seedOf(options.seed)
  const { walks, runs } = GAIT[kind]
  const grazes = kind !== 'person' && kind !== 'dog' && !flies
  const herd = herdOf(kind, count, metre, seed)
  stage.scene.add(herd.mesh)
  const [footing, solids] = [footingOf(stage.scene), solidsOf(stage.scene)]
  const { room, tall } = herd
  const own = { count, room, at: (i: number) => (herd.members[i]!.gone ? null : herd.members[i]!) }
  if (!flies) solids.join(own)
  const known = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
  const groundAt = (x: number, z: number) => (options.ground ? known(options.ground(x, z)) : footing(x, z))
  let random = randomOf(seed)
  const packs = grazes && goes && path.length < 2
  const about = packs ? Math.min(spread, HERDS * room * Math.sqrt(count)) : spread
  /** Where the herd is at present, and for how much longer. */
  const pasture = { x: middleX, z: middleZ, stays: 0 }

  const dry = (x: number, z: number) => {
    const felt = shares.sea?.(x, z) ?? shares.water?.(x, z)
    if (felt && felt.depth > WADES * metre) return false
    // Neither through a lake that is painted on the land, nor into lava or tar.
    if (shares.land?.lake?.(x, z) || shares.liquids?.some((at) => (at(x, z)?.depth ?? 0) > MIRE * metre)) return false
    const level = shares.land?.level
    return level === null || level === undefined || groundAt(x, z) > level - 0.2 * metre
  }
  /** Whether one could go to a place, as far as harm, water and the slope of the ground are concerned. */
  const passable = (m: LabMember, x: number, z: number) => {
    const long = Math.hypot(x - m.x, z - m.z) || 1
    // Nobody who is out of it goes back to where harm was done.
    if (shares.field?.alarm(x, z) && !shares.field.alarm(m.x, m.z)) return false
    if (shares.field?.scorched(x, z) && !shares.field.scorched(m.x, m.z)) return false
    return Math.abs(groundAt(x, z) - groundAt(m.x, m.z)) / long < STEEP && dry(x, z)
  }
  /** Whether nobody else is there. One who is already too near may still go away. */
  function alone(m: LabMember, i: number, x: number, z: number): boolean {
    let met = false
    solids.near(x, z, room, (ox, oz, _room, of, k) => { met ||= !(of === own && k === i) && Math.hypot(x - ox, z - oz) < Math.hypot(m.x - ox, m.z - oz) })
    return !met
  }
  const blocked = (x: number, z: number, from: number, wide = room) => solids.at(x, z, wide, solids.rise(x, z, groundAt(x, z), from), tall)
  /** Whether one may go there; one who is shut in by something that came may go anywhere out of it. */
  const free = (m: LabMember, i: number, x: number, z: number, within: boolean) => passable(m, x, z) && alone(m, i, x, z) && (within || !blocked(x, z, m.y))
  const somewhere = (wider = 0) => { const [far, turn] = [(about + wider) * Math.sqrt(random()), random() * Math.PI * 2]; return [pasture.x + Math.cos(turn) * far, pasture.z + Math.sin(turn) * far] as const }
  const minds = herd.members.map((): Mind => ({ goalX: 0, goalZ: 0, rests: 0, fear: 0, fromX: 0, fromZ: 0, awayX: 0, awayZ: 0, leg: 0, way: 1, aside: 0, steer: steered(), heads: 0, looks: 0, nearest: Infinity, stuck: 0 }))

  /** Somewhere to go that is no water and no wall, as far as a few tries find it. */
  function goTo(mind: Mind) {
    let spot = somewhere()
    for (let k = 0; k < 6 && (!dry(...spot) || blocked(...spot, groundAt(...spot))); k++) spot = somewhere()
    Object.assign(mind, { goalX: spot[0], goalZ: spot[1], nearest: Infinity, stuck: 0 })
  }
  /** The herd goes on to another place, one after the other. */
  function moveOn(first = false) {
    pasture.stays = STAYS_S[0] + random() * (STAYS_S[1] - STAYS_S[0])
    for (let k = 0; k < TRIES; k++) {
      const [far, turn] = [(spread - about) * Math.sqrt(random()), random() * Math.PI * 2]
      const [x, z] = [middleX + Math.cos(turn) * far, middleZ + Math.sin(turn) * far]
      if (!dry(x, z) || blocked(x, z, groundAt(x, z))) continue
      Object.assign(pasture, { x, z })
      break
    }
    if (!first) for (const mind of minds) if (!mind.fear) { mind.rests = random() * 5; goTo(mind) }
  }
  /** One takes fright, and with it those of its herd that are near, and those near them. */
  function scare(i: number, fromX: number, fromZ: number, dt = Infinity) {
    const [mind, m] = [minds[i]!, herd.members[i]!]
    const calm = mind.fear <= 0
    const [dx, dz] = [m.x - fromX, m.z - fromZ]
    const now = Math.hypot(dx, dz) || 1
    const by = calm ? 1 : Math.min(1, dt / TURNS_FROM_S)
    // Kept as it adds up and not made as long as one each time, or who ran straight at a danger would never turn round.
    mind.awayX += (dx / now - mind.awayX) * by
    mind.awayZ += (dz / now - mind.awayZ) * by
    const far = Math.hypot(mind.awayX, mind.awayZ)
    // As far off as the new one is, on the side that is run from.
    if (far > 1e-3) [fromX, fromZ] = [m.x - (mind.awayX / far) * now, m.z - (mind.awayZ / far) * now]
    Object.assign(mind, { fear: FEARS_S, fromX, fromZ })
    if (calm && packs) herd.members.forEach((o, j) => { if (!o.gone && minds[j]!.fear <= 0 && Math.hypot(o.x - m.x, o.z - m.z) < TELLS * room) scare(j, fromX, fromZ) })
  }
  /** How steep the ground is under one, along where it looks and to its side. */
  function lie(m: LabMember) {
    const [c, s, by] = [Math.cos(m.turn), Math.sin(m.turn), room * 0.7]
    const rise = (dx: number, dz: number) => Math.max(-STEEP, Math.min(STEEP, (groundAt(m.x + dx * by, m.z + dz * by) - groundAt(m.x - dx * by, m.z - dz * by)) / (2 * by)))
    Object.assign(m, { rises: rise(c, -s), leans: rise(s, c) })
  }
  /** A place to begin at for one, where nothing stands and none of those before; null where there is no room left. */
  function begin(i: number, first: readonly [number, number]): readonly [number, number] | null {
    let spot = first
    for (let k = 0; k < 3 * TRIES; k++) {
      const wide = k < 2 * TRIES ? room : CLOSE * room
      const fits = dry(...spot) && !blocked(...spot, groundAt(...spot), wide) && !herd.members.some((o, j) => j < i && !o.gone && Math.hypot(o.x - spot[0], o.z - spot[1]) < 2 * wide)
      let met = !fits
      if (!met) solids.near(...spot, wide, (_x, _z, _room, of) => { met ||= of !== own })
      if (!met) return spot
      spot = somewhere(k < 2 * TRIES ? Math.max(0, k - TRIES) * room : 0)
    }
    return null
  }
  /** How far along the path one is, from where the next leg goes on. */
  function onPath(mind: Mind): readonly [number, number] {
    const at = random() * (path.length - 1)
    mind.leg = Math.min(path.length - 1, Math.floor(at) + 1)
    const [a, b, t] = [path[mind.leg - 1]!, path[mind.leg]!, at % 1]
    return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t]
  }

  let settled = false
  /** Where each begins: found with the first step, when the page has set up what stands there. */
  function settle() {
    settled = true
    random = randomOf(seed)
    Object.assign(pasture, { x: middleX, z: middleZ })
    if (packs) moveOn(true)
    herd.members.forEach((m, i) => {
      const mind = minds[i]!
      Object.assign(mind, { rests: random() * 5, fear: 0, way: 1, aside: (random() - 0.5) * 1.6 * metre, steer: steered(), looks: random() * LOOKS, nearest: Infinity, stuck: 0 })
      upright(m)
      Object.assign(m, { gone: false, speed: 0, bows: 0, turn: random() * Math.PI * 2 })
      let spot = somewhere()
      if (path.length > 1) {
        for (let k = 0; k < TRIES && (!k || blocked(...spot, groundAt(...spot)) || herd.members.some((o, j) => j < i && !o.gone && Math.hypot(o.x - spot[0], o.z - spot[1]) < 2 * room)); k++) spot = onPath(mind)
        mind.rests = 0
      } else if (!flies) {
        const found = begin(i, spot)
        if (!found) { m.gone = true; return }
        spot = found
      }
      [m.x, m.z] = spot
      const ground = groundAt(m.x, m.z)
      m.y = solids.rise(m.x, m.z, ground, ground)
      if (!flies) lie(m)
      mind.heads = m.turn
      goTo(mind)
    })
    solids.stir()
  }
  function aim(m: LabMember, mind: Mind) {
    if (mind.fear > 0) return Object.assign(mind, { goalX: m.x + (m.x - mind.fromX), goalZ: m.z + (m.z - mind.fromZ) })
    if (path.length < 2) return mind
    const to = path[mind.leg]!
    return Object.assign(mind, { goalX: to[0] + mind.aside, goalZ: to[1] + mind.aside })
  }
  function arrive(mind: Mind) {
    Object.assign(mind, { nearest: Infinity, stuck: 0 })
    if (path.length > 1) {
      if (!path[mind.leg + mind.way]) mind.way = -mind.way
      mind.leg += mind.way
      return
    }
    mind.rests = 2 + random() * (grazes ? 12 : 5)
    goTo(mind)
  }
  function walk(m: LabMember, i: number, mind: Mind, dt: number) {
    mind.fear = Math.max(0, mind.fear - dt)
    if (!mind.fear) mind.awayX = mind.awayZ = 0
    mind.rests = mind.fear ? 0 : Math.max(0, mind.rests - dt)
    const still = !goes && !mind.fear
    m.bows += ((grazes && (mind.rests > 0.8 || still) ? 1 : 0) - m.bows) * Math.min(1, dt * 1.6)
    if (still || mind.rests > 0) { m.speed = 0; return }
    const { goalX, goalZ } = aim(m, mind)
    const [dx, dz] = [goalX - m.x, goalZ - m.z]
    const off = Math.hypot(dx, dz)
    if (!mind.fear && off < THERE * metre + room) return arrive(mind)
    // Who comes no nearer, for a wall all round it or someone who stands there, gives it up.
    if (off < mind.nearest - 0.3 * metre) Object.assign(mind, { nearest: off, stuck: 0 })
    else if ((mind.stuck += dt) > GIVES_UP_S && !mind.fear) return arrive(mind)
    const fast = (mind.fear ? runs : walks) * metre
    const within = blocked(m.x, m.z, m.y)
    mind.looks -= dt
    mind.steer.keeps -= dt
    if (mind.looks <= 0) {
      mind.looks = LOOKS
      const ahead = Math.min(off, Math.max(fast * LOOKS_S, LOOKS_ROOMS * room))
      mind.heads = wayRound(mind.steer, m.x, m.z, Math.atan2(-dz, dx), ahead, room, (x, z) => free(m, i, x, z, within)) ?? NaN
    }
    // Shut in on all sides: one waits until there is a way.
    if (Number.isNaN(mind.heads)) { m.speed = 0; return }
    const turn = Math.atan2(Math.sin(mind.heads - m.turn), Math.cos(mind.heads - m.turn))
    m.turn += Math.max(-1, Math.min(1, turn * 2)) * TURNS * dt * (mind.fear ? 2.5 : 1)
    m.speed = fast * Math.max(0.15, Math.cos(turn))
    const [x, z] = [m.x + Math.cos(m.turn) * m.speed * dt, m.z - Math.sin(m.turn) * m.speed * dt]
    if (free(m, i, x, z, within)) { m.x = x; m.z = z; lie(m); return }
    m.speed = 0
    mind.looks = 0
  }
  /** Birds glide in wide rings, each in its own, and beat their wings now and then. */
  function fly(m: LabMember, i: number, time: number, dt: number) {
    const own = (i * 0.618034) % 1
    const wide = spread * (0.45 + 0.55 * own)
    const turn = (time * walks * metre) / wide * (i % 4 ? 1 : -1) + own * 6.28
    const [x, z] = [middleX + Math.cos(turn) * wide, middleZ + Math.sin(turn) * wide * 0.8]
    if (dt) m.turn = Math.atan2(-(z - m.z), x - m.x)
    Object.assign(m, { x, z, y: groundAt(middleX, middleZ) + metre * (FLIES * (0.7 + 0.8 * own) + Math.sin(time * 0.7 + i) * 1.5), speed: walks * metre * (Math.sin(time * 0.5 + i * 2.1) > 0 ? 1 : 0.12) })
  }
  /** Something that moves is upon one: it throws one down, or one makes room. */
  function met(m: LabMember, mind: Mind) {
    const coming = solids.comes(m.x, m.z, room, m.y, tall)
    if (!coming) return
    if (Math.hypot(coming.runX, coming.runZ) > BOWLS * metre && coming.bulk > BULK * 4 * room * room * tall) bowled(m)
    else if (mind.fear <= 0) Object.assign(mind, { fear: MAKES_ROOM_S, fromX: coming.x, fromZ: coming.z })
  }
  let waits = true
  stage.onFrame((dt, time) => {
    if (!flies) solids.fresh(time)
    // What grows on the land is planted with the first picture, after this: they then begin anew, beside it.
    if (waits && !flies) shares.land?.planted?.(() => { settle(); herd.show(0) })
    waits = false
    if (!settled) settle()
    if (packs && (pasture.stays -= dt) <= 0) moveOn()
    herd.members.forEach((m, i) => {
      if (m.gone) return
      const harm = shares.field?.alarm(m.x, m.z)
      // A bird leaves altogether; on foot one makes off.
      if (harm?.gone || (harm && flies)) { m.gone = true; return }
      if (flies) return fly(m, i, time, dt)
      if (!m.lies || m.lies <= 0) met(m, minds[i]!)
      if (knocked(m, harm ?? null, dt)) { if (harm) scare(i, harm.x, harm.z, dt); return }
      if (harm) scare(i, harm.x, harm.z, dt)
      // The ground moves under all of them: each makes off its own way.
      else if (shares.field?.shaking() && minds[i]!.fear <= 0) Object.assign(minds[i]!, { fear: FEARS_S, fromX: m.x - Math.cos(i * 2.4), fromZ: m.z - Math.sin(i * 2.4) })
      walk(m, i, minds[i]!, dt)
      m.y = solids.rise(m.x, m.z, groundAt(m.x, m.z), m.y)
    })
    herd.show(dt)
  })
  stage.onRestart?.(() => { settled = false })
  return {
    mesh: herd.mesh, members: herd.members, metre,
    /** They run from a place, those within so far of it. */
    flee(x: number, z: number, radius = Infinity) {
      herd.members.forEach((m, i) => { if (Math.hypot(m.x - x, m.z - z) < radius) scare(i, x, z) })
    },
    /** Takes away those within so far of a place, until the next start. Gives back how many. */
    remove(x: number, z: number, radius: number) {
      const taken = herd.members.filter((m) => !m.gone && Math.hypot(m.x - x, m.z - z) < radius)
      for (const m of taken) m.gone = true
      return taken.length
    },
    reset() { settled = false },
  }
}
