import { computed, onMounted, ref } from 'vue'
import { GoalService } from '../../services/reminders/goalService'
import { usePolling } from '../ui/usePolling'
import { POLL_INTERVAL_MS } from '../../constants/api'
import { GOAL_ACTION_FAILED, GOAL_FINISHED_STATUSES, GOAL_LOAD_FAILED } from '../../constants/goals'
import type { GoalAction, GoalDraft, GoalItem } from '../../types/goals'

const reason = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback)

// The owner's goals for the Reminders page. A goal's journal is read when its details are opened and replaced by each answer to a change, so the list
// stays light. The list refreshes while the page is open and the tab is visible. `available` is false while the goals service is off: the page then
// leaves the section out, as it does for follow-ups.
export function useGoals() {
  const items = ref<GoalItem[]>([])
  const details = ref<Record<string, GoalItem>>({})
  const loading = ref(true)
  const available = ref(true)
  const error = ref('')
  const actionError = ref('')
  const saving = ref(false)

  const live = computed(() => items.value.filter((g) => !GOAL_FINISHED_STATUSES.includes(g.status)))
  const finished = computed(() => items.value.filter((g) => GOAL_FINISHED_STATUSES.includes(g.status)))

  async function load() {
    try {
      const list = await GoalService.list()
      items.value = list.items
      available.value = list.available
      error.value = ''
    } catch (e) {
      error.value = reason(e, GOAL_LOAD_FAILED)
    } finally {
      loading.value = false
    }
  }

  async function openDetail(id: string) {
    try {
      details.value = { ...details.value, [id]: await GoalService.get(id) }
    } catch (e) {
      actionError.value = reason(e, GOAL_LOAD_FAILED)
    }
  }

  // A change answers with the goal and its journal: keep it for the open details, then refresh the list.
  async function change(run: () => Promise<GoalItem>): Promise<boolean> {
    actionError.value = ''
    saving.value = true
    try {
      const goal = await run()
      if (goal.id in details.value || goal.journal) details.value = { ...details.value, [goal.id]: goal }
      await load()
      return true
    } catch (e) {
      actionError.value = reason(e, GOAL_ACTION_FAILED)
      return false
    } finally {
      saving.value = false
    }
  }

  const create = (draft: GoalDraft) => change(() => GoalService.create(draft))
  const act = (id: string, action: GoalAction) => change(() => GoalService.act(id, action))
  const steer = (id: string, text: string) => change(() => GoalService.steer(id, text))

  onMounted(() => void load())
  usePolling(() => void load(), POLL_INTERVAL_MS)
  return { items, live, finished, details, loading, available, error, actionError, saving, load, openDetail, create, act, steer }
}
