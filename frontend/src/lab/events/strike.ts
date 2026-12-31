import { ruinsOf } from './ruin'
import { fieldOf } from '../field/field'
import { footingOf } from '../field/footing'
import { IcosahedronGeometry, Mesh, MeshStandardMaterial, PointLight, Vector3 } from 'three'
import { bombSize, meteorSize } from './blastSize'
import { burst } from '../burst/burst'
import { particles } from '../looks/particles'
import { isSmall } from '../small'
import { vec } from '../vec'
import type { LabFrameClock, LabSceneShares, LabStage } from '../../types/lab'
import type { LabCityForce } from '../../types/lab/physics'
import type { LabBlastSize, LabStrike, LabStrikeOptions } from '../../types/lab/strike'

// A meteor or a great bomb that goes off, for the Lab's stage (ADR-0210): fx.strike(stage, options). The page says how large it is, and all that follows is by
// that (blastSize.ts): the flash, the ball of fire, the front that runs out and brings down what it reaches, the crater, the fires, the cloud that climbs and
// spreads, the dark that comes over the sky, and the camera that draws back to take it in. Left to a page, the distances were guesses, ten to a hundred times
// too small.

/** Bombs that have been set off, in kilotons. */
export const BOMBS: Record<string, number> = {
  'Hiroshima, 1945 (15 kt)': 15,
  'Nagasaki, 1945 (21 kt)': 21,
  'W76 warhead (100 kt)': 100,
  'W88 warhead (475 kt)': 475,
  'B83 bomb (1.2 Mt)': 1200,
  'Ivy Mike, 1952 (10 Mt)': 10_400,
  'Castle Bravo, 1954 (15 Mt)': 15_000,
  'Tsar Bomba, 1961 (50 Mt)': 50_000,
}
/** Of those, the ones that went off high in the air. */
const IN_THE_AIR = new Set(['Hiroshima, 1945 (15 kt)', 'Nagasaki, 1945 (21 kt)', 'Tsar Bomba, 1961 (50 Mt)'])
/** How high an air burst goes off, in what it flattens. */
const HIGH = 0.3
/** Seconds in which the front reaches the last wooden house and the last window, and the cloud its height. Real ones take a minute or more. */
const [FLATTENS_S, BREAKS_S, CLIMBS_S] = [6, 11, 14]
/** The front that is seen: it sets out fast and slows for ever, by so much of its time and to this power, so that it never halts where the harm ends. */
const [SLOWS_S, SLOWS] = [2, 0.8]
/** Its dust is drawn out to so many times what is seen, ever thinner. */
const OUT_OF_SIGHT = 3
/** How hard the middle is met, the last tall house, the last wooden one and the last window (city.hit). */
const HARD = [1.25, 0.8, 0.6, 0.2]
/** For so long dust drifts over what was flattened, by so many puffs a second. */
const [DRIFTS_S, DRIFTS] = [75, 10]
/** Pale smoke goes up from so many places in the ruin for as long, so many puffs a second: from far off it is what shows that the ground is wreckage. */
const [COLUMNS, SMOKES] = [8, 16]
/** How often the front is told of as it goes on. */
const EVERY = 0.12
/** The camera draws back to see so much from the middle, in metres, at least and at most. A blast that flattens less than a few streets is seen whole in so many
 * times what it flattens: a ton of explosive is no small atom bomb with a cloud over the whole valley. */
const SEEN = { least: 700, small: 3, smallest: 20, plain: 4000, more: 0.25, most: 13_000 }
/** How many times as far as usual the air is clear after a great blast: any farther, and the straight edge of the drawn land shows against the sky. */
const CLEAREST = 7
/** How far it draws back, in what is to be seen, and how high it looks from. */
const [BACK, UP] = [2.3, 0.42]
/** For a meteor it stands as far off as takes in its cloud from foot to top, so many times that height, and never nearer than so many craters' radii; it looks
 * down from lower, so that the ruin shows its broken houses and not a plan of them. A screen taller than wide stands farther off, by up to so much. */
const [METEOR_BACK, METEOR_CRATERS, METEOR_UP, TALL_MOST] = [1.75, 5, 0.34, 1.5]
/** How high the cloud of one kiloton climbs, in metres; drawn no higher than so much of what is seen. */
const CLOUD = 2900
const TALLEST = 0.85
const PUFFS = { cap: 2200, stem: 700, ground: 1600, pall: 220 }
/** For so many seconds the cloud is brown with what the fire ball made of the air, and glows from within; then it turns white where water freezes in it. */
const [BROWN_S, GLOW_S] = [14, 7]
/** So long the stem is fed after the cloud has climbed, by so many puffs a second. */
const [FED_S, FEEDS] = [30, 14]
/** Once up, the ring stops rolling over so many seconds and the wind takes the cloud: the higher the faster, so that it leans, tears and thins away. A real one
 * takes an hour; here all of it is gone within two minutes. */
const ROLLS_S = 10
/** How fast the wind takes the head where the page has none of its own, as a share of what is seen a second. */
const DRIFTS_OFF = 0.012
const DUSK = 0.65
const FLASH_S = 1.4
/** A meteor is seen to fall for so long, from so far up in what is seen, at this slant. */
const FALLS_S = 2.6
const FROM = 1.6
const [HOT, WARM, DUST, SOOT, ASH] = ['#ffd9a0', '#ff6a1e', '#a8957c', '#5c534b', '#8a7d70']
const [PALE, GREY, FRONT] = ['#e9e2d8', '#bfb4a7', '#d8ccb6']

const eased = (t: number) => 1 - (1 - Math.min(1, Math.max(0, t))) ** 2
const metres = (m: number) => (m < 950 ? `${Math.round(m / 10) * 10} m` : `${m < 9500 ? (m / 1000).toFixed(1) : Math.round(m / 1000)} km`)

export function wordsOf(s: LabBlastSize): string {
  const yields = s.kilotons < 1000 ? `${Math.round(s.kilotons)} kilotons` : `${(s.kilotons / 1000).toFixed(s.kilotons < 1e4 ? 1 : 0)} megatons`
  const times = s.hiroshimas < 2 ? '' : `, ${Math.round(s.hiroshimas).toLocaleString('en')} times the Hiroshima bomb`
  const hole = s.crater > 5 ? `a crater ${metres(s.crater * 2)} wide if it goes off on the ground, ` : s.airburst ? 'it bursts in the air and digs no crater, ' : ''
  return `${yields}${times}: ${hole}wooden houses flattened to ${metres(s.flattened)}, fires to ${metres(s.fire)}, windows broken to ${metres(s.windows)}. Rough figures.`
}

const sizeOf = (o: LabStrikeOptions): LabBlastSize => {
  const kt = o.kilotons ?? (o.bomb !== undefined ? BOMBS[o.bomb] : undefined)
  return o.meteor || kt === undefined ? meteorSize(o.meteor) : bombSize(kt, o.burst ? o.burst === 'air' : o.kilotons === undefined && IN_THE_AIR.has(o.bomb!))
}

export function strike(stage: LabStage, given: LabStrikeOptions = {}, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabStrike {
  const shares = stage.scene.userData as LabSceneShares
  const ruins = ruinsOf(stage)
  const field = fieldOf(stage, clock)
  const footing = footingOf(stage.scene)
  let shot = 0
  let options: LabStrikeOptions = given ?? {}
  let size = sizeOf(options)
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  const share = isSmall() ? 0.5 : 1
  /** Metres of what is seen, the height of the cloud and the width of its head, in the scene's units. */
  const measures = () => {
    // All of what it flattens while that is a few kilometres; beyond, ever more slowly, or the city would be a dot. Never less than the crater needs.
    const reach = size.flattened * 1.1
    const drawn = reach < SEEN.plain ? reach : SEEN.plain * (reach / SEEN.plain) ** SEEN.more
    const least = Math.max(SEEN.smallest, Math.min(SEEN.least, size.flattened * SEEN.small))
    const seen = Math.min(SEEN.most, Math.max(least, drawn, size.crater * 2.5))
    // What is smaller is over sooner: its front is as fast as any other, and its cloud climbs by the root of its height, as all that is lighter than the air does.
    const quick = Math.min(1, seen / SEEN.least)
    const height = Math.min(CLOUD * size.kilotons ** 0.25, seen * TALLEST) * metre()
    return { seen: seen * metre(), height, wide: height * 0.42, quick, climbs: CLIMBS_S * Math.sqrt(quick), breaks: BREAKS_S * quick, flattens: FLATTENS_S * quick }
  }
  let shape = measures()
  const at = new Vector3()
  let age = -1
  let since = 0

  /** The air of the cloud: up the middle and out over the top, down outside and in below, round a ring that climbs and widens. */
  const climb = () => {
    const t = Math.min(1, age / shape.climbs)
    return { high: shape.height * eased(t), wide: shape.wide * (0.25 + 0.75 * eased(t)) + shape.wide * 0.005 * Math.max(0, age - shape.climbs), rises: (2 * shape.height * (1 - t)) / shape.climbs }
  }
  /** How much the ring still rolls, how fast the wind takes the head, and how far it has taken it. */
  const blown = () => {
    const since = Math.max(0, age - shape.climbs)
    const rolling = Math.exp(-since / ROLLS_S)
    const wind = shares.wind
    const speed = wind?.lengthSq() ? Math.hypot(wind.x, wind.z) * metre() : shape.seen * DRIFTS_OFF
    const [east, south] = wind?.lengthSq() ? [wind.x * metre() / speed, wind.z * metre() / speed] : [1, 0]
    return { rolling, speed, east, south, far: speed * (since - ROLLS_S * (1 - rolling)) }
  }
  const air: [number, number, number] = [0, 0, 0]
  function rolls(x: number, y: number, z: number) {
    const { high, wide, rises } = climb()
    const { rolling, speed, east, south, far } = blown()
    const [dx, dz] = [x - at.x - east * far, z - at.z - south * far]
    const out = Math.hypot(dx, dz) || 1e-6
    const up = y - at.y
    const [vr, vy] = up > high * 0.62
      // Round a ring two thirds of the way out.
      ? [(up - high) * 0.55 + (out / wide) * wide * 0.04, rises - (out - wide * 0.55) * 0.55]
      : [(wide * 0.14 - out) * 0.6, rises * 0.9 + shape.height * 0.025]
    // The air higher up is faster: the head runs ahead of its own stem.
    const along = (1 - rolling) * speed * Math.max(0.2, Math.min(1.6, up / (high || 1)))
    air[0] = (dx / out) * vr * rolling + east * along
    air[1] = vy * rolling
    air[2] = (dz / out) * vr * rolling + south * along
    return air
  }
  const none = () => 0
  const hue: [number, number, number] = [1, 1, 1]
  /** A cloud shades itself: bright on top and toward the sun, dark under its head, or a thousand puffs are one flat blot. */
  function shaded(x: number, y: number) {
    const { high, wide } = climb()
    const under = Math.max(0, Math.min(1, 0.5 + (y - at.y - high) / (wide * 0.7)))
    const stem = y - at.y < high - wide * 0.45
    const { east, far } = blown()
    const side = Math.max(-1, Math.min(1, (x - at.x - east * far) / (wide || 1)))
    const light = (stem ? 0.72 : 0.45 + 0.75 * under) + 0.18 * side
    const brown = Math.max(0, 1 - age / BROWN_S)
    // The fire inside shows underneath and in the middle.
    const glow = Math.max(0, 1 - age / GLOW_S) * (stem ? 0.35 : 1 - under)
    hue[0] = light * (1 - 0.05 * brown) + glow * 1.6
    hue[1] = light * (1 - 0.3 * brown) + glow * 0.55
    hue[2] = light * (1 - 0.5 * brown) + glow * 0.1
    return hue
  }
  const cap = particles(stage, { kind: 'smoke', max: Math.round((PUFFS.cap + PUFFS.stem) * share), flow: rolls, tone: shaded, lit: 0.95 })
  const ground = particles(stage, { kind: 'smoke', max: Math.round(PUFFS.ground * share), drag: 0.55, gravity: none, turbulence: 0.02, lit: 0.7 })
  const pall = particles(stage, { kind: 'smoke', max: Math.round(PUFFS.pall * share), drag: 0.5, gravity: none, turbulence: 0.01, lit: 0.6 })
  const thrown = burst(stage, { kind: 'fire', height: 1 }, clock)
  // There from the start: a light that came with the flash would hold the picture up.
  const light = new PointLight(HOT, 0, 0, 2)
  light.userData.backdrop = true
  stage.scene.add(light)
  const rock = new Mesh(new IcosahedronGeometry(1, 1), new MeshStandardMaterial({ color: '#2c201b', emissive: '#ff5a1e', emissiveIntensity: 2.6, flatShading: true }))
  rock.visible = false
  rock.userData.backdrop = true
  stage.scene.add(rock)
  const trail = particles(stage, { kind: 'fire', max: Math.round(500 * share) })
  let falling = -1
  /** Where the camera stood before it drew back. */
  let home: { eye: Vector3; target: Vector3 } | null = null

  const around = (radius: number) => {
    const [a, r] = [Math.random() * 2 * Math.PI, radius * Math.sqrt(Math.random())]
    return new Vector3(at.x + Math.cos(a) * r, at.y, at.z + Math.sin(a) * r)
  }
  /** Where the front is, in the scene's units: it crosses what is seen in a few seconds, however far the harm itself goes. */
  const front = (when: number) => {
    const across = Math.min(size.flattened * metre(), shape.seen * 1.1)
    return across * ((1 + Math.max(0, when) / (SLOWS_S * shape.quick)) ** SLOWS - 1) / ((1 + FLATTENS_S / SLOWS_S) ** SLOWS - 1)
  }
  /** How hard a house so far off is met: less with every step, from flat in the middle to broken windows at the edge. */
  const force: LabCityForce = (distance: number) => {
    const far = [0, size.blocks, size.flattened, size.windows].map((m) => m * metre())
    const i = far.findIndex((f) => distance <= f)
    if (i <= 0) return i ? 0 : HARD[0]!
    return HARD[i - 1]! + (HARD[i]! - HARD[i - 1]!) * ((distance - far[i - 1]!) / (far[i]! - far[i - 1]!))
  }
  /** Says how far the blast has come; what is there reads it, each thing by what it is. */
  function harm(radius: number) {
    // The land is buried as the front that is seen gets there, also where the houses have had all they get.
    const ground = Math.min(front(age), size.flattened * metre())
    field.strike({ id: shot, x: at.x, z: at.z, radius, force, ground, heat: size.fire * metre(), wave: true, crater: size.crater * metre(), up: size.airburst ? size.flattened * metre() * HIGH : 0 })
  }
  function dust(radius: number, was: number, dt: number) {
    const fade = 1 - radius / (shape.seen * OUT_OF_SIGHT)
    if (fade <= 0) return
    const puff = shape.seen * 0.035
    const speed = (radius - was) / Math.max(dt, 1e-3)
    // A thin, pale wall of dust that goes with the front and settles behind it: a thick dark one read as a painted ring.
    for (let n = Math.round(220 * share * dt * 8); n > 0; n--) {
      const a = Math.random() * 2 * Math.PI
      const [cos, sin] = [Math.cos(a), Math.sin(a)]
      const r = radius * (0.9 + 0.1 * Math.random())
      ground.emit({ position: [at.x + cos * r, at.y + puff * 0.2, at.z + sin * r], velocity: [cos * speed * 0.3, puff * 0.3 * Math.random(), sin * speed * 0.3], size: puff * (0.25 + Math.random() * 0.45), grow: 2.5, life: 2 + Math.random() * 4, color: Math.random() < 0.3 ? DUST : FRONT, opacity: 0.3 * fade, spread: puff * 0.5 })
    }
  }
  function cloud(was: number, dt: number) {
    const now = was + dt
    const { high, wide } = climb()
    const due = (all: number, from: number, to: number) => Math.floor(all * share * Math.min(1, Math.max(0, to / shape.climbs))) - Math.floor(all * share * Math.min(1, Math.max(0, from / shape.climbs)))
    // The head is a ring that rolls, with a dome on it, of many small puffs: few large ones are balls.
    const middle = at.y + Math.max(wide * 0.3, high)
    for (let n = now === dt ? Math.round(220 * share) : due(PUFFS.cap - 220, was, now); n > 0; n--) {
      const a = Math.random() * 2 * Math.PI
      const [round, out] = [Math.random() * 2 * Math.PI, Math.sqrt(Math.random())]
      const dome = Math.random() < 0.22
      const r = dome ? wide * 0.6 * out : wide * (0.62 + 0.36 * out * Math.cos(round))
      const y = dome ? wide * (0.12 + 0.3 * Math.sqrt(1 - out * out)) : wide * 0.3 * out * Math.sin(round)
      cap.emit({ position: [at.x + Math.cos(a) * r, middle + y, at.z + Math.sin(a) * r], size: shape.wide * (0.055 + 0.075 * Math.random()), grow: 1.6, life: 45 + 45 * Math.random(), color: y > 0 && Math.random() < 0.7 ? PALE : GREY, opacity: 0.85, spread: wide * 0.04 })
    }
    // The fire that goes up with it and dies down inside the smoke.
    if (now < shape.climbs * 0.6) for (let n = Math.round(dt * 130 * share); n > 0; n--) {
      const p = around(wide * 0.5)
      cap.emit({ position: [p.x, middle - wide * 0.1 * Math.random(), p.z], size: shape.wide * (0.06 + 0.08 * Math.random()), grow: 0.6, life: 3, color: Math.random() < 0.4 ? HOT : WARM, opacity: 0.85, heat: 2.4 * Math.max(0, 1 - now / (shape.climbs * 0.6)) })
    }
    // The stem: dust drawn up from the ground, wide at its foot and drawn in under the head. The fires under it go on feeding it.
    const fed = now > shape.climbs && now < FED_S ? Math.floor(FEEDS * share * now) - Math.floor(FEEDS * share * was) : 0
    for (let n = due(PUFFS.stem, was, now) + fed; n > 0; n--) {
      const up = Math.random()
      const p = around(wide * (0.1 + 0.34 * (1 - up) ** 3))
      cap.emit({ position: [p.x, at.y + up * high * 0.85, p.z], size: shape.wide * (0.045 + 0.06 * Math.random()), grow: 1.5, life: 18 + 17 * Math.random(), color: Math.random() < 0.6 ? DUST : ASH, opacity: 0.75 })
    }
    drift(was, now)
    // The smoke of what burns, over all of it, once the front is through.
    if (now < 3 || now > 18) return
    for (let n = Math.round(PUFFS.pall * share * (dt / 15)); n > 0; n--) {
      const p = around(Math.min(shape.seen * 1.4, size.fire * metre()))
      pall.emit({ position: [p.x, at.y + shape.seen * 0.012, p.z], velocity: [0, shape.seen * 0.008, 0], size: shape.seen * (0.015 + 0.02 * Math.random()), grow: 3, life: 45, color: Math.random() < 0.5 ? SOOT : ASH, opacity: 0.22 })
    }
  }
  /** Dust that hangs low over what was flattened and is drawn in toward the stem, so that the ground does not lie bare and still. */
  function drift(was: number, now: number) {
    if (now < shape.flattens / 2 || now > DRIFTS_S) return
    for (let n = Math.floor(SMOKES * share * now) - Math.floor(SMOKES * share * was), k = Math.floor(SMOKES * share * now); n > 0; n--, k--) {
      // The same places each time, spread by the golden angle from near the middle outward.
      const column = k % COLUMNS
      const [a, r] = [column * 2.39996, Math.min(shape.seen * 0.8, size.flattened * metre()) * Math.sqrt((column + 1) / COLUMNS)]
      // Anywhere up its height, or it is a row of balls; higher ones lean farther with the wind.
      const up = Math.random() ** 1.5 * shape.seen * 0.07
      pall.emit({ position: [at.x + Math.cos(a) * r + up * 0.35, at.y + shape.seen * 0.008 + up, at.z + Math.sin(a) * r], velocity: [shape.seen * 0.012, shape.seen * (0.02 + 0.05 * Math.random()), 0], size: shape.seen * (0.005 + 0.004 * Math.random()) + up * 0.08, grow: 2.5, life: 12, color: column % 3 ? FRONT : GREY, opacity: 0.32, spread: shape.seen * 0.004 })
    }
    for (let n = Math.floor(DRIFTS * share * now) - Math.floor(DRIFTS * share * was); n > 0; n--) {
      const p = around(Math.min(shape.seen * 1.2, size.flattened * metre()))
      ground.emit({ position: [p.x, at.y + shape.seen * 0.03, p.z], velocity: [(at.x - p.x) * 0.03, shape.seen * 0.004, (at.z - p.z) * 0.03], size: shape.seen * (0.012 + 0.016 * Math.random()), grow: 1.6, life: 9 + Math.random() * 7, color: Math.random() < 0.5 ? DUST : ASH, opacity: 0.16, spread: shape.seen * 0.02 })
    }
  }
  function ball() {
    const wide = Math.min(size.fireball * metre(), shape.seen * 0.45)
    for (let n = Math.round(160 * share); n > 0; n--) {
      const [a, up] = [Math.random() * 2 * Math.PI, Math.random()]
      const out = Math.sqrt(1 - up * up)
      const way = new Vector3(Math.cos(a) * out, up, Math.sin(a) * out)
      cap.emit({ position: at.clone().addScaledVector(way, wide * 0.6 * Math.random()), size: wide * (0.2 + 0.2 * Math.random()), grow: 1, life: 6, color: n % 2 ? HOT : WARM, opacity: 0.95, heat: 4 })
    }
  }
  /** The view it draws back to is its own idea, also where the owner's press set it off. */
  const itself = (run: () => void) => (shares.byItself ? shares.byItself(run) : run())
  function draw() {
    if (options.camera === false || shares.held || !stage.fly) return
    const target = stage.controls.target
    home ??= { eye: stage.camera.position.clone(), target: target.clone() }
    const from = stage.camera.position.clone().sub(target).setY(0)
    if (from.lengthSq() < 1e-6) from.set(0, 0, 1)
    const rock = meteor()
    const tall = Math.min(TALL_MOST, Math.max(1, 1 / Math.sqrt(stage.camera.aspect || 1)))
    // It starts there whatever the view was before; from then on the view is the owner's, who may drag or zoom at any time.
    const off = rock ? Math.max((shape.height + shape.wide * 0.35) * METEOR_BACK, size.crater * metre() * METEOR_CRATERS) * tall : Math.max(from.length(), shape.seen * BACK)
    from.setLength(off)
    const look = at.clone().setY(at.y + shape.height * (rock ? 0.42 : 0.35))
    const eye = look.clone().add(from)
    eye.y = at.y + (rock ? off * METEOR_UP : Math.max(shape.height * 0.6, off * UP))
    itself(() => stage.fly!(eye, look, FLATTENS_S / 2))
  }
  const meteor = () => !!options.meteor || (options.kilotons === undefined && options.bomb === undefined)
  /** Where the falling rock is, `left` of its way (1 to 0) from where it strikes. */
  const onWay = (left: number) => rock.position.set(at.x - shape.seen * FROM * 0.6 * left, at.y + shape.seen * FROM * left, at.z - shape.seen * FROM * 0.4 * left)
  function fall(dt: number) {
    falling += dt
    const left = 1 - Math.min(1, falling / FALLS_S)
    onWay(left)
    rock.rotation.x += dt * 2
    trail.emit({ position: rock.position, count: Math.ceil(90 * share * dt), spread: rock.scale.x * 0.4, size: rock.scale.x * 1.4, grow: 1.5, life: 0.9, color: WARM, opacity: 0.9, heat: 1.5 })
    if (left > 0) return
    falling = -1
    rock.visible = false
    detonate()
  }
  function start() {
    reset()
    shape = measures()
    at.copy(vec(options.at))
    // It goes off on what is there: a page seldom knows how high its land is, and under a hill nothing of it was seen.
    const water = shares.water?.(at.x, at.z) ?? shares.sea?.(at.x, at.z)
    const surface = Math.max(footing(at.x, at.z), water && water.depth > 0 ? water.top : -Infinity)
    at.y = shares.land || shares.city ? surface : Math.max(at.y, surface)
    draw()
    if (!meteor()) return detonate()
    falling = 0
    // Never so small that it cannot be seen.
    rock.scale.setScalar(Math.max((Number(options.meteor?.diameter) || 100) * 0.5 * metre(), shape.seen * 0.008))
    rock.visible = true
    onWay(1)
  }
  function detonate() {
    age = 0
    shares.seesFar = Math.max(1, Math.min(CLEAREST, (size.windows * metre()) / (shape.seen * 0.3)))
    light.position.copy(at).setY(at.y + shape.seen * 0.25)
    ball()
    shot = field.next()
    if (size.crater > 0) field.dig(at.x, at.z, size.crater * metre())
    // Beyond what the flash leaves black, woods and grass catch and burn on by themselves.
    for (let k = 0; k < 8; k++) field.ignite(at.x + Math.cos((k / 8) * 2 * Math.PI) * size.fire * metre() * 1.05, at.z + Math.sin((k / 8) * 2 * Math.PI) * size.fire * metre() * 1.05)
    thrown.height = Math.min(shape.height * 0.55, Math.max(size.fireball * metre() * 1.5, shape.seen * 0.12))
    thrown.go(0.9, at)
    shares.sky?.change({ light: DUSK }, FLATTENS_S)
  }
  function step(dt: number) {
    if (falling >= 0) return fall(dt)
    if (age < 0) return
    const was = age
    age += dt
    light.intensity = age < FLASH_S ? shape.seen ** 2 * 2.5 * (1 - age / FLASH_S) ** 2 : 0
    cloud(was, dt)
    dust(front(age), front(was), dt)
    const glass = size.windows * metre()
    since += dt
    // Past what is seen, the rest of what it breaks is broken at once.
    if (was < shape.breaks && age >= shape.breaks) harm(glass)
    else if (since >= EVERY * shape.quick && was < shape.breaks) {
      since = 0
      harm(Math.min(front(age), glass))
    } else if (since >= EVERY * 4 && was >= shape.breaks && front(was - since) < size.flattened * metre()) {
      since = 0
      harm(glass)
    }
  }
  function reset() {
    if (age >= 0) shares.sky?.reset()
    ruins.reset()
    // A view that is held is not taken back to where it stood before the strike either.
    const back = home
    if (back) itself(() => {
      if (shares.held || shares.stays?.()) return
      stage.camera.position.copy(back.eye)
      stage.controls.target.copy(back.target)
      stage.controls.update()
    })
    home = null
    age = falling = -1
    rock.visible = false
    trail.clear()
    since = light.intensity = 0
    delete shares.seesFar
    cap.clear()
    ground.clear()
    pall.clear()
    thrown.reset()
  }
  stage.onFrame(step)
  clock?.beforeRestart(reset)
  return {
    go(next) {
      if (next) this.set(next)
      start()
    },
    set(next) {
      // A new size replaces the old one, whichever way either was given.
      const { meteor: _m, bomb: _b, kilotons: _k, ...kept } = options
      // A named bomb goes off as the real one did, unless it is said with it.
      if (next.bomb !== undefined) delete kept.burst
      options = next.meteor || next.bomb !== undefined || next.kilotons !== undefined ? { ...kept, ...next } : { ...options, ...next }
      size = sizeOf(options)
      return size
    },
    reset,
    get size() { return size },
    get words() { return wordsOf(size) },
    get going() { return falling >= 0 || (age >= 0 && age <= shape.breaks) },
  }
}
