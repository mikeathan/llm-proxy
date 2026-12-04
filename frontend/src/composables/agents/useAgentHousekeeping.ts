import { computed, ref } from 'vue'
import { ChangesService, IdleService, WatchesService } from '../../services/agents/housekeepingService'
import { errorMessage } from '../../utils/errors'
import type { ChangeEntry, IdleItem, IdleKind, ValueWatch, WatchesAnswer } from '../../types/agentHousekeeping'

/** The change ledger, idle items and value watches of Agents · Tools (ADR-0110). Changes need the passphrase; the shared HTTP client asks. */
export function useAgentHousekeeping() {
  const changes = ref<ChangeEntry[]>([])
  const idle = ref<IdleItem[]>([])
  const idleAfter = ref(30)
  const watches = ref<WatchesAnswer | null>(null)
  const error = ref('')
  const busy = ref(false)

  async function load(): Promise<void> {
    const [c, i, w] = await Promise.allSettled([ChangesService.list(), IdleService.list(), WatchesService.list()])
    changes.value = c.status === 'fulfilled' ? c.value.changes ?? [] : []
    idle.value = i.status === 'fulfilled' ? i.value.items ?? [] : []
    if (i.status === 'fulfilled') idleAfter.value = i.value.idle_after_days
    watches.value = w.status === 'fulfilled' ? { ...w.value, watches: w.value.watches ?? [], channels: w.value.channels ?? [] } : null
  }

  async function act<T>(run: () => Promise<T>, fallback: string): Promise<T | null> {
    busy.value = true
    error.value = ''
    try {
      const out = await run()
      await load()
      return out
    } catch (e) {
      error.value = errorMessage(e, fallback)
      return null
    } finally {
      busy.value = false
    }
  }

  const undo = () => act(() => ChangesService.undo(), 'The change could not be undone.')
  const keep = (kind: IdleKind, name: string, on: boolean) => act(() => IdleService.keep(kind, name, on), 'The choice was not saved.')
  const addWatch = (w: ValueWatch) => act(() => WatchesService.add(w), 'The watch was not saved.')
  const removeWatch = (id: string) => act(() => WatchesService.remove(id), 'The watch was not removed.')
  const newest = computed(() => changes.value[0])

  return { changes, idle, idleAfter, watches, error, busy, newest, load, undo, keep, addWatch, removeWatch }
}
