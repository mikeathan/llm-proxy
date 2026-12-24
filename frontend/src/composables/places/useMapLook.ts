import { usePersistedState } from '../ui/usePersistedState'
import { MAP_VIEWS } from '../../constants/places'
import type { MapLook } from '../../types/places'

const FIRST: MapLook = { view: 'city', threeD: false }

function parse(data: unknown): MapLook | null {
  const d = data as Partial<MapLook> | null
  return d && MAP_VIEWS.some((v) => v.value === d.view) ? { view: d.view!, threeD: d.threeD === true } : null
}

/** What the owner looks at the map as, remembered in this browser. */
export const useMapLook = () => usePersistedState<MapLook>('places-map-look', { version: 1, fallback: FIRST, parse })
