import { DirectionalLight, HemisphereLight, type Scene, type Texture } from 'three'
import type { LabLight, LabStageLight } from '../../types/lab'

// The light of the Lab's stage: a sun, a fill from sky and floor and a room to shine with. A page may ask for none, to light its scene by its own lamps.

/** The least light a sky gives a stage that asked for none, as a share of a day's. */
const DARKEST = 0.05

const LIGHTS: Record<Exclude<LabLight, 'none'>, LabStageLight> = {
  studio: { sky: 0xffffff, floor: 0x8a8f99, fill: 0.35, key: 0xffffff, power: 2.2, elevation: 50, room: 0.6 },
  sunset: { sky: 0xffc9a0, floor: 0x3a2f4a, fill: 0.4, key: 0xffa860, power: 2.8, elevation: 18, room: 0.4 },
  night: { sky: 0x7088c8, floor: 0x1c2030, fill: 1.4, key: 0xb4c4ff, power: 2.4, elevation: 45, room: 0.35 },
  space: { sky: 0x223044, floor: 0x05060a, fill: 0.15, key: 0xffffff, power: 3, elevation: 25, room: 0.05 },
}

export function stageLight(scene: Scene, room: () => Texture | null, asked: LabLight = 'studio') {
  let look: LabStageLight | null = null
  let sun: DirectionalLight | null = null
  let fill: HemisphereLight | null = null
  const put = (given: LabStageLight) => {
    look = given
    sun = new DirectionalLight(given.key, given.power)
    fill = new HemisphereLight(given.sky, given.floor, given.fill)
    scene.environment = room()
    scene.environmentIntensity = given.room
    scene.add(fill, sun, sun.target)
  }
  if (asked !== 'none') put(LIGHTS[asked] ?? LIGHTS.studio)
  return {
    get sun() { return sun },
    get look() { return look },
    /** A sky lights what it is over: without it, a page that asked for no light and has a sky stood black but for what shines by itself. `bright` is how
     * light that sky is, 1 for a day's. */
    daylight(bright = 1) {
      if (sun) return
      const share = Math.min(1, Math.max(DARKEST, bright))
      put({ ...LIGHTS.studio, power: LIGHTS.studio.power * share, fill: LIGHTS.studio.fill * share, room: LIGHTS.studio.room * share })
    },
    /** A page that asked for none and put a sun of its own in is lit by that one. */
    giveWay() {
      if (asked !== 'none' || !sun || !fill) return
      let own = false
      scene.traverse((o) => { own ||= o instanceof DirectionalLight && o !== sun })
      if (!own) return
      sun.visible = fill.visible = false
      sun = look = null
      // The sky lights no more by itself either (skyLight.ts).
      scene.environment = null
    },
  }
}
