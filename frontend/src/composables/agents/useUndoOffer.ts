import { useAgentChanges } from './useAgentChanges'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import { ALL_BACK } from '../../constants/agentHousekeeping'
import type { ChangedItem, ChangeEntry } from '../../types/agentHousekeeping'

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

  /**
   * `around` for one press that changes several items at once: `change` answers what it changed (null when it failed), in the order to bring it back.
   * The notice carries one Undo for all of it, offered only when every one of them can still be undone; it stops at the first the server refuses,
   * and what is left stays under Recently removed.
   */
  async function aroundMany(change: () => Promise<ChangedItem[] | null>, message: string): Promise<boolean> {
    const items = await change()
    if (!items) return false
    await store.load()
    const entries = items.map((i) => store.changes.value.find((c) => c.kind === i.kind && c.name === i.name))
    const undoable = entries.filter((c): c is ChangeEntry => !!c?.undoable)
    if (undoable.length && undoable.length === items.length) toast.undoable(message, () => void revertAll(undoable))
    else toast.success(message)
    return true
  }

  async function revertAll(entries: readonly ChangeEntry[]): Promise<void> {
    let back = 0
    for (const entry of entries) {
      if (!(await store.undo(entry))) {
        toast.error(store.error.value)
        break
      }
      back++
    }
    if (back === entries.length) toast.success(ALL_BACK)
    if (back) refresh.bump()
  }

  return { around, aroundMany, revert }
}
