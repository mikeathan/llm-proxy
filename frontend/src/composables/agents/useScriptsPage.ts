import { computed, ref } from 'vue'
import { ScriptsService } from '../../services/agents/scriptsService'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useUndoOffer } from './useUndoOffer'
import { useToast } from '../useToast'
import { useConfirm } from '../ui/useConfirm'
import { usePersistedState } from '../ui/usePersistedState'
import { SCRIPT_CHANGE_FAILED, SCRIPTS_FILTERS } from '../../constants/scripts'
import { inScriptsFilter, matchesScript, newestFirst, removedWords, removeScriptsQuestion } from '../../domain/scripts'
import { errorMessage } from '../../utils/errors'
import type { ScriptDraftCard, ScriptsFilter, ScriptView } from '../../types/agentHousekeeping'
import type { PanelDraftCard } from '../../types/panels'

/** Where the browser keeps the changes being built, so a reload goes on showing them. */
const CHANGES_KEY = 'agents.scripts.changes'

const text = (v: unknown) => typeof v === 'string' && v !== ''
function parseChanges(data: unknown): Record<string, ScriptDraftCard> | null {
  if (typeof data !== 'object' || data === null || Array.isArray(data)) return null
  const cards = Object.entries(data as Record<string, ScriptDraftCard | null>)
  return Object.fromEntries(cards.filter((e): e is [string, ScriptDraftCard] => text(e[1]?.build) && text(e[1]?.request) && text(e[1]?.replaces) && !e[1]?.added))
}

/**
 * The Scripts page: the saved scripts, narrowed by a chip and a search, and what can be done to them. Every change of a saved script can be undone from its
 * notice (ADR-0110). A change of a script's code is a build started here from the code it has (`changes`, by the script's id), which replaces the script
 * only when the owner presses that on its card.
 */
export function useScriptsPage() {
  const scripts = ref<ScriptView[]>([])
  const limit = ref(0)
  const loading = ref(true)
  const failed = ref('')
  const busy = ref(false)
  const query = ref('')
  const filter = ref<ScriptsFilter>('all')
  const toast = useToast()
  const undo = useUndoOffer()
  const refresh = useAgentsRefresh()
  const { confirm } = useConfirm()

  async function load(): Promise<void> {
    try {
      const answer = await ScriptsService.list()
      scripts.value = newestFirst(answer.scripts ?? [])
      limit.value = answer.max ?? 0
      failed.value = ''
    } catch (e) {
      failed.value = errorMessage(e, 'The scripts could not be read.')
    } finally {
      loading.value = false
    }
  }

  // Every script added is kept until it is removed, whether or not a panel shows it, so the page says how many there are and which are on none.
  const unused = computed(() => scripts.value.filter((s) => !s.panels?.length).length)
  /** The chips that have something to show; a chip whose last script went reads as All. */
  const filters = computed(() => SCRIPTS_FILTERS.filter((f) => scripts.value.some((s) => inScriptsFilter(s, f.value))))
  const active = computed<ScriptsFilter>(() => (filters.value.some((f) => f.value === filter.value) ? filter.value : 'all'))
  const shown = computed(() => scripts.value.filter((s) => inScriptsFilter(s, active.value) && matchesScript(s, query.value)))

  // The ticked scripts, held by id and read against what is shown, so one that is gone or filtered away is never counted or sent.
  const selecting = ref(false)
  const ticked = ref<Set<string>>(new Set())
  const selected = computed(() => shown.value.filter((s) => ticked.value.has(s.id)))
  const allSelected = computed(() => selected.value.length > 0 && selected.value.length === shown.value.length)
  const selectAll = (on: boolean) => { ticked.value = on ? new Set(shown.value.map((s) => s.id)) : new Set() }
  function tick(id: string, on: boolean): void {
    const next = new Set(ticked.value)
    if (on) next.add(id)
    else next.delete(id)
    ticked.value = next
  }
  function setSelecting(on: boolean): void {
    selecting.value = on
    ticked.value = new Set()
  }

  /** Asks, then removes the scripts in one save. The panels that read only them go too: every list reads itself again, and one Undo brings all of it back. */
  async function remove(list: readonly ScriptView[]): Promise<void> {
    if (!list.length || !(await confirm({ ...removeScriptsQuestion(list), type: 'warning' }))) return
    busy.value = true
    try {
      await undo.aroundMany(async () => {
        try {
          const gone = await ScriptsService.remove(list.map((s) => s.id))
          setSelecting(false)
          refresh.bump()
          // Scripts first: a panel comes back onto a script that is there.
          return [...gone.scripts.map((name) => ({ kind: 'script' as const, name })), ...gone.panels.map((name) => ({ kind: 'panel' as const, name }))]
        } catch (e) {
          toast.error(errorMessage(e, 'Nothing was removed.'))
          return null
        }
      }, removedWords(list))
    } finally {
      busy.value = false
    }
  }

  /** Switches a script off or on, or renames it, as one change the notice can undo. */
  async function update(s: ScriptView, what: { off?: boolean; title?: string }, message: string): Promise<boolean> {
    busy.value = true
    try {
      return await undo.around('script', s.id, async () => {
        try {
          await ScriptsService.update(s.id, what)
          refresh.bump()
          return true
        } catch (e) {
          toast.error(errorMessage(e, 'The script was not changed.'))
          return false
        }
      }, message)
    } finally {
      busy.value = false
    }
  }
  const toggle = (s: ScriptView) => update(s, { off: !s.off }, s.off ? `${s.title} is on again.` : `${s.title} is switched off: panels on it show that until you switch it on.`)
  const rename = (s: ScriptView, title: string) => update(s, { title }, `Renamed to ${title}.`)

  // The panel drafted over a script, drawn by the same card the chat uses (preview, then Add with the passphrase); nothing is saved by drafting.
  const drafts = ref<Record<string, PanelDraftCard>>({})
  const drafting = ref('')
  const problems = ref<Record<string, string>>({})
  const without = <T>(all: Record<string, T>, id: string): Record<string, T> => Object.fromEntries(Object.entries(all).filter(([k]) => k !== id))
  async function draftPanel(s: ScriptView): Promise<void> {
    drafting.value = s.id
    problems.value = without(problems.value, s.id)
    try {
      const panel = await ScriptsService.panel(s.id)
      drafts.value = { ...drafts.value, [s.id]: { key: `script|${s.id}|${panel.id}`, conversationId: '', workspace_id: '', panel } }
    } catch (e) {
      problems.value = { ...problems.value, [s.id]: errorMessage(e, 'The panel could not be drafted.') }
    } finally {
      drafting.value = ''
    }
  }
  const closeDraft = (id: string) => { drafts.value = without(drafts.value, id) }

  const changes = usePersistedState<Record<string, ScriptDraftCard>>(CHANGES_KEY, { version: 1, fallback: {}, parse: parseChanges })
  /** Starts the build of a change; says whether it started. */
  async function change(s: ScriptView, words: string): Promise<boolean> {
    problems.value = without(problems.value, s.id)
    try {
      const card = await ScriptsService.change(s.id, words)
      changes.value = { ...changes.value, [s.id]: { ...card, key: `script|${card.build}`, conversationId: '', workspace_id: '' } }
      return true
    } catch (e) {
      problems.value = { ...problems.value, [s.id]: errorMessage(e, SCRIPT_CHANGE_FAILED) }
      return false
    }
  }
  const closeChange = (id: string) => { changes.value = without(changes.value, id) }
  /** The build is saved, over this script or as a new one beside it: the card goes on saying which until it is closed, and the lists read again. */
  function changed(id: string, savedAs: string, replaced: boolean): void {
    const card = changes.value[id]
    if (card) changes.value = { ...changes.value, [id]: { ...card, added: true, replaced, scriptId: savedAs } }
    refresh.bump()
  }

  return {
    scripts, limit, loading, failed, busy, query, filter, filters, active, shown, unused, load, refreshed: refresh.tick,
    selecting, setSelecting, ticked, selected, allSelected, selectAll, tick, remove, toggle, rename,
    drafts, drafting, problems, draftPanel, closeDraft, changes, change, closeChange, changed,
  }
}
