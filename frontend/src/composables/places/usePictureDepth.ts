import { ref } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { tileAt } from '../../utils/places/geo'
import { DEEPEST } from '../../utils/places/mapStyle'
import type { MapSpot } from '../../types/places'

/** The whole world has satellite pictures down to here; closer ones are in some countries only. */
const EVERYWHERE = 13

/**
 * Whether the satellite pictures end above what is looked at, so the map is stretching one. MapLibre does not tell which tiles were missing, so the one in the
 * middle is asked for again; the server and the browser remember it from the map's own request.
 */
export function usePictureDepth() {
  const coarse = ref(false)
  let asked = 0

  /** Looks at a spot, or at none while another view is on. */
  async function look(spot: MapSpot | null): Promise<void> {
    const mine = ++asked
    // The map takes the pictures of the nearest whole zoom.
    const zoom = spot ? Math.min(DEEPEST.satellite, Math.round(spot.zoom)) : 0
    if (!spot || zoom <= EVERYWHERE) {
      coarse.value = false
      return
    }
    const there = await PlacesService.hasPicture(tileAt(spot.at, zoom)).catch(() => true)
    if (mine === asked) coarse.value = !there
  }

  return { coarse, look }
}
