import { onMounted, onUnmounted, ref } from 'vue'
import { FollowUpService } from '../../services/reminders/followUpService'
import { POLL_INTERVAL_MS } from '../../constants/api'
import type { FollowUpItem } from '../../types/followups'

const ACTION_FAILED = 'The change could not be made.'

// The assistant's follow-ups, shared by everything that shows them (the Reminders page, the dashboard's Reminders card): one copy of the
// data and one timer however many are mounted, as useReminders does. The timer runs while at least one consumer is mounted, pauses while
// the tab is hidden and reads again when it is shown; when the last consumer goes, the timer stops and the data is dropped.
// A first read that fails leaves the list empty and the section hidden (follow-ups are a bonus on a page whose own list reports its
// error); a later read that fails keeps the list it had, so the section does not blink away.
const items = ref<FollowUpItem[]>([])
const actionError = ref('')
// The follow-up a change is being made to ('*' while the finished ones are cleared); empty when none. One change at a time.
const busy = ref('')

let consumers = 0
let timer: ReturnType<typeof setInterval> | null = null
// Bumped when the data is dropped, so a read that was in flight is ignored.
let epoch = 0

async function load() {
  const mine = epoch
  try {
    const list = (await FollowUpService.list()).items
    if (mine === epoch) items.value = list
  } catch {
    // Keep what was shown: a failed refresh is not news.
  }
}

const startTimer = () => {
  if (!timer) timer = setInterval(load, POLL_INTERVAL_MS)
}
const stopTimer = () => {
  if (timer) clearInterval(timer)
  timer = null
}

function onVisibilityChange() {
  if (document.visibilityState === 'hidden') {
    stopTimer()
  } else if (!timer) {
    void load()
    startTimer()
  }
}

function acquire() {
  consumers++
  if (consumers > 1) return
  void load()
  if (document.visibilityState !== 'hidden') startTimer()
  document.addEventListener('visibilitychange', onVisibilityChange)
}

function release() {
  consumers--
  if (consumers > 0) return
  stopTimer()
  document.removeEventListener('visibilitychange', onVisibilityChange)
  epoch++
  items.value = []
  actionError.value = ''
  busy.value = ''
}

async function change(id: string, action: () => Promise<unknown>): Promise<boolean> {
  if (busy.value) return false
  busy.value = id
  actionError.value = ''
  try {
    await action()
    await load()
    return true
  } catch (e) {
    actionError.value = e instanceof Error && e.message ? e.message : ACTION_FAILED
    return false
  } finally {
    busy.value = ''
  }
}

const cancel = (id: string) => change(id, () => FollowUpService.cancel(id))
const snooze = (id: string, minutes: number) => change(id, () => FollowUpService.snooze(id, minutes))
const remove = (id: string) => change(id, () => FollowUpService.remove(id))
const clearFinished = () => change('*', () => FollowUpService.clearFinished())

export function useFollowUps() {
  onMounted(acquire)
  onUnmounted(release)
  return { items, actionError, busy, load, cancel, snooze, remove, clearFinished }
}
