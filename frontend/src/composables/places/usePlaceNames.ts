import { ref } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { PLACES_FAILED } from '../../constants/places'
import { errorMessage } from '../../utils/errors'
import type { GeoPoint, NamedPlace } from '../../types/places'

/**
 * Finds a town, a landmark or an address by name. It asks when the words are sent and never while they are typed: the search service is shared and asks not to be
 * used for suggestions, and half a word is nobody's business.
 */
export function usePlaceNames(near: () => GeoPoint | null) {
  const text = ref('')
  const found = ref<NamedPlace[] | null>(null)
  const busy = ref(false)
  const error = ref('')

  function type(value: string): void {
    text.value = value
    found.value = null
    error.value = ''
  }

  async function search(): Promise<void> {
    const words = text.value.trim()
    if (!words || busy.value) return
    busy.value = true
    error.value = ''
    try {
      const places = await PlacesService.names(words, near())
      if (text.value.trim() === words) found.value = places
    } catch (err) {
      error.value = errorMessage(err, PLACES_FAILED)
    } finally {
      busy.value = false
    }
  }

  return { text, found, busy, error, type, search }
}
