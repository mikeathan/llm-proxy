import { airless } from '../field/air'
import type { LabPuff, LabSceneShares, LabStage } from '../../types/lab'
import type { LabCityBuilding } from '../../types/lab/city'

// Houses that burn (city.burn): flames at their foot and a column of smoke over them, for as long as they are told to, whatever set them alight.

/** At most so many burn at once; more than this from one call are thinned out, so that they lie all over what was hit and not in one street. */
const MOST = 44
const A_CALL = 9
const FLAMES_S = 0.12
const SMOKE_S = 0.42
const USUAL_S = 90
/** Rain harder than this puts a house out before long. */
const DOUSES = 0.25

interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud
interface Fire { house: LabCityBuilding; left: number; flames: number; smoke: number; wide: number }

export function cityFires(stage: LabStage, metre: number, city: { x: number; y: number; z: number } = { x: 0, y: 0, z: 0 }) {
  const particles = (globalThis as { fx?: { particles?: Particles } }).fx?.particles
  // Made with the city: the first of them would otherwise hold up the picture in which it starts.
  const clouds = particles ? { fire: particles(stage, { kind: 'fire', max: 1400 }), smoke: particles(stage, { kind: 'smoke', max: 1100 }) } : null
  let burning: Fire[] = []
  return {
    get burning() { return burning.length },
    /** Sets some of these houses alight for so many seconds, and says which. */
    light(houses: readonly LabCityBuilding[], seconds = USUAL_S): LabCityBuilding[] {
      const lit: LabCityBuilding[] = []
      if (airless(stage.scene.userData as LabSceneShares)) return lit
      const fresh = houses.filter((b) => b && !burning.some((f) => f.house === b))
      const some = Math.min(A_CALL, MOST - burning.length, Math.ceil(fresh.length / 6))
      for (let n = 0; n < some; n++) {
        const house = fresh[Math.floor(((n + 0.5) / some) * fresh.length)]!
        const part = (house.index * 0.618034) % 1
        lit.push(house)
        burning.push({ house, left: seconds * (0.7 + 0.6 * part), flames: part * FLAMES_S, smoke: part * SMOKE_S, wide: Math.max(9, Math.min(20, (Math.min(house.width, house.depth) / metre) * 0.8)) * metre })
      }
      return lit
    },
    /** The nearest house that burns within so far of a place, in the city's own units. */
    near(x: number, z: number, within: number) {
      return burning.find((f) => Math.hypot(f.house.x - x, f.house.z - z) < within + f.wide)?.house ?? null
    },
    /** `awash` says whether water runs over a house: it goes out, as it does in heavy rain. */
    step(dt: number, awash: (house: LabCityBuilding) => boolean = () => false) {
      if (!burning.length) return
      const rain = (stage.scene.userData as LabSceneShares).rain ?? 0
      for (const f of burning) {
        f.left -= awash(f.house) ? f.left : dt * (rain > DOUSES ? 1 + 20 * rain : 1)
        if (f.left <= 0) continue
        const { house: b, wide } = f
        const low = Math.min(1, f.left / 10)
        f.flames -= dt
        f.smoke -= dt
        if (f.flames <= 0) {
          f.flames = FLAMES_S
          clouds?.fire.emit({ position: [city.x + b.x, city.y + b.y + b.stands * 0.5 + wide * 0.25, city.z + b.z], velocity: [0, wide * 1.3, 0], count: 1, spread: wide * 0.4, scatter: wide * 0.25, size: wide * 0.65 * low, life: 0.9, opacity: 0.6, heat: 1.3 })
        }
        if (f.smoke <= 0) {
          f.smoke = SMOKE_S
          clouds?.smoke.emit({ position: [city.x + b.x, city.y + b.y + b.stands * 0.6 + wide * 0.9, city.z + b.z], velocity: [wide * 0.4, wide * 1.7, wide * 0.15], count: 1, spread: wide * 0.25, scatter: wide * 0.12, size: wide * 0.6, grow: 3.4, life: 9, color: '#6b655f', opacity: 0.55 * low })
        }
      }
      burning = burning.filter((f) => f.left > 0)
    },
    reset() { burning = []; clouds?.fire.clear(); clouds?.smoke.clear() },
  }
}
