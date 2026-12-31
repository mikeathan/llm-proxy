import { BufferGeometry, Color, Group, HemisphereLight, LineBasicMaterial, LineLoop, PointLight, Vector3, Vector4 } from 'three'
import type { LabFrameClock, LabSceneShares, LabStage } from '../../types/lab'
import type { LabPoint } from '../../types/lab/physics'
import type { LabBody, LabImpact, LabLamp as Lamp, LabPlanet, LabPlanetOptions, LabSpace, LabSpaceOptions, LabSunOptions, LabWorldKind, LabWorldLook, LabWorldName, LabWay as Way } from '../../types/lab/space'
import { starField, sunBall, worldOf } from './bodies'
import { FACTS } from './facts'
import { LOOKS } from './looks'
import { seedOf } from '../city/invent'
import { impactsOn } from './impacts'
import { pathOf, placeOn } from './orbit'
import { vec } from '../vec'

// Space for the Lab's stage (ADR-0201): fx.space(stage). The worlds of our sun by name and others by kind, suns, and the stars round all. They go round each
// other and turn by themselves; a page says what goes round what, how far and in how many seconds.

const DARK = '#020308'
/** What is left of the light of the room: the night side of a world is seen, just. */
const LEFT = 0.05
const SUNLIGHT = 2.5
const SUN_COLOR = '#ffd9a0'
const PATH = '#7f92b8'
const YEAR = 30
const DAY = 12
const FAR = 4
const VEIL_FASTER = 1.12
const PLAIN_RINGS = { from: 1.4, to: 2.2, color: '#c9bda6', kind: 'saturn' } as const
const DEGREE = Math.PI / 180

const sure = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? v : usual)
const isBody = (v: LabBody | LabPoint | undefined): v is LabBody => !!v && 'group' in v
const isKnown = (name: string): name is LabWorldName => Object.prototype.hasOwnProperty.call(FACTS, name)

interface Moving { body: LabPlanet; way: Way | null; round: () => Vector3; start: number; gone: number; turned: number; veil: { rotation: { y: number } } | null; line: LineLoop | null }

export function space(stage: LabStage, given: LabSpaceOptions = {}, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabSpace {
  const { scene, renderer } = stage
  const options = given ?? {}
  const shares = scene.userData as LabSceneShares
  if (shares.setting?.plain) scene.background = new Color(DARK)
  scene.environmentIntensity = LEFT
  scene.traverse((o) => { if (o instanceof HemisphereLight) o.intensity *= LEFT })
  scene.add(...starField(renderer, Math.max(0, sure(options.stars, 1)), Math.max(0, sure(options.milkyWay, 0.5))))

  /** What lights the air and the rings: the first sun, or the light of the stage. */
  const lamp: Lamp = { value: new Vector4(1, 0.4, 0.5, 0) }
  let lit: LabBody | null = null
  const moving: Moving[] = []
  const worlds: LabImpact[] = []
  const impacts = impactsOn(scene, () => worlds)
  const boiling: { value: number }[] = []

  const light = () => {
    const from = lit?.position ?? stage.sun?.position
    if (from) lamp.value.set(from.x, from.y, from.z, lit ? 1 : 0)
  }
  function place(m: Moving) {
    const { body } = m
    if (m.way) {
      const round = m.round()
      m.way.distance = body.distance
      placeOn(m.way, m.start + m.gone, body.position).add(round)
      m.line?.position.copy(round)
      m.line?.scale.setScalar(body.distance)
    }
    body.ball.rotation.y = m.turned * 2 * Math.PI
    if (m.veil) m.veil.rotation.y = m.turned * 2 * Math.PI * VEIL_FASTER
  }
  const bodyOf = (radius: number, at: LabPoint | undefined) => {
    const group = new Group()
    vec(at, group.position)
    scene.add(group)
    return { group, position: group.position, radius }
  }

  function sun({ radius = 3, at, color = SUN_COLOR, light: strong = SUNLIGHT }: LabSunOptions = {}): LabBody {
    const { ball, halo, time } = sunBall(radius, color)
    const body = { ...bodyOf(radius, at), ball }
    const lamplight = new PointLight(new Color(color).lerp(new Color('#ffffff'), 0.7), strong, 0, 0)
    lamplight.userData.backdrop = true
    body.group.add(ball, halo, lamplight)
    boiling.push(time)
    if (!lit) {
      lit = body
      // Two suns would light both sides of every world.
      if (stage.sun) stage.sun.intensity = 0
      light()
    }
    return body
  }

  function lookOf(name: LabWorldName | LabWorldKind, o: LabPlanetOptions): LabWorldLook {
    const usual = Object.prototype.hasOwnProperty.call(LOOKS, name) ? LOOKS[name] : undefined
    if (!usual) throw new Error(`fx.space knows no "${name}": ${Object.keys(LOOKS).join(', ')}`)
    const colors = o.colors?.length ? usual.colors.map((_c, i) => `#${new Color(o.colors![Math.min(i, o.colors!.length - 1)]).getHexString()}`) as unknown as LabWorldLook['colors'] : usual.colors
    const { air, rings, clouds, ...rest } = usual
    const breathes = o.air === undefined || o.air === true ? air ?? (o.air ? '#8fbfff' : undefined) : o.air === false ? undefined : `#${new Color(o.air).getHexString()}`
    return { ...rest, colors, air: breathes, rings: o.rings === undefined ? rings : o.rings ? rings ?? PLAIN_RINGS : undefined, clouds: o.clouds === undefined ? clouds : o.clouds ? clouds ?? 0.5 : undefined }
  }

  function planet(name: LabWorldName | LabWorldKind, o: LabPlanetOptions = {}): LabPlanet {
    const look = lookOf(name, o)
    const facts = isKnown(name) ? FACTS[name] : null
    const radius = sure(o.radius, 1)
    const { ball, leaning, veil, struck } = worldOf(renderer, radius, look, lamp, seedOf(o.seed, moving.length))
    leaning.rotation.z = -sure(o.tilt, facts?.tilt ?? 0) * DEGREE
    const around = o.around
    const goes = around !== undefined || o.distance !== undefined
    const distance = sure(o.distance, isBody(around) ? around.radius * FAR : FAR)
    const body: LabPlanet = { ...bodyOf(radius, o.at), ball, distance, year: sure(o.year, YEAR), day: sure(o.day, (facts?.day ?? 1) < 0 ? -DAY : DAY) }
    body.group.add(leaning)
    const still = isBody(around) ? null : vec(around)
    const way = goes ? { distance, oval: sure(o.oval, facts?.oval ?? 0), slope: sure(o.slope, facts?.slope ?? 0) } : null
    let line: LineLoop | null = null
    if (way && o.path !== false) {
      line = new LineLoop(new BufferGeometry().setFromPoints(pathOf({ ...way, distance: 1 })), new LineBasicMaterial({ color: typeof o.path === 'boolean' || o.path === undefined ? PATH : o.path, transparent: true, opacity: 0.4 }))
      line.userData.backdrop = true
      scene.add(line)
    }
    const m: Moving = { body, way, round: () => (isBody(around) ? around.position : still!), start: sure(o.start, 0), gone: 0, turned: 0, veil, line }
    moving.push(m)
    place(m)
    worlds.push({ ball, radius, struck })
    shares.orbit = true
    return body
  }

  const self: LabSpace = {
    sun, planet, facts: FACTS, speed: 1,
    reset() {
      for (const m of moving) {
        m.gone = m.turned = 0
        place(m)
      }
      impacts.reset()
    },
  }
  stage.onFrame((dt) => {
    const by = dt * sure(self.speed, 1)
    for (const time of boiling) time.value += dt
    light()
    // What a moon goes round was made before it, and has been moved by now.
    for (const m of moving) {
      if (m.body.year) m.gone += by / m.body.year
      if (m.body.day) m.turned += by / m.body.day
      place(m)
    }
    impacts.step(dt)
  })
  clock?.beforeRestart(self.reset)
  return self
}
