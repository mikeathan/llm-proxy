import { ref } from 'vue'
import { IdleService } from '../../services/agents/housekeepingService'
import { errorMessage } from '../../utils/errors'
import type { IdleItem, IdleKind } from '../../types/agentHousekeeping'

// The saved items not used for a month, or pinned with Keep (ADR-0110), read once for the page: each source, panel and server shows its own
// note from this one list. Module state on purpose.
const items = ref<IdleItem[]>([])
const idleAfter = ref(30)
const error = ref('')

async function load(): Promise<void> {
  try {
    const out = await IdleService.list()
    items.value = out.items ?? []
    idleAfter.value = out.idle_after_days
  } catch {
    items.value = []
  }
}

async function keep(kind: IdleKind, name: string, on: boolean): Promise<boolean> {
  error.value = ''
  try {
    await IdleService.keep(kind, name, on)
    await load()
    return true
  } catch (e) {
    error.value = errorMessage(e, 'The choice was not saved.')
    return false
  }
}

export function useIdle() {
  const of = (kind: IdleKind, name: string) => items.value.find((i) => i.kind === kind && i.name === name)
  return { items, idleAfter, error, load, keep, of }
}
