import { PANEL_PICKS_KEPT } from '../../constants/panels'
import { usePersistedState } from '../ui/usePersistedState'

type Picks = Record<string, number[]>

const parse = (data: unknown): Picks | null =>
  typeof data === 'object' && data !== null && !Array.isArray(data)
    && Object.values(data).every((v) => Array.isArray(v) && v.every((n) => Number.isInteger(n) && n >= 0)) ? (data as Picks) : null

// Which option of each list this browser last picked, by panel id (ADR-0162): places in the list, never a value. Another browser has its own.
const kept = usePersistedState<Picks>('panel-picks', { version: 1, fallback: {}, parse })

export function usePanelPicks() {
  const picksOf = (id: string): number[] => kept.value[id] ?? []
  /** Keeps the picks of a panel; the first options are not kept, being what a panel shows anyway. */
  function keep(id: string, picks: readonly number[]) {
    const others = Object.entries(kept.value).filter(([k]) => k !== id)
    const next = picks.some((n) => n > 0) ? [...others, [id, [...picks]] as [string, number[]]] : others
    kept.value = Object.fromEntries(next.slice(-PANEL_PICKS_KEPT))
  }
  return { picksOf, keep }
}
