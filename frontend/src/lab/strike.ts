import { IcosahedronGeometry, Mesh, MeshStandardMaterial, PointLight, Vector3 } from 'three'
import { bombSize, meteorSize } from './blastSize'
import { burst } from './burst'
import { particles } from './particles'
import { isSmall } from './small'
import { vec } from './vec'
import type { LabFrameClock, LabSceneShares, LabStage } from '../types/lab'
import type { LabBlastSize, LabStrike, LabStrikeOptions } from '../types/labStrike'
import { jolt } from './impulse'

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
/** Seconds in which the front reaches the last wooden house and the last window, and the cloud its height. Real ones take a minute or more. */
const [FLATTENS_S, BREAKS_S, CLIMBS_S] = [6, 11, 14]
/** How often what stands is harmed as the front goes on. */
const EVERY = 0.12
/** The camera draws back to see so much from the middle, in metres, at least and at most. */
const SEEN = { least: 700, plain: 4000, more: 0.25, most: 13_000 }
/** How many times as far as usual the air is clear after a great blast: any farther, and the straight edge of the drawn land shows against the sky. */
const CLEAREST = 7
/** How far the camera is pushed, as a share of how far it looks. */
const JOLT = 0.012
/** How far it draws back, in what is to be seen, and how high it looks from. */
const [BACK, UP] = [2.3, 0.42]
/** How high the cloud of one kiloton climbs, in metres; drawn no higher than so much of what is seen. */
const CLOUD = 2900
const TALLEST = 0.85
const PUFFS = { cap: 1100, stem: 450, ground: 1100, pall: 500 }
const DUSK = 0.45
const FLASH_S = 1.4
/** A meteor is seen to fall for so long, from so far up in what is seen, at this slant. */
const FALLS_S = 2.6
const FROM = 1.6
const FIRES = 90
const [HOT, WARM, DUST, SOOT, ASH] = ['#ffd9a0', '#ff6a1e', '#8d7d6a', '#3b332d', '#6a5d52']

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
  return o.meteor || kt === undefined ? meteorSize(o.meteor) : bombSize(kt)
}

export function strike(stage: LabStage, given: LabStrikeOptions = {}, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabStrike {
  const shares = stage.scene.userData as LabSceneShares
  let options: LabStrikeOptions = given ?? {}
  let size = sizeOf(options)
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  const share = isSmall() ? 0.5 : 1
  /** Metres of what is seen, the height of the cloud and the width of its head, in the scene's units. */
  const measures = () => {
    // All of what it flattens while that is a few kilometres; beyond, ever more slowly, or the city would be a dot. Never less than the crater needs.
    const reach = size.flattened * 1.1
    const drawn = reach < SEEN.plain ? reach : SEEN.plain * (reach / SEEN.plain) ** SEEN.more
    const seen = Math.min(SEEN.most, Math.max(SEEN.least, drawn, size.crater * 2.5))
    const height = Math.min(CLOUD * size.kilotons ** 0.25, seen * TALLEST) * metre()
    return { seen: seen * metre(), height, wide: height * 0.42 }
  }
  let shape = measures()
  const at = new Vector3()
  let age = -1
  let since = 0
  let lit = 0

  /** The air of the cloud: up the middle and out over the top, down outside and in below, round a ring that climbs and widens. */
  const climb = () => {
    const t = Math.min(1, age / CLIMBS_S)
    return { high: shape.height * eased(t), wide: shape.wide * (0.25 + 0.75 * eased(t)) + shape.wide * 0.02 * Math.max(0, age - CLIMBS_S), rises: (2 * shape.height * (1 - t)) / CLIMBS_S }
  }
  const air: [number, number, number] = [0, 0, 0]
  function rolls(x: number, y: number, z: number) {
    const { high, wide, rises } = climb()
    const [dx, dz] = [x - at.x, z - at.z]
    const out = Math.hypot(dx, dz) || 1e-6
    const up = y - at.y
    const [vr, vy] = up > high * 0.62
      // Round a ring two thirds of the way out.
      ? [(up - high) * 0.55 + (out / wide) * wide * 0.04, rises - (out - wide * 0.55) * 0.55]
      : [(wide * 0.14 - out) * 0.6, rises * 0.9 + shape.height * 0.025]
    air[0] = (dx / out) * vr
    air[1] = vy
    air[2] = (dz / out) * vr
    return air
  }
  const none = () => 0
  const cap = particles(stage, { kind: 'smoke', max: Math.round((PUFFS.cap + PUFFS.stem) * share), flow: rolls })
  const ground = particles(stage, { kind: 'smoke', max: Math.round(PUFFS.ground * share), drag: 0.55, gravity: none, turbulence: 0.02 })
  const pall = particles(stage, { kind: 'smoke', max: Math.round(PUFFS.pall * share), drag: 0.5, gravity: none, turbulence: 0.01 })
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
  /** Since when the front has been at the camera, and how it has pushed it so far. */
  let joltedAt = -1
  const pushed = new Vector3()
  const push = new Vector3()
  /** Where the camera stood before it drew back. */
  let home: { eye: Vector3; target: Vector3 } | null = null

  const around = (radius: number) => {
    const [a, r] = [Math.random() * 2 * Math.PI, radius * Math.sqrt(Math.random())]
    return new Vector3(at.x + Math.cos(a) * r, at.y, at.z + Math.sin(a) * r)
  }
  /** What the front has reached, in the scene's units: fast at first and slower as it goes. */
  const front = (when: number) => {
    const [flat, glass] = [size.flattened * metre(), size.windows * metre()]
    return when <= FLATTENS_S ? flat * (Math.max(0, when) / FLATTENS_S) ** 0.6 : flat + (glass - flat) * eased((when - FLATTENS_S) / (BREAKS_S - FLATTENS_S))
  }
  function harm(radius: number) {
    const flat = size.flattened * metre()
    const { city, land } = shares
    if (city) {
      // Flat to the ground within reach of the front that flattens, roofs and windows beyond.
      const newly = city.hit(at.x, at.z, Math.min(radius, flat), 1.15, flat * 4) as unknown[]
      if (radius > flat) city.hit(at.x, at.z, radius, 0.3, size.windows * metre() * 2)
      if (newly.length && lit < FIRES) {
        const some = newly.filter((_b, i) => i % 7 === 0).slice(0, FIRES - lit)
        lit += some.length
        city.burn(some, 90)
      }
    }
    land?.burn?.(at.x, at.z, Math.min(radius, size.fire * metre()))
  }
  function dust(radius: number, was: number, dt: number) {
    if (radius >= shape.seen * 2.5) return
    const puff = shape.seen * 0.035
    const speed = (radius - was) / Math.max(dt, 1e-3)
    for (let n = Math.round(130 * share * dt * 8); n > 0; n--) {
      const a = Math.random() * 2 * Math.PI
      const [cos, sin] = [Math.cos(a), Math.sin(a)]
      const r = radius * (0.9 + 0.1 * Math.random())
      ground.emit({ position: [at.x + cos * r, at.y + puff * 0.4, at.z + sin * r], velocity: [cos * speed * 0.2, puff * 0.12, sin * speed * 0.2], size: puff * (0.5 + Math.random() * 0.7), grow: 2.2, life: 7 + Math.random() * 6, color: Math.random() < 0.3 ? ASH : DUST, opacity: 0.55, spread: puff })
    }
  }
  function cloud(was: number, dt: number) {
    const now = was + dt
    const { high, wide } = climb()
    const due = (all: number, from: number, to: number) => Math.floor(all * share * Math.min(1, Math.max(0, to / CLIMBS_S))) - Math.floor(all * share * Math.min(1, Math.max(0, from / CLIMBS_S)))
    for (let n = now === dt ? Math.round(120 * share) : due(PUFFS.cap - 120, was, now); n > 0; n--) {
      const a = Math.random() * 2 * Math.PI
      const r = wide * (0.15 + 0.7 * Math.sqrt(Math.random()))
      cap.emit({ position: [at.x + Math.cos(a) * r, at.y + Math.max(wide * 0.3, high) + (Math.random() - 0.5) * wide * 0.35, at.z + Math.sin(a) * r], size: shape.wide * (0.09 + 0.1 * Math.random()), grow: 1.1, life: 60, color: Math.random() < 0.5 ? SOOT : ASH, opacity: 0.9, spread: wide * 0.1 })
    }
    // The fire that goes up with it and dies down inside the smoke.
    if (now < CLIMBS_S * 0.5) for (let n = Math.round(dt * 90 * share); n > 0; n--) {
      const p = around(wide * 0.45)
      cap.emit({ position: [p.x, at.y + Math.max(wide * 0.3, high), p.z], size: shape.wide * (0.07 + 0.07 * Math.random()), grow: 0.6, life: 2.5, color: WARM, opacity: 0.9, heat: 1.6 * (1 - now / CLIMBS_S) })
    }
    for (let n = due(PUFFS.stem, was, now); n > 0; n--) {
      const p = around(wide * 0.22)
      cap.emit({ position: [p.x, at.y + Math.random() * high * 0.7, p.z], size: shape.wide * (0.06 + 0.07 * Math.random()), grow: 1, life: 45, color: Math.random() < 0.5 ? DUST : ASH, opacity: 0.8 })
    }
    // The smoke of what burns, over all of it, once the front is through.
    if (now < 3 || now > 18) return
    for (let n = Math.round(PUFFS.pall * share * (dt / 15)); n > 0; n--) {
      const p = around(Math.min(shape.seen * 1.4, size.fire * metre()))
      pall.emit({ position: [p.x, at.y + shape.seen * 0.02, p.z], velocity: [0, shape.seen * 0.012, 0], size: shape.seen * (0.03 + 0.03 * Math.random()), grow: 3, life: 60, color: SOOT, opacity: 0.4 })
    }
  }
  function ball() {
    const wide = Math.min(size.fireball * metre(), shape.seen * 0.45)
    for (let n = Math.round(70 * share); n > 0; n--) {
      const [a, up] = [Math.random() * 2 * Math.PI, Math.random()]
      const out = Math.sqrt(1 - up * up)
      const way = new Vector3(Math.cos(a) * out, up, Math.sin(a) * out)
      cap.emit({ position: at.clone().addScaledVector(way, wide * 0.5 * Math.random()), size: wide * (0.3 + 0.2 * Math.random()), grow: 1, life: 5, color: n % 2 ? HOT : WARM, opacity: 0.95, heat: 3 })
    }
  }
  function draw() {
    if (options.camera === false || shares.held || !stage.fly) return
    const target = stage.controls.target
    home ??= { eye: stage.camera.position.clone(), target: target.clone() }
    const from = stage.camera.position.clone().sub(target).setY(0)
    if (from.lengthSq() < 1e-6) from.set(0, 0, 1)
    from.setLength(Math.max(from.length(), shape.seen * BACK))
    const look = at.clone().setY(at.y + shape.height * 0.35)
    const eye = look.clone().add(from)
    eye.y = at.y + Math.max(shape.height * 0.6, from.length() * UP)
    stage.fly(eye, look, FLATTENS_S / 2)
  }
  /** The front gets to the camera: hard when near to what it flattens, barely when at the edge of what it breaks. */
  function shake() {
    // Held: the push that is on the view now is where it stays, and is not taken off it later.
    if (shares.held) return void pushed.set(0, 0, 0)
    if (options.camera === false || globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return
    const off = Math.hypot(stage.camera.position.x - at.x, stage.camera.position.z - at.z)
    // Not while the camera is still on its way back: that would take the push with it.
    if (joltedAt < 0 && age > FLATTENS_S / 2 && front(age) >= off) joltedAt = age
    if (joltedAt < 0) return
    const far = stage.camera.position.distanceTo(stage.controls.target)
    jolt(age - joltedAt, far * JOLT * Math.min(1, (size.flattened * metre()) / Math.max(off, 1e-6)), push)
    for (const place of [stage.camera.position, stage.controls.target]) place.sub(pushed).add(push)
    pushed.copy(push)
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
    if (size.crater > 0) {
      const radius = size.crater * metre()
      if (!(shares.city?.crater as ((x: number, z: number, r: number) => boolean) | undefined)?.(at.x, at.z, radius)) shares.land?.crater?.(at.x, at.z, radius)
    }
    thrown.height = Math.min(shape.height * 0.55, Math.max(size.fireball * metre() * 1.5, shape.seen * 0.12))
    thrown.go(1.4, at)
    shares.sky?.change({ light: DUSK }, FLATTENS_S)
  }
  function step(dt: number) {
    if (falling >= 0) return fall(dt)
    if (age < 0) return
    const was = age
    age += dt
    light.intensity = age < FLASH_S ? shape.seen ** 2 * 2.5 * (1 - age / FLASH_S) ** 2 : 0
    cloud(was, dt)
    shake()
    if (age <= BREAKS_S + 1) dust(front(age), front(was), dt)
    since += dt
    if (since >= EVERY && was <= BREAKS_S) {
      since = 0
      harm(front(age))
    }
  }
  function reset() {
    if (age >= 0) shares.sky?.reset()
    // The push of the shaking is taken off first: the place the camera goes home to has none.
    if (pushed.lengthSq()) for (const place of [stage.camera.position, stage.controls.target]) place.sub(pushed)
    pushed.set(0, 0, 0)
    // A view that is held is not taken back to where it stood before the strike either.
    if (home && !shares.held) {
      stage.camera.position.copy(home.eye)
      stage.controls.target.copy(home.target)
      stage.controls.update()
    }
    home = null
    age = falling = joltedAt = -1
    rock.visible = false
    trail.clear()
    since = lit = light.intensity = 0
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
      options = next.meteor || next.bomb !== undefined || next.kilotons !== undefined ? { ...kept, ...next } : { ...options, ...next }
      size = sizeOf(options)
      return size
    },
    reset,
    get size() { return size },
    get words() { return wordsOf(size) },
    get going() { return falling >= 0 || (age >= 0 && age <= BREAKS_S) },
  }
}
