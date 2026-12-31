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

const amount = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, v) : usual)

export function changingSky(stage: Lit, { air, clouds, stars, follow }: Sky) {
  const fill = stage.scene.children.find((o): o is HemisphereLight => o instanceof HemisphereLight)
  const lights = { sun: stage.sun?.intensity ?? 0, fill: fill?.intensity ?? 0, room: stage.scene.environmentIntensity }
  let light = 1
  const look = (): Look => ({ top: air.top.clone(), horizon: air.horizon.clone(), sunColor: air.sunColor.clone(), sun: air.sun.clone(), clouds: clouds.value, stars: stars.value, light })
  const opened = look()
  let way: { from: Look; to: Look; takes: number; age: number } | null = null
  let follows = false

  function show(from: Look, to: Look, t: number) {
    for (const name of COLOURS) air[name].lerpColors(from[name], to[name], t)
    clouds.value = MathUtils.lerp(from.clouds, to.clouds, t)
    stars.value = MathUtils.lerp(from.stars, to.stars, t)
    const { sun } = stage
    sun?.color.copy(seenBy(air.sunColor))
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
    if (sun) sun.intensity = lights.sun * light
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
      const from = look()
      const to = look()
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
    /** As it was opened. */
    reset() {
      way = null
      show(look(), opened, 1)
      follow?.(0, true)
    },
  }
}
