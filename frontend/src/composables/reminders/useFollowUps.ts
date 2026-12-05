import { onMounted, onUnmounted, ref } from 'vue'
import { FollowUpService } from '../../services/reminders/followUpService'
import { POLL_INTERVAL_MS } from '../../constants/api'
import type { FollowUpItem } from '../../types/followups'

const ACTION_FAILED = 'The change could not be made.'

// The assistant's follow-ups for the Reminders page. A failed read leaves the list empty and the section hidden: follow-ups are a bonus on a page
// whose own list is read separately, and its error is shown there. The list refreshes while the page is open and the tab is visible.
export function useFollowUps() {
  const items = ref<FollowUpItem[]>([])
  const actionError = ref('')
  let timer: ReturnType<typeof setInterval> | null = null

  async function load() {
    try {
      items.value = (await FollowUpService.list()).items
    } catch {
      items.value = []
    }
  }

  async function change(action: () => Promise<unknown>): Promise<boolean> {
    actionError.value = ''
    try {
      await action()
      await load()
      return true
    } catch (e) {
      actionError.value = e instanceof Error && e.message ? e.message : ACTION_FAILED
      return false
    }
  }

  const cancel = (id: string) => change(() => FollowUpService.cancel(id))
  const snooze = (id: string, minutes: number) => change(() => FollowUpService.snooze(id, minutes))
  const tick = () => {
    if (document.visibilityState !== 'hidden') void load()
  }

  onMounted(() => {
    void load()
    timer = setInterval(tick, POLL_INTERVAL_MS)
  })
  onUnmounted(() => {
    if (timer) clearInterval(timer)
    timer = null
  })
  return { items, actionError, load, cancel, snooze }
}
