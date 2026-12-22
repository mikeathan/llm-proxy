import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { SourcesService } from '../../services/agents/sourcesService'
import { placeOnHome } from '../panels/usePanelDraftActions'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import { autoTitleOf, blankPanel, columnPiece, DEFAULT_PANEL_EVERY, pieceOf, readCounts, sourceOfTool } from '../../domain/panelBuilder'
import { BUILDER_IS_WIDGET } from '../../constants/widgets'
import { BUILDER_MAX_PIECES, BUILDER_NOT_FOUND, BUILDER_REFRESH_CHOICES, panelEvery, BUILDER_READ_FAILED, BUILDER_SAVE_FAILED, BUILDER_TITLE_NEEDED, builderSaved, SOURCE_TOOL_PREFIX } from '../../constants/panels'
import { withoutUnusedChoices } from '../../domain/panelChoices'
import { errorMessage } from '../../utils/errors'
import type { AnswerColumnPick, HttpSource, PanelDef, PanelPiece, PanelView, SourceTestAnswer } from '../../types/panels'

/** How long the builder waits after the last change before it previews the panel again. */
const PREVIEW_DELAY_MS = 600

/**
 * The panel builder (plan panels-redesign-and-read-explorer, F4; ADR-0147): a new panel, or a saved one by its id. The owner reads one source's
 * read once (the test route: nothing saved), clicks values in its answer, and each becomes a piece that reads the answer itself. Each piece keeps
 * its own source and read, so one panel holds values from several reads and sources (plan panels-page-tidy, T1): the read list says how many
 * pieces each read gives, and the title follows what the panel reads until the owner types one. The panel is
 * previewed after each change (one preview at a time, the last change wins) and saved with the passphrase; a new one also goes on Home when asked.
 */
export function usePanelBuilder(panelId: string, start?: { source: string; read?: string }) {
  const toast = useToast()
  const refresh = useAgentsRefresh()
  const isNew = panelId === 'new'
  const draft = ref<PanelDef>(blankPanel())
  const baseline = ref('')
  const sources = ref<HttpSource[]>([])
  const loading = ref(true)
  const loadError = ref('')
  const source = ref(start?.source ?? '')
  const read = ref(start?.read ?? '')
  const reading = ref(false)
  const answer = ref<SourceTestAnswer | null>(null)
  const preview = ref<PanelView | null>(null)
  const previewing = ref(false)
  const previewError = ref('')
  const saving = ref(false)
  const saveError = ref('')
  const putOnHome = ref(isNew)

  const dirty = computed(() => JSON.stringify(draft.value) !== baseline.value)
  const chosen = computed(() => sources.value.find((s) => s.name === source.value))
  const tool = computed(() => SOURCE_TOOL_PREFIX + source.value)
  const full = computed(() => draft.value.pieces.length >= BUILDER_MAX_PIECES)
  // The paths already on the panel from the read that is open, so the explorer marks them.
  const counts = computed(() => readCounts(draft.value.pieces, tool.value))
  const picked = computed(() => draft.value.pieces.filter((p) => p.tool === tool.value && p.args?.read === read.value && p.path).map((p) => p.path as string))
  // The slowest source a piece reads sets the least refresh that shows anything new.
  const floor = computed(() => {
    const names = new Set(draft.value.pieces.map((p) => sourceOfTool(p.tool)).filter(Boolean))
    return sources.value.filter((s) => names.has(s.name)).reduce((most, s) => (s.every && s.every > most.every ? { name: s.name, every: s.every } : most), { name: '', every: 0 })
  })

  async function load(): Promise<void> {
    try {
      const [list, panels] = await Promise.all([SourcesService.list(), isNew ? Promise.resolve(null) : PanelsService.list()])
      sources.value = (list.sources ?? []).filter((s) => s.enabled)
      if (!isNew) {
        const found = panels?.panels.find((p) => p.id === panelId)
        if (!found) throw new Error(BUILDER_NOT_FOUND)
        if (found.widget) throw new Error(BUILDER_IS_WIDGET)
        draft.value = structuredClone(found)
      }
      baseline.value = JSON.stringify(draft.value)
      // A saved panel opens on what its first piece reads, so Edit shows the data it was made from (and the values on it, marked).
      const first = draft.value.pieces.find((p) => sources.value.some((s) => s.name === sourceOfTool(p.tool)))
      const opensOnPiece = !source.value && !!first
      if (opensOnPiece) {
        source.value = sourceOfTool(first.tool)
        const r = first.args?.read
        if (typeof r === 'string' && chosen.value?.reads.some((x) => x.name === r)) read.value = r
      }
      if (!source.value && sources.value.length === 1) source.value = sources.value[0]!.name
      if (!read.value && chosen.value?.reads.length) read.value = chosen.value.reads[0]!.name
      loadError.value = ''
      if (draft.value.pieces.length) void runPreview()
      if (opensOnPiece) void readIt()
    } catch (e) {
      loadError.value = errorMessage(e, BUILDER_NOT_FOUND)
    } finally {
      loading.value = false
    }
  }

  // A new source starts on its first read, unless it has the read already open (one set with the source, as a saved panel opens); a read that
  // changes drops the answer of the one before.
  watch(source, () => {
    if (!chosen.value?.reads.some((r) => r.name === read.value)) read.value = chosen.value?.reads[0]?.name ?? ''
  })
  // Each read asked gets a number; an answer that comes back after a later read was asked, or after the source or read changed, is dropped, so
  // the last read chosen wins. Synchronous, so a read chosen and read at once is never cleared after its answer lands.
  let asked = 0
  watch([source, read], () => {
    asked++
    answer.value = null
    reading.value = false
  }, { flush: 'sync' })
  /** Reads the open source's read once, through the test route, so its whole answer can be explored. */
  async function readIt(): Promise<void> {
    if (!source.value || !read.value) return
    const mine = ++asked
    reading.value = true
    try {
      const got = await SourcesService.test({ name: source.value, read: read.value })
      if (mine === asked) answer.value = got
    } catch (e) {
      if (mine === asked) answer.value = { ok: false, problem: errorMessage(e, BUILDER_READ_FAILED) }
    } finally {
      if (mine === asked) reading.value = false
    }
  }

  /** Opens one of the source's reads and reads it at once. */
  function choose(name: string): void {
    read.value = name
    void readIt()
  }

  // The title the builder last gave the panel; while the title is still that (or empty), it follows what the panel reads.
  let autoTitle = ''
  function setPieces(pieces: PanelPiece[]): void {
    const title = draft.value.title.trim()
    if (!title || title === autoTitle) {
      autoTitle = autoTitleOf(pieces)
      draft.value = withoutUnusedChoices({ ...draft.value, pieces, title: autoTitle })
    } else {
      draft.value = withoutUnusedChoices({ ...draft.value, pieces })
    }
  }
  const addPiece = (piece: PanelPiece) => {
    if (full.value) return
    setPieces([...draft.value.pieces, piece])
    // A new panel's refresh starts at the source's own limit when that is slower: reading it more often would only show the same reading.
    const limit = chosen.value?.every ?? 0
    if (isNew && !draft.value.manual && limit > (draft.value.every ?? DEFAULT_PANEL_EVERY)) draft.value = { ...draft.value, every: limit }
  }
  const pick = (path: string, value: unknown) => addPiece(pieceOf(tool.value, read.value, path, value))
  const pickColumn = (column: AnswerColumnPick) => addPiece(columnPiece(tool.value, read.value, column))
  const unpick = (path: string) => setPieces(draft.value.pieces.filter((p) => !(p.tool === tool.value && p.args?.read === read.value && p.path === path)))
  const setPiece = (i: number, piece: PanelPiece) => setPieces(draft.value.pieces.map((p, j) => (j === i ? piece : p)))
  const removePiece = (i: number) => setPieces(draft.value.pieces.filter((_, j) => j !== i))
  function movePiece(i: number, by: -1 | 1) {
    const j = i + by
    if (j < 0 || j >= draft.value.pieces.length) return
    const next = [...draft.value.pieces]
    ;[next[i], next[j]] = [next[j]!, next[i]!]
    setPieces(next)
  }
  /** The refresh, in seconds; 0 reads the panel only when its card is shown and on Refresh. */
  const refreshEvery = computed({
    get: () => (draft.value.manual ? 0 : draft.value.every ?? DEFAULT_PANEL_EVERY),
    set: (seconds: number) => (draft.value = seconds === 0 ? { ...draft.value, manual: true } : { ...draft.value, manual: false, every: seconds }),
  })

  // The choices of refresh, with the panel's own when it is none of them (a panel saved from a chat may refresh every 30 minutes).
  const refreshChoices = computed<{ value: number; label: string }[]>(() => {
    const now = refreshEvery.value
    const list: { value: number; label: string }[] = [...BUILDER_REFRESH_CHOICES]
    return list.some((c) => c.value === now) ? list : [{ value: now, label: panelEvery(now) }, ...list]
  })

  // The preview: one at a time, after the owner stops changing the panel for a moment; a change made during one previews again after it.
  let timer: ReturnType<typeof setTimeout> | undefined
  let again = false
  async function runPreview(): Promise<void> {
    if (previewing.value) {
      again = true
      return
    }
    if (!draft.value.pieces.length) {
      preview.value = null
      return
    }
    previewing.value = true
    try {
      preview.value = await PanelsService.preview({ ...draft.value, title: draft.value.title.trim() || draft.value.pieces[0]!.title })
      previewError.value = ''
    } catch (e) {
      previewError.value = errorMessage(e, 'The preview could not be read.')
    } finally {
      previewing.value = false
    }
    if (again) {
      again = false
      await runPreview()
    }
  }
  watch(() => JSON.stringify(draft.value.pieces), () => {
    clearTimeout(timer)
    timer = setTimeout(() => void runPreview(), PREVIEW_DELAY_MS)
  })
  onBeforeUnmount(() => clearTimeout(timer))

  /** Saves the panel; a new one goes on Home when asked. True when it was saved. */
  async function save(): Promise<boolean> {
    if (!draft.value.title.trim()) {
      saveError.value = BUILDER_TITLE_NEEDED
      return false
    }
    saving.value = true
    saveError.value = ''
    try {
      const saved = isNew ? await PanelsService.add(draft.value) : await PanelsService.change(draft.value)
      if (isNew && putOnHome.value) await placeOnHome(saved).catch(() => undefined)
      baseline.value = JSON.stringify(draft.value)
      toast.success(builderSaved(saved.title))
      refresh.bump()
      return true
    } catch (e) {
      saveError.value = errorMessage(e, BUILDER_SAVE_FAILED)
      return false
    } finally {
      saving.value = false
    }
  }

  return {
    isNew, draft, dirty, sources, loading, loadError, source, read, chosen, reading, answer, picked, counts, full, floor, refreshEvery, refreshChoices, putOnHome,
    preview, previewing, previewError, saving, saveError, load, readIt, choose, pick, pickColumn, unpick, setPiece, removePiece, movePiece, save,
  }
}
