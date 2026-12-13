/**
 * "Make this a goal" in a chat: the chat hands what it read (the owner's first words and the workspace) to the Reminders page's
 * new-goal form through this one-shot store, so the text never rides in the URL. The route carries only the key; the form takes
 * the draft once. A reload loses it and the form stays closed, as a reload loses a draft card.
 */
import type { GoalSeed } from "../../types/goals"

const pending = new Map<string, GoalSeed>()
let handedOff = 0

/** Stores the seed and returns the key the Reminders page takes it with. */
export function handOffGoal(seed: GoalSeed): string {
  const key = `goal-${++handedOff}`
  pending.set(key, { workspace: seed.workspace, outcome: seed.outcome })
  return key
}

/** The seed handed off under key, once; undefined for a key that is unknown, already taken, or absent. */
export function takeGoalSeed(key: unknown): GoalSeed | undefined {
  if (typeof key !== "string" || key === "") return undefined
  const seed = pending.get(key)
  pending.delete(key)
  return seed
}
