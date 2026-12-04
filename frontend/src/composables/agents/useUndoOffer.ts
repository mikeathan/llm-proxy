import { useAgentChanges } from './useAgentChanges'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import type { ChangeEntry } from '../../types/agentHousekeeping'

/**
 * The one way a screen makes a change to a source or panel undoable (ADR-0110): `around` runs the change, and when it really changed the item
 * the notice that says so carries an Undo button for exactly that change. A save that changed nothing, or an item changed again by someone else
 * before the button is pressed, never undoes anything else: the server takes the change's time and refuses unless it is the item's latest.
 * `after` runs once the change was reversed (a panel put back on Home).
 */
export function useUndoOffer() {
  const store = useAgentChanges()
  const refresh = useAgentsRefresh()
  const toast = useToast()

  async function revert(entry: ChangeEntry, after?: (entry: ChangeEntry) => Promise<void> | void): Promise<boolean> {
    const out = await store.undo(entry)
    if (!out) {
      toast.error(store.error.value)
      return false
    }
    toast.success(out.undone)
    if (out.note) toast.info(out.note)
    await after?.(entry)
    refresh.bump()
    return true
  }

  async function around(kind: ChangeEntry['kind'], name: string, change: () => Promise<boolean>, message: string, after?: (entry: ChangeEntry) => Promise<void> | void): Promise<boolean> {
    await store.load()
    const before = store.latestAt(kind, name)
    if (!(await change())) return false
    await store.load()
    const entry = store.changes.value.find((c) => c.kind === kind && c.name === name)
    if (entry && entry.at !== before && entry.undoable) toast.undoable(message, () => void revert(entry, after))
    else toast.success(message)
    return true
  }

  return { around, revert }
}
