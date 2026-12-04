import { computed, ref } from 'vue'
import { WatchesService } from '../../services/agents/housekeepingService'
import { errorMessage } from '../../utils/errors'
import type { ValueWatch, WatchesAnswer, WatchView } from '../../types/agentHousekeeping'

// The value watches (ADR-0110), read once for the whole page: every number a card shows asks this list whether it is watched, so there is one
// request however many cards there are. Module state on purpose. A change needs the passphrase; the shared HTTP client asks for it.
const answer = ref<WatchesAnswer | null>(null)
const error = ref('')
const busy = ref(false)

let inFlight: Promise<void> | null = null

// One request at a time however many cards ask (each card asks again when it reads its panel).
function load(fresh = false): Promise<void> {
  // After a change the list must be read again even if a read began before it: that one may have the old list.
  if (fresh && inFlight) return inFlight.then(() => load())
  inFlight ??= WatchesService.list()
    .then((next) => { answer.value = { ...next, watches: next.watches ?? [], channels: next.channels ?? [] } })
    .catch(() => { answer.value = null })
    .finally(() => { inFlight = null })
  return inFlight
}

async function act(run: () => Promise<unknown>, fallback: string): Promise<boolean> {
  busy.value = true
  error.value = ''
  try {
    await run()
    await load(true)
    return true
  } catch (e) {
    error.value = errorMessage(e, fallback)
    return false
  } finally {
    busy.value = false
  }
}

const add = (w: ValueWatch) => act(() => WatchesService.add(w), 'The watch was not saved.')
const remove = (id: string) => act(() => WatchesService.remove(id), 'The watch was not removed.')

export function useWatches() {
  const list = computed<WatchView[]>(() => answer.value?.watches ?? [])
  const full = computed(() => !!answer.value && list.value.length >= answer.value.max)
  /** True when no connector is switched on, so a message would have nowhere to go. */
  const noChannel = computed(() => !!answer.value && answer.value.channels.length === 0)
  const ofValue = (source: string, read: string, field: string) => list.value.filter((w) => w.source === source && w.read === read && w.field === field)
  const ofSource = (source: string) => list.value.filter((w) => w.source === source)
  return { answer, list, full, noChannel, error, busy, load, add, remove, ofValue, ofSource }
}
