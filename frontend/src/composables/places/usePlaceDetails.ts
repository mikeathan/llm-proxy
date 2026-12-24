import { ref, shallowRef, watch } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { PLACES_FAILED } from '../../constants/places'
import { errorMessage } from '../../utils/errors'
import type { PlaceDetails, PlaceSubject } from '../../types/places'

/** Reads what is known of the place whose panel is open. An answer about a place that was left meanwhile is dropped. */
export function usePlaceDetails(subject: () => PlaceSubject | null) {
  const details = shallowRef<PlaceDetails | null>(null)
  const busy = ref(false)
  const error = ref('')
  let turn = 0

  async function read(): Promise<void> {
    const mine = ++turn
    const id = subject()?.id
    details.value = null
    error.value = ''
    busy.value = !!id
    if (!id) return
    try {
      const got = await PlacesService.details(id)
      if (mine === turn) details.value = got
    } catch (err) {
      if (mine === turn) error.value = errorMessage(err, PLACES_FAILED)
    } finally {
      if (mine === turn) busy.value = false
    }
  }

  watch(() => { const s = subject(); return s ? `${s.id ?? ''}|${s.lat}|${s.lon}` : '' }, () => void read(), { immediate: true })
  return { details, busy, error, read }
}
