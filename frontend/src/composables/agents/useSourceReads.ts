import { ref } from 'vue'
import { SourcesService } from '../../services/agents/sourcesService'
import { useAgentsRefresh } from './useAgentsRefresh'
import type { HttpSource } from '../../types/panels'

// The saved sources and their reads, read once for everything that only needs to look among them (a card asking whether its number can be
// watched). One list however many cards ask. It is read again when something on Agents · Tools saved a change since (the refresh signal), so a
// value picked there is offered on the dashboard without a reload. Module state on purpose.
const sources = ref<HttpSource[]>([])
let inFlight: Promise<void> | null = null
let loadedAt = -1

async function read(tick: number): Promise<void> {
  try {
    sources.value = (await SourcesService.list()).sources ?? []
  } catch {
    sources.value = []
  } finally {
    loadedAt = tick
    inFlight = null
  }
}

async function load(force = false): Promise<void> {
  const { tick } = useAgentsRefresh()
  if (inFlight) return inFlight
  if (loadedAt === tick.value && !force) return
  inFlight = read(tick.value)
  return inFlight
}

export function useSourceReads() {
  return { sources, load }
}
