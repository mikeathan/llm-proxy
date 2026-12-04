import { ref } from 'vue'
import { SourcesService } from '../../services/agents/sourcesService'
import type { HttpSource } from '../../types/panels'

/** The saved sources and their reads, for a screen that only needs to choose among them (the watch form). */
export function useSourceReads() {
  const sources = ref<HttpSource[]>([])
  async function load(): Promise<void> {
    try {
      sources.value = (await SourcesService.list()).sources ?? []
    } catch {
      sources.value = []
    }
  }
  return { sources, load }
}
