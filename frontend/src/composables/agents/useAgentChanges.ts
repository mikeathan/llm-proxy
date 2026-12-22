import { computed, ref } from 'vue'
import { ChangesService } from '../../services/agents/housekeepingService'
import { errorMessage } from '../../utils/errors'
import type { ChangeEntry, UndoAnswer } from '../../types/agentHousekeeping'

// The change ledger of the sources and panels (ADR-0110), kept once for the whole page: every screen that saves or removes an item reads it, so
// an Undo offered after a save and a "Recently removed" row come from the same list. Module state on purpose.
const changes = ref<ChangeEntry[]>([])
const error = ref('')

async function load(): Promise<void> {
  try {
    changes.value = (await ChangesService.list()).changes ?? []
  } catch {
    changes.value = []
  }
}

/** The time of the latest change of one item, or '' when it has none: the mark an Undo offer compares against. */
const latestAt = (kind: ChangeEntry['kind'], name: string): string => changes.value.find((c) => c.kind === kind && c.name === name)?.at ?? ''

/** Reverses one change; null (with the reason in `error`) when the server refuses. */
async function undo(change: ChangeEntry): Promise<UndoAnswer | null> {
  error.value = ''
  try {
    const out = await ChangesService.undo(change)
    await load()
    return out
  } catch (e) {
    error.value = errorMessage(e, 'The change could not be undone.')
    return null
  }
}

/** Deletes a removed item for good; false (with the reason in `error`) when the server refuses. */
async function forget(change: ChangeEntry): Promise<boolean> {
  error.value = ''
  try {
    await ChangesService.forget(change.kind, change.name)
    await load()
    return true
  } catch (e) {
    error.value = errorMessage(e, 'It was not deleted.')
    return false
  }
}

/** The items of one kind that were removed and can still be brought back, newest first. */
const removedOf = (kind: ChangeEntry['kind']) => computed(() => changes.value.filter((c) => c.kind === kind && c.action === 'removed' && c.undoable))

export function useAgentChanges() {
  return { changes, error, load, latestAt, undo, forget, removedOf }
}
