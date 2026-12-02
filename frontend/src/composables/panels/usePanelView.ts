import { ref, type Ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { HttpError } from '../../services/httpClient'
import { usePolling } from '../ui/usePolling'
import { errorMessage } from '../../utils/errors'
import type { PanelState, PanelView } from '../../types/panels'

/** The shortest refresh the server allows (plan sources-and-panels, P6); it reuses one fetch for every card that asks sooner. */
export const PANEL_REFRESH_MS = 30_000

/**
 * One saved panel's data, read while its card is on screen and the tab is in front (usePolling), every 30 seconds at most. The server keeps
 * one view per panel for the panel's own interval, so two cards or two browsers share one call to the tools. A panel that is gone says so
 * (the owner removes the card); a refusal (the module is off) is shown as the server's words.
 */
export function usePanelView(panelId: Ref<string>) {
  const view = ref<PanelView | null>(null)
  const state = ref<PanelState>('loading')
  const problem = ref('')
  let inFlight = false

  async function load(): Promise<void> {
    if (inFlight) return
    inFlight = true
    try {
      view.value = await PanelsService.data(panelId.value)
      state.value = 'ready'
      problem.value = ''
    } catch (err) {
      state.value = err instanceof HttpError && err.status === 404 ? 'removed' : 'failed'
      problem.value = errorMessage(err, 'The panel could not be read.')
    } finally {
      inFlight = false
    }
  }

  usePolling(() => void load(), PANEL_REFRESH_MS)
  void load()
  return { view, state, problem, load }
}
