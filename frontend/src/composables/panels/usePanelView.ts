import { ref, type Ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { HttpError } from '../../services/httpClient'
import { usePolling } from '../ui/usePolling'
import { pollMs } from '../../domain/panels'
import { errorMessage } from '../../utils/errors'
import type { PanelState, PanelView } from '../../types/panels'

/** How often the card checks whether its panel is due: the shortest refresh the server allows (plan sources-and-panels, P6). */
export const PANEL_REFRESH_MS = 30_000
// A tick may fire a moment early; a read this close to due counts as due, so a 30 s panel is not read only every minute.
const DUE_SLACK_MS = 1_000

/**
 * One saved panel's data, read while its card is on screen and the tab is in front (usePolling), at the panel's own period: every 30 s the
 * card checks whether a read is due. A manual panel is read when the card is first shown and when the owner presses Refresh. The server keeps
 * one view per panel, so two cards or two browsers share one call to the tools. A panel that is gone says so; a refusal (the module is off)
 * is shown as the server's words.
 */
export function usePanelView(panelId: Ref<string>, now: () => number = Date.now) {
  const view = ref<PanelView | null>(null)
  const state = ref<PanelState>('loading')
  const problem = ref('')
  const refreshing = ref(false)
  let inFlight = false
  let lastLoad = 0

  async function load(fresh = false): Promise<void> {
    if (inFlight) return
    inFlight = true
    refreshing.value = fresh
    try {
      view.value = await PanelsService.data(panelId.value, fresh)
      state.value = 'ready'
      problem.value = ''
    } catch (err) {
      state.value = err instanceof HttpError && err.status === 404 ? 'removed' : 'failed'
      problem.value = errorMessage(err, 'The panel could not be read.')
    } finally {
      lastLoad = now()
      inFlight = false
      refreshing.value = false
    }
  }

  function due(): boolean {
    if (!view.value) return true
    const every = pollMs(view.value)
    return every !== null && now() - lastLoad >= every - DUE_SLACK_MS
  }

  usePolling(() => { if (due()) void load() }, PANEL_REFRESH_MS)
  void load()
  return { view, state, problem, refreshing, load, refresh: () => load(true) }
}
