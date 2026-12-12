import { onMounted, ref } from 'vue'
import { AttentionService } from '../../services/attentionService'
import type { HeldList } from '../../types/attention'

// What the attention policy is holding, read once when the page opens (a digest empties it). A failed read is "none", not an error: the list is
// an extra beside rules and a page that work without it. Shared by Settings -> Attention and the glance on the Reminders page.
export function useAttentionHeld() {
  const held = ref<HeldList | null>(null)

  onMounted(async () => {
    try {
      held.value = await AttentionService.held()
    } catch {
      held.value = null
    }
  })

  return { held }
}
