import { ref } from 'vue'

// One signal for Agents · Tools: a screen that changes a saved source or panel bumps it, and every list on the page reads itself again, so the
// sources, the panels and the recent changes never disagree after an undo or a save. Shared on purpose (module state).
// A list that has just read itself after its own change bumps with itself as `from` and skips that bump (`byOther`), so a save reads the list
// once, not twice (sources review 2026-12-17).
const tick = ref(0)
let lastFrom: object | null = null

export function useAgentsRefresh() {
  return {
    tick,
    bump: (from?: object) => {
      lastFrom = from ?? null
      tick.value += 1
    },
    /** True when the last bump came from someone other than `self`: the cue for `self` to read its list again. */
    byOther: (self: object) => lastFrom !== self,
  }
}
