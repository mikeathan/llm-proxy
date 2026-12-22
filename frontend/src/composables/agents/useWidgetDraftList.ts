import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { WidgetsService } from '../../services/agents/widgetsService'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import { useConfirm } from '../ui/useConfirm'
import { DRAFTS_TITLE, draftDiscardQuestion } from '../../constants/drafts'
import { errorMessage } from '../../utils/errors'
import type { WidgetDraft, WidgetDraftCard } from '../../types/widgets'

/** How often the list is read again while one of its widgets is still being built. */
const BUILDING_MS = 10_000

/**
 * The widgets that are built, or being built, and not on any board (ADR-0163), as the Panels page lists them. `cards` is what the chat's own card takes, so a
 * draft is tried, changed and added here exactly as in the chat it came from; one gone back to its earlier version goes on as that build.
 */
export function useWidgetDraftList() {
  const drafts = ref<WidgetDraft[]>([])
  const open = ref('')
  const busy = ref('')
  const back = ref<Record<string, string>>({})
  const toast = useToast()
  const { confirm } = useConfirm()
  const { tick } = useAgentsRefresh()
  let timer: ReturnType<typeof setTimeout> | undefined
  let here = true
  // From the press of Add until the widget is on Home its row stays, or its card could not say what went wrong.
  let placing = false

  async function load(): Promise<void> {
    clearTimeout(timer)
    if (placing) return
    try {
      drafts.value = (await WidgetsService.drafts()).drafts ?? []
    } catch {
      // The list is an extra of the page: a failed read keeps what was shown, and the next one tries again.
    }
    clearTimeout(timer)
    if (here && drafts.value.some((d) => d.state === 'building')) timer = setTimeout(() => void load(), BUILDING_MS)
  }

  function cardOf(d: WidgetDraft): WidgetDraftCard {
    const { at: _at, state: _state, ...card } = d
    const earlier = back.value[d.build]
    if (earlier) {
      const { change: _change, before: _before, ...kept } = card
      return { ...kept, build: earlier, key: `draft|${earlier}`, conversationId: '', workspace_id: '' }
    }
    return { ...card, key: `draft|${d.build}`, conversationId: '', workspace_id: '' }
  }

  const toggle = (d: WidgetDraft) => { open.value = open.value === d.build ? '' : d.build }
  function goBack(d: WidgetDraft): void {
    if (d.before) back.value = { ...back.value, [d.build]: d.before }
  }

  /** The draft goes on as another build: the list has it under that one, which stays open. */
  async function changed(build: string): Promise<void> {
    open.value = build
    await load()
  }

  const adding = () => { placing = true }
  async function settled(d: WidgetDraft, problem: string): Promise<void> {
    placing = false
    if (problem) toast.error(problem)
    else toast.success(d.replaces ? `${d.replaces_title ?? d.title} is changed on your boards` : `${d.title} is added and on Home`)
    await load()
  }

  async function discard(d: WidgetDraft): Promise<void> {
    if (!(await confirm({ ...draftDiscardQuestion(d.title, d.state === 'building'), type: 'warning' }))) return
    busy.value = d.build
    try {
      await WidgetsService.discardDraft(d.build)
    } catch (e) {
      toast.error(errorMessage(e, 'The draft was not discarded.'))
    } finally {
      busy.value = ''
    }
    await load()
  }

  onMounted(() => void load())
  onBeforeUnmount(() => { here = false; clearTimeout(timer) })
  watch(tick, () => void load())
  return { title: DRAFTS_TITLE, drafts, open, busy, toggle, cardOf, goBack, changed, adding, settled, discard }
}
