import { WIDGET_ALLOW_KEPT } from '../../constants/widgets'
import type { PanelDef } from '../../types/panels'
import { usePersistedState } from '../ui/usePersistedState'

type Allowed = Record<string, string>

const parse = (data: unknown): Allowed | null =>
  typeof data === 'object' && data !== null && !Array.isArray(data) && Object.values(data).every((v) => typeof v === 'string') ? (data as Allowed) : null

// Which widgets the owner allowed their readings in this browser, though it cannot keep a widget's frame closed (ADR-0160): by panel id, the exact code and
// calls that were allowed. It is kept here and not on the server because it is about this browser. A widget cannot reach it: its frame has no storage.
const allowed = usePersistedState<Allowed>('widgets-allowed', { version: 1, fallback: {}, parse })

const what = (panel: PanelDef) => JSON.stringify([panel.widget, panel.pieces])

export function useWidgetAllowance() {
  const isAllowed = (panel: PanelDef) => allowed.value[panel.id] === what(panel)
  function forget(id: string) {
    allowed.value = Object.fromEntries(Object.entries(allowed.value).filter(([k]) => k !== id))
  }
  /** Remembers it, once the server has the passphrase. */
  function remember(panel: PanelDef) {
    forget(panel.id)
    allowed.value = Object.fromEntries([...Object.entries(allowed.value), [panel.id, what(panel)]].slice(-WIDGET_ALLOW_KEPT))
  }
  return { isAllowed, remember, forget }
}
