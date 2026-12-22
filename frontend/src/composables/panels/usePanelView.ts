import { computed, ref, type Ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { HttpError } from '../../services/httpClient'
import { usePolling } from '../ui/usePolling'
import { usePanelPicks } from './usePanelPicks'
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
 *
 * A panel with lists is read with the options picked (`pick`). A pick made during a read starts its own, and the answer of the earlier one is
 * dropped: the readings shown are always the ones of the options shown beside them. A pick that could not be read goes back to what is shown.
 */
export function usePanelView(panelId: Ref<string>, now: () => number = Date.now) {
  const view = ref<PanelView | null>(null)
  const state = ref<PanelState>('loading')
  const problem = ref('')
  const refreshing = ref(false)
  const { picksOf, keep } = usePanelPicks()
  const picks = ref<number[]>(picksOf(panelId.value))
  const shown = computed(() => (view.value?.choices ?? []).map((c) => c.at))
  const picking = computed(() => !!view.value && picks.value.some((n, i) => n !== (shown.value[i] ?? 0)))
  let inFlight = false
  let lastLoad = 0
  let asked = 0

  async function load(fresh = false, again = false): Promise<void> {
    if (inFlight && !again) return
    const mine = ++asked
    inFlight = true
    refreshing.value = fresh
    try {
      const got = await PanelsService.data(panelId.value, fresh, ...(picks.value.some((n) => n > 0) ? [picks.value] : []))
      if (mine !== asked) return
      view.value = got
      // The server's word for what was picked: a list that has changed since may no longer have that option.
      picks.value = shown.value
      state.value = 'ready'
      problem.value = ''
    } catch (err) {
      if (mine !== asked) return
      if (view.value) picks.value = shown.value
      state.value = err instanceof HttpError && err.status === 404 ? 'removed' : 'failed'
      problem.value = errorMessage(err, 'The panel could not be read.')
    } finally {
      if (mine === asked) {
        lastLoad = now()
        inFlight = false
        refreshing.value = false
      }
    }
  }

  async function pick(next: number[]): Promise<void> {
    picks.value = next
    await load(false, true)
    if (state.value === 'ready') keep(panelId.value, picks.value)
  }

  function due(): boolean {
    if (!view.value) return true
    const every = pollMs(view.value)
    return every !== null && now() - lastLoad >= every - DUE_SLACK_MS
  }

  usePolling(() => { if (due()) void load() }, PANEL_REFRESH_MS)
  void load()
  return { view, state, problem, refreshing, picks, picking, pick, load, refresh: () => load(true) }
}
