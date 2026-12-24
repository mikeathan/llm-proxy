import { computed, ref, shallowRef } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { PLACES_FAILED } from '../../constants/places'
import { errorMessage } from '../../utils/errors'
import { usePolling } from '../ui/usePolling'
import type { MapAreaRequest, MapStorage } from '../../types/places'

const WATCH_MS = 1500

/** The map kept on this computer: what it takes, the areas the owner saved, and how far a download is. */
export function useMapStorage() {
  const storage = shallowRef<MapStorage | null>(null)
  const error = ref('')
  const busy = ref(false)
  const fetching = computed(() => storage.value?.areas.some((a) => a.state === 'waiting' || a.state === 'loading') === true)

  async function read(): Promise<void> {
    try {
      storage.value = await PlacesService.storage()
      error.value = ''
    } catch (err) {
      error.value = errorMessage(err, PLACES_FAILED)
    }
  }

  /** Runs one change and reads the state again; the error is for the caller to show. */
  async function change(run: () => Promise<unknown>): Promise<void> {
    busy.value = true
    try {
      await run()
    } finally {
      busy.value = false
      await read()
    }
  }

  usePolling(() => { if (fetching.value) void read() }, WATCH_MS)

  return {
    storage, error, busy, fetching, read,
    setLimit: (mb: number) => change(() => PlacesService.setLimit(mb)),
    clear: () => change(() => PlacesService.clearCache()),
    saveArea: (area: MapAreaRequest) => change(() => PlacesService.saveArea(area)),
    updateArea: (id: number) => change(() => PlacesService.updateArea(id)),
    removeArea: (id: number) => change(() => PlacesService.removeArea(id)),
  }
}
