import { knocked, upright } from './knock'
import type { LabSceneShares, LabStage } from '../../types/lab'
import type { LabLifeOptions, LabMember } from '../../types/lab/life'
import { randomOf, seedOf } from '../city/invent'
import { GAIT, isBeing } from './bodies'
import { herdOf } from './herd'

// People and animals for any scene of the Lab (ADR-0196): fx.life(stage, options). They go about a place, or along a way, on the ground of the scene, keep out
// of water and off steep ground, rest and graze, and run from what they are told to fear. The people of a city are its own (city/folk.ts).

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

interface Mind { goalX: number; goalZ: number; rests: number; fear: number; fromX: number; fromZ: number; leg: number; way: number; aside: number; startX: number; startZ: number }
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
  const known = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
  const groundAt = (x: number, z: number) => known(options.ground ? options.ground(x, z) : shares.land?.heightAt(x, z))
  let random = randomOf(seed)

  const dry = (x: number, z: number) => {
    const felt = shares.sea?.(x, z) ?? shares.water?.(x, z)
    if (felt && felt.depth > 0.25 * metre) return false
    const level = shares.land?.level
    return level === null || level === undefined || groundAt(x, z) > level - 0.2 * metre
  }
  const free = (m: LabMember, x: number, z: number) => {
    if (flies) return true
    const long = Math.hypot(x - m.x, z - m.z) || 1
    // Nobody who is out of it goes back to where harm was done.
    if (shares.field?.alarm(x, z) && !shares.field.alarm(m.x, m.z)) return false
    if (shares.field?.scorched(x, z) && !shares.field.scorched(m.x, m.z)) return false
    return Math.abs(groundAt(x, z) - m.y) / long < STEEP && dry(x, z) && !shares.land?.taken?.(x, z, 0.35 * metre)
  }
  const somewhere = () => { const [far, turn] = [spread * Math.sqrt(random()), random() * Math.PI * 2]; return [middleX + Math.cos(turn) * far, middleZ + Math.sin(turn) * far] as const }
  const minds = herd.members.map((): Mind => ({ goalX: 0, goalZ: 0, rests: 0, fear: 0, fromX: 0, fromZ: 0, leg: 0, way: 1, aside: 0, startX: 0, startZ: 0 }))

  let settled = false
  /** Where each begins: found with the first step, when the page has set up what stands there. */
  function settle() {
    settled = true
    random = randomOf(seed)
    herd.members.forEach((m, i) => {
      const mind = minds[i]!
      Object.assign(mind, { rests: random() * 5, fear: 0, way: 1, aside: (random() - 0.5) * 1.6 * metre })
      upright(m)
      Object.assign(m, { gone: false, speed: 0, bows: 0, turn: random() * Math.PI * 2 })
      let spot: readonly [number, number] = somewhere()
      if (path.length > 1) {
        const at = random() * (path.length - 1)
        mind.leg = Math.min(path.length - 1, Math.floor(at) + 1)
        const [a, b, t] = [path[mind.leg - 1]!, path[mind.leg]!, at % 1]
        spot = [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t]
        mind.rests = 0
      } else for (let k = 0; k < 24 && !flies && (!dry(...spot) || shares.land?.taken?.(...spot, 0.5 * metre)); k++) spot = somewhere();
      [m.x, m.z] = spot
      m.y = groundAt(m.x, m.z)
      ;[mind.goalX, mind.goalZ] = somewhere()
    })
  }
  function aim(m: LabMember, mind: Mind) {
    if (mind.fear > 0) return Object.assign(mind, { goalX: m.x + (m.x - mind.fromX), goalZ: m.z + (m.z - mind.fromZ) })
    if (path.length < 2) return mind
    const to = path[mind.leg]!
    return Object.assign(mind, { goalX: to[0] + mind.aside, goalZ: to[1] + mind.aside })
  }
  function arrive(mind: Mind) {
    if (path.length > 1) {
      if (!path[mind.leg + mind.way]) mind.way = -mind.way
      mind.leg += mind.way
      return
    }
    mind.rests = 2 + random() * (grazes ? 12 : 5)
    ;[mind.goalX, mind.goalZ] = somewhere()
  }
  function walk(m: LabMember, mind: Mind, dt: number) {
    mind.fear = Math.max(0, mind.fear - dt)
    mind.rests = mind.fear ? 0 : Math.max(0, mind.rests - dt)
    const still = !goes && !mind.fear
    m.bows += ((grazes && (mind.rests > 0.8 || still) ? 1 : 0) - m.bows) * Math.min(1, dt * 1.6)
    if (still || mind.rests > 0) { m.speed = 0; return }
    const { goalX, goalZ } = aim(m, mind)
    const [dx, dz] = [goalX - m.x, goalZ - m.z]
    if (!mind.fear && Math.hypot(dx, dz) < THERE * metre) return arrive(mind)
    const want = Math.atan2(-dz, dx)
    const off = Math.atan2(Math.sin(want - m.turn), Math.cos(want - m.turn))
    m.turn += Math.max(-1, Math.min(1, off * 2)) * TURNS * dt * (mind.fear ? 2.5 : 1)
    m.speed = (mind.fear ? runs : walks) * metre * Math.max(0.15, Math.cos(off))
    const [x, z] = [m.x + Math.cos(m.turn) * m.speed * dt, m.z - Math.sin(m.turn) * m.speed * dt]
    if (free(m, x, z)) { m.x = x; m.z = z; return }
    m.speed = 0
    m.turn += 1.4 * dt * TURNS
    if (path.length < 2 && random() < dt * 2) [mind.goalX, mind.goalZ] = somewhere()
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
  stage.onFrame((dt, time) => {
    if (!settled) settle()
    herd.members.forEach((m, i) => {
      if (m.gone) return
      const harm = shares.field?.alarm(m.x, m.z)
      // A bird leaves altogether; on foot one makes off.
      if (harm?.gone || (harm && flies)) { m.gone = true; return }
      if (flies) return fly(m, i, time, dt)
      if (knocked(m, harm ?? null, dt)) { if (harm) Object.assign(minds[i]!, { fear: FEARS_S, fromX: harm.x, fromZ: harm.z }); return }
      if (harm) Object.assign(minds[i]!, { fear: FEARS_S, fromX: harm.x, fromZ: harm.z })
      // The ground moves under all of them: each makes off its own way.
      else if (shares.field?.shaking() && minds[i]!.fear <= 0) Object.assign(minds[i]!, { fear: FEARS_S, fromX: m.x - Math.cos(i * 2.4), fromZ: m.z - Math.sin(i * 2.4) })
      walk(m, minds[i]!, dt)
      m.y = groundAt(m.x, m.z)
    })
    herd.show(dt)
  })
  stage.onRestart?.(() => { settled = false })
  return {
    mesh: herd.mesh, members: herd.members, metre,
    /** They run from a place, those within so far of it. */
    flee(x: number, z: number, radius = Infinity) {
      herd.members.forEach((m, i) => { if (Math.hypot(m.x - x, m.z - z) < radius) Object.assign(minds[i]!, { fear: FEARS_S, fromX: x, fromZ: z }) })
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
