import { WIDGET_MEMORY_KEPT, WIDGET_MEMORY_MS } from '../../constants/widgets'
import { usePersistedState } from '../ui/usePersistedState'

type Memory = Record<string, string>

const parse = (data: unknown): Memory | null =>
  typeof data === 'object' && data !== null && !Array.isArray(data) && Object.values(data).every((v) => typeof v === 'string') ? (data as Memory) : null

// What widgets asked this browser to keep (ADR-0161), by panel id: text a widget wrote, given back to that widget and read by nothing else. Only a widget with
// no readings has any, so it holds nothing but what the owner typed or did in it.
const kept = usePersistedState<Memory>('widgets-memory', { version: 1, fallback: {}, parse })

// Saves wait a moment together: a widget may save at every key press, and one made badly without end.
const waiting = new Map<string, string>()
let timer: ReturnType<typeof setTimeout> | undefined
let tidied = false

function flush() {
  clearTimeout(timer)
  timer = undefined
  if (!waiting.size) return
  const older = Object.entries(kept.value).filter(([id]) => !waiting.has(id))
  kept.value = Object.fromEntries([...older, ...waiting].slice(-WIDGET_MEMORY_KEPT))
  waiting.clear()
}
globalThis.addEventListener?.('pagehide', flush)

export function useWidgetMemory() {
  const recall = (id: string): string | undefined => waiting.get(id) ?? kept.value[id]
  function remember(id: string, text: string) {
    waiting.set(id, text)
    timer ??= setTimeout(flush, WIDGET_MEMORY_MS)
  }
  function forget(id: string) {
    waiting.delete(id)
    kept.value = Object.fromEntries(Object.entries(kept.value).filter(([k]) => k !== id))
  }
  /** Drops what widgets that are gone had saved. Once per page load, so that a widget deleted just now still has it when the owner takes that back. */
  function tidy(saved: readonly string[]) {
    if (tidied) return
    tidied = true
    const gone = Object.keys(kept.value).filter((id) => !saved.includes(id))
    if (gone.length) kept.value = Object.fromEntries(Object.entries(kept.value).filter(([id]) => !gone.includes(id)))
  }
  return { recall, remember, forget, tidy }
}
