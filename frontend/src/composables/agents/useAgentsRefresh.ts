import { ref } from 'vue'

// One signal for Agents · Tools: a screen that changes a saved source or panel bumps it, and every list on the page reads itself again, so the
// sources, the panels and the recent changes never disagree after an undo or a save. Shared on purpose (module state).
const tick = ref(0)

export function useAgentsRefresh() {
  return { tick, bump: () => { tick.value += 1 } }
}
