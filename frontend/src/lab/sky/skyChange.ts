import { Color, type DirectionalLight, HemisphereLight, MathUtils, type Scene, Vector3 } from 'three'
import { seenBy } from '../stage/tones'
import { vec } from '../vec'
import type { LabAir, LabSkyChange, LabStep } from '../../types/lab'

// The sky of the Lab's stage as time goes on: one way from any weather and hour to any other, for whatever a request is about. The colours are changed in place,
// so all that shares them follows: the sky itself, the water, the windows and the haze of a city. The light of the stage goes along.

/** The sun lights from no lower than this, in degrees, whatever the sky says. */
export const LOWEST_SUN = 4
const COLOURS = ['top', 'horizon', 'sunColor'] as const
const AMOUNTS = ['clouds', 'stars', 'light'] as const

interface Look { top: Color; horizon: Color; sunColor: Color; sun: Vector3; clouds: number; stars: number; light: number }
/** `follow` is told that the sky is another, and whether it stays so now. */
interface Sky { air: LabAir; clouds: { value: number }; stars: { value: number }; follow?: (dt: number, last: boolean) => void }
interface Lit { scene: Scene; sun: DirectionalLight | null; onFrame(step: LabStep): void }

/** What an overcast sky takes of the sun's own light, and how dark its top and its edge are next to the grey they come to. */
const [HIDES_SUN, DULL_TOP, DULL_EDGE] = [0.35, 0.9, 1.02]

const amount = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, v) : usual)

export function changingSky(stage: Lit, { air, clouds, stars, follow }: Sky) {
  const fill = stage.scene.children.find((o): o is HemisphereLight => o instanceof HemisphereLight)
  const lights = { sun: stage.sun?.intensity ?? 0, fill: fill?.intensity ?? 0, room: stage.scene.environmentIntensity }
  let light = 1
  const look = (): Look => ({ top: air.top.clone(), horizon: air.horizon.clone(), sunColor: air.sunColor.clone(), sun: air.sun.clone(), clouds: clouds.value, stars: stars.value, light })
  const opened = look()
  /** The sky the page asked for, and how far cloud is drawn over it: what is seen is the one under the other. */
  let clear = opened
  let over = 0
  let dims = 1
  let [bare, dimmed] = [lights.sun, lights.sun]
  const grey = new Color()
  function draw() {
    for (const name of COLOURS) air[name].copy(clear[name])
    clouds.value = clear.clouds
    stars.value = clear.stars
    // Only as far as it is blue: a page that made its sky grey for the rain has done it already.
    const { top, horizon } = air
    const [most, least] = [Math.max(top.r, top.g, top.b), Math.min(top.r, top.g, top.b)]
    const by = most > 0 ? over * Math.min(1, (1.6 * (most - least)) / most) : 0
    const { sun } = stage
    if (by > 0) {
      const bright = (c: Color) => 0.3 * c.r + 0.6 * c.g + 0.1 * c.b
      const tone = 0.6 * bright(horizon) + 0.4 * bright(top)
      top.lerp(grey.setRGB(0.93, 1, 1.09).multiplyScalar(tone * DULL_TOP), by)
      horizon.lerp(grey.setRGB(0.96, 1, 1.05).multiplyScalar(tone * DULL_EDGE), by)
      air.sunColor.lerp(grey.setScalar(bright(air.sunColor) * 0.35), by)
      clouds.value = Math.max(clear.clouds, MathUtils.lerp(clear.clouds, 0.95, by))
      stars.value *= 1 - by
    }
    if (sun) {
      const next = 1 - HIDES_SUN * by
      // From the light as it is without cloud, or each change would leave a little of the one before. What the page set meanwhile is dimmed as it was then.
      if (sun.intensity !== dimmed) bare = sun.intensity / dims
      dimmed = sun.intensity = bare * next
      dims = next
      // The light keeps the colour of the sun: it is its strength that the cloud takes.
      sun.color.copy(seenBy(clear.sunColor))
    }
  }
  let way: { from: Look; to: Look; takes: number; age: number } | null = null
  let follows = false

  /** The clear sky as it is now. */
  const now = (): Look => ({ ...clear, top: clear.top.clone(), horizon: clear.horizon.clone(), sunColor: clear.sunColor.clone(), sun: air.sun.clone(), light })

  function show(from: Look, to: Look, t: number) {
    clear = { ...to, clouds: MathUtils.lerp(from.clouds, to.clouds, t), stars: MathUtils.lerp(from.stars, to.stars, t) }
    for (const name of COLOURS) clear[name] = from[name].clone().lerp(to[name], t)
    draw()
    const { sun } = stage
    if (!from.sun.equals(to.sun)) {
      air.sun.lerpVectors(from.sun, to.sun, t)
      // From one side of the sky to the very opposite there is no way between.
      if (air.sun.lengthSq() < 1e-6) air.sun.copy(to.sun)
      air.sun.normalize()
      if (sun) {
        const away = sun.position.distanceTo(sun.target.position)
        const up = Math.max(MathUtils.degToRad(LOWEST_SUN), Math.asin(Math.min(1, air.sun.y)))
        sun.position.setFromSphericalCoords(away, Math.PI / 2 - up, Math.atan2(air.sun.x, air.sun.z)).add(sun.target.position)
      }
    }
    // What the page has set of the light itself stays, unless it asks for a change of it here.
    if (from.light === to.light) return
    light = MathUtils.lerp(from.light, to.light, t)
    if (sun) sun.intensity = lights.sun * light * dims
    if (fill) fill.intensity = lights.fill * light
    stage.scene.environmentIntensity = lights.room * light
  }
  function step(dt: number) {
    if (!way) return
    way.age += dt
    const t = Math.min(1, way.age / way.takes)
    show(way.from, way.to, t)
    follow?.(dt, t >= 1)
    if (t >= 1) way = null
  }
  return {
    /** Goes from the sky as it is to another in so many seconds, at once with none; what is not named stays. */
    change(asked: LabSkyChange = {}, seconds = 0) {
      const from = now()
      const to = now()
      for (const name of COLOURS) if (asked[name] !== undefined) to[name] = new Color(asked[name])
      for (const name of AMOUNTS) to[name] = amount(asked[name], to[name])
      if (asked.sun) {
        const sun = vec(asked.sun)
        if (Number.isFinite(sun.lengthSq()) && sun.lengthSq() > 0) to.sun = sun.normalize()
      }
      const takes = amount(seconds, 0)
      way = null
      if (!takes) { show(from, to, 1); follow?.(0, true); return }
      way = { from, to, takes, age: 0 }
      // Only now: a page with a step of its own moves, and a still scene is not to be drawn all the time.
      if (!follows) stage.onFrame(step)
      follows = true
    },
    /** Draws it over with cloud, 0 to 1, in so many seconds from none to all: for rain and snow, which fall from no blue sky. */
    overcast(share: number, dt: number, seconds = 0) {
      const to = Math.min(1, amount(share, 0))
      if (to === over) return
      over = seconds > 0 ? over + Math.sign(to - over) * Math.min(Math.abs(to - over), dt / seconds) : to
      draw()
      follow?.(dt, over === to)
    },
    /** As it was opened. */
    reset() {
      way = null
      show(now(), opened, 1)
      follow?.(0, true)
    },
  }
}
