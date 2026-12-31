import { computed, onMounted, onUnmounted } from 'vue'
import { LabService } from '../../services/lab/labService'
import { LAB_ACTIVITY_BUSY_MS, LAB_ACTIVITY_IDLE_MS } from '../../constants/shellEager'
import { usePersistedState } from '../ui/usePersistedState'
import type { LabBrief, LabMark, LabState } from '../../types/lab'

// What the Lab is waited for, for the mark on its tab: a build that runs, and one that ended since the owner last looked at the Lab. The server keeps no such
// thing, so what was seen building is kept in this browser, and a build that ended while the page was closed is still told of. There is one poller however many
// places show the mark, and the Lab's own reads of the list are taken too, so a build that was just asked for shows at once.
const parse = (v: unknown): Record<string, LabState> | null => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, LabState>) : null)
/** The experiments that were seen building, each with how it stands now. */
const waited = usePersistedState<Record<string, LabState>>('lab-waited', { version: 1, parse, fallback: {} })

export function noteLabList(list: readonly LabBrief[]): void {
  const next: Record<string, LabState> = {}
  for (const e of list) if (e.state === 'building' || e.id in waited.value) next[e.id] = e.state
  if (JSON.stringify(next) !== JSON.stringify(waited.value)) waited.value = next
}

/** The owner has the Lab in front of them: what ended is seen. */
export function seeLab(): void {
  const left = Object.entries(waited.value).filter(([, state]) => state === 'building')
  if (left.length !== Object.keys(waited.value).length) waited.value = Object.fromEntries(left)
}

export function labMark(): LabMark | null {
  const states = Object.values(waited.value)
  return (['building', 'failed', 'ready'] as const).find((mark) => states.includes(mark)) ?? null
}

let users = 0
let timer: ReturnType<typeof setTimeout> | null = null

async function refresh(): Promise<void> {
  try {
    noteLabList((await LabService.list()).experiments)
  } catch {
    // A server that cannot answer changes nothing on the screen.
  }
}
function plan() {
  if (timer !== null) clearTimeout(timer)
  timer = null
  if (!users) return
  timer = setTimeout(async () => {
    if (document.visibilityState !== 'hidden') await refresh()
    plan()
  }, labMark() === 'building' ? LAB_ACTIVITY_BUSY_MS : LAB_ACTIVITY_IDLE_MS)
}

/** The mark for a component: shares one poller with every other component that asks. */
export function useLabActivity() {
  onMounted(() => {
    users++
    if (users === 1) void refresh().then(plan)
  })
  onUnmounted(() => {
    users = Math.max(0, users - 1)
    if (!users) plan()
  })
  return { mark: computed(labMark), see: seeLab }
}

/** Test seam: forgets what was waited for and stops the poller. */
export function resetLabActivity(): void {
  users = 0
  plan()
  waited.value = {}
}
