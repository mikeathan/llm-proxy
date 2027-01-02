import type { GeoPoint } from '../../types/places'
import type { LabClimate } from '../../types/lab/land'

// What grows round a real place (ADR-0231), from where on the globe it lies and how high: no map of climates is asked for. A few boxes tell the dry lands, the
// shores of dry summers and the grasslands from the rest. They are coarse, for only the looks of a scene hang on them, and nothing but the name of a climate goes on.

/** South, north, west, east, in degrees. */
type Box = readonly [number, number, number, number]
const DRY: readonly Box[] = [
  [16, 31.2, -17, 36], [12.5, 32, 36, 60], [24, 36, 44, 61], [24, 31, 60, 73], [37, 45, 76, 106], [31, 37.5, -117, -103], [22, 31, -115, -106],
  [-18, -5, -82, -76], [-30, -18, -71, -68], [-30, -17, 12, 20], [-31, -19, 119, 139],
]
const DRY_SUMMERS: readonly Box[] = [[31.2, 42.5, -10, 37], [42.5, 44.3, 2.8, 17], [32, 39.5, -125, -117], [-37, -30, -74, -70], [-35.5, -31.5, 17, 22], [-35.5, -29, 114, 119], [-36, -31, 133, 140]]
/** Where the houses of those shores have flat white roofs and no tiles: the Aegean islands and what lies south and east of them, and the south shore. */
const WHITE: readonly Box[] = [[31.2, 37.8, 22.9, 37], [31.2, 37.4, -10, -6.5], [31.2, 37.4, 7.5, 12], [31.2, 35.5, -10, 12]]
const WET: readonly Box[] = [[-5, 7, -12, 30]]
const GRASSLANDS: readonly Box[] = [[-26, 16, -17, 52], [12, 30, 73.5, 80], [-22, -12, 120, 145], [-20, -5, -54, -41]]
/** The warm belt, and as far as it reaches on shores that are wet all year. */
const WARM = 23.5
const WARM_SHORES: readonly Box[] = [[WARM, 27, -98, -75], [WARM, 26.5, 100, 125]]
/** Above this, in metres, the warm belt is as mild as the north. */
const MILD_FROM = 1800
const NORTH = 58
/** Inland the cold begins farther south; the isles off Scotland have no such woods. */
const COLD: readonly Box[] = [[53, NORTH, 60, 180], [50, NORTH, -130, -57]]
const MILD_ISLES: Box = [NORTH, 61, -9, 0]
const ICE: readonly Box[] = [[76, 90, -180, 180], [61, 76, -52, -24], [-90, -60, -180, 180]]

const within = ({ lat, lon }: GeoPoint) => ([s, n, w, e]: Box) => lat >= s && lat < n && lon >= w && lon < e

/** `high`: metres above the sea. */
export function climateAt(at: GeoPoint, high = 0): { climate: LabClimate; flat: boolean } {
  const inOne = within(at)
  const as = (climate: LabClimate, flat = false) => ({ climate, flat })
  if (ICE.some(inOne)) return as('snow')
  if (DRY.some(inOne)) return as('desert', true)
  if (DRY_SUMMERS.some(inOne)) return as('mediterranean', WHITE.some(inOne))
  if (Math.abs(at.lat) < WARM || WARM_SHORES.some(inOne)) {
    if (high > MILD_FROM) return as('meadow')
    return as(GRASSLANDS.some(inOne) && !WET.some(inOne) ? 'savanna' : 'tropical')
  }
  if (GRASSLANDS.some(inOne)) return as('savanna')
  if ((at.lat >= NORTH && !inOne(MILD_ISLES)) || COLD.some(inOne)) return as('boreal')
  return as('meadow')
}
