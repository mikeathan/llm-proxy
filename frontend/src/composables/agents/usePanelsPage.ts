import { computed, ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { SourcesService } from '../../services/agents/sourcesService'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { placeOnHome } from '../panels/usePanelDraftActions'
import { usePanelTemplates } from './usePanelTemplates'
import { useUndoOffer } from './useUndoOffer'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import { usePersistedState } from '../ui/usePersistedState'
import { chipsOf, matchesPanel, matchesSourceRow, sourceRowsOf } from '../../domain/panelBuilder'
import { panelCardId } from '../../domain/panels'
import { reconcile } from '../../domain/dashboard'
import { KNOWN_CARD_IDS } from '../../components/dashboard/cardRegistry'
import { HOME_BOARD_ID } from '../../constants/dashboard'
import { panelCopyTitle, panelDuplicated, panelRenamed, panelRefreshed } from '../../constants/panels'
import { errorMessage } from '../../utils/errors'
import type { HttpSource, PanelDef, PanelsAnswer, PanelsFilter, PanelsLayout, PanelTemplate, PanelView } from '../../types/panels'

/**
 * The Panels page (plan panels-redesign-and-read-explorer, F3): the saved panels, each with one reading so the page shows it as Home does and
 * says how it stands, which of them are on Home, and what every source offers to add. Each change needs the passphrase (the shared client asks)
 * and a removal is undone from its notice (ADR-0110). A panel's reading is read once when the page opens; the page does not poll.
 * Plan panels-page-tidy (T2 to T4): one row per source to start a panel from (never one per read), category chips and a search over both the
 * panels and the source rows, and the panels as a list or as cards, the choice kept in the browser. Refresh now (a row's menu) asks the server for a
 * fresh read of one panel and shows it in place; the server answers with its kept reading when asked again within 30 s.
 */
/** Where the browser keeps how the owner likes the panels drawn. */
const LAYOUT_KEY = 'agents.panels.layout'

export function usePanelsPage() {
  const answer = ref<PanelsAnswer | null>(null)
  const sources = ref<HttpSource[]>([])
  const views = ref<Record<string, PanelView | null>>({})
  const onHome = ref<Set<string>>(new Set())
  const loading = ref(true)
  const error = ref('')
  const busy = ref('')
  const toast = useToast()
  const undo = useUndoOffer()
  const refresh = useAgentsRefresh()
  // This page reads itself after its own change; a bump it made itself is not a cue to read everything again (sources review 2026-12-17).
  const self = {}
  const changedElsewhere = () => refresh.byOther(self)
  const templates = usePanelTemplates()
  const filter = ref<PanelsFilter>('all')
  const query = ref('')
  const layout = usePersistedState<PanelsLayout>(LAYOUT_KEY, { version: 1, fallback: 'list', parse: (d) => (d === 'list' || d === 'cards' ? d : null) })

  async function readViews(list: readonly PanelDef[]): Promise<void> {
    views.value = Object.fromEntries(list.map((p) => [p.id, views.value[p.id] ?? null]))
    await Promise.all(list.map(async (p) => {
      const view = await PanelsService.data(p.id).catch(() => null)
      views.value = { ...views.value, [p.id]: view }
    }))
  }

  async function readHome(): Promise<void> {
    const layout = reconcile(await DashboardService.layout(), KNOWN_CARD_IDS)
    onHome.value = new Set(layout.boards.find((b) => b.id === HOME_BOARD_ID)?.cards.map((c) => c.id) ?? [])
  }

  async function load(): Promise<void> {
    try {
      const [panels, sourceList] = await Promise.all([PanelsService.list(), SourcesService.list().catch(() => null)])
      answer.value = panels
      sources.value = sourceList?.sources ?? []
      error.value = ''
      await readHome().catch(() => undefined)
      void readViews(panels.panels ?? [])
    } catch (e) {
      error.value = errorMessage(e, 'The panels could not be read.')
    } finally {
      loading.value = false
    }
  }

  const panels = computed(() => answer.value?.panels ?? [])
  const rows = computed(() => sourceRowsOf(sources.value))
  const chips = computed(() => chipsOf(rows.value, panels.value, sources.value))
  const hasWidgets = computed(() => panels.value.some((p) => p.widget))
  // A chip that is gone (its last panel removed) reads as All.
  const active = computed<PanelsFilter>(() => (filter.value === 'widgets' ? hasWidgets.value : filter.value !== 'all' && chips.value.includes(filter.value)) ? filter.value : 'all')
  const shownPanels = computed(() => panels.value.filter((p) => matchesPanel(p, sources.value, active.value, query.value)))
  const shownRows = computed(() => rows.value.filter((r) => matchesSourceRow(r, active.value, query.value)))
  const isOnHome = (p: PanelDef) => onHome.value.has(panelCardId(p.id))

  async function run(p: PanelDef, work: () => Promise<unknown>, done: string): Promise<void> {
    busy.value = p.id
    try {
      await work()
      toast.success(done)
      await load()
      refresh.bump(self)
    } catch (e) {
      toast.error(errorMessage(e, 'That did not work.'))
    } finally {
      busy.value = ''
    }
  }

  const putOnHome = (p: PanelDef) => run(p, () => placeOnHome(p), `${p.title} is on Home`)
  const duplicate = (p: PanelDef) => run(p, () => PanelsService.add({ ...p, id: '', title: panelCopyTitle(p.title) }), panelDuplicated(p.title))

  async function refreshNow(p: PanelDef): Promise<void> {
    busy.value = p.id
    try {
      views.value = { ...views.value, [p.id]: await PanelsService.data(p.id, true) }
      toast.success(panelRefreshed(p.title))
    } catch (e) {
      toast.error(errorMessage(e, 'The panel could not be read.'))
    } finally {
      busy.value = ''
    }
  }

  /** Saves a panel under another name (it asks for the passphrase, as every save of a panel does); its card stays where it is. */
  async function rename(p: PanelDef, title: string): Promise<boolean> {
    return changing(p, () => PanelsService.change({ ...p, title }), panelRenamed(title))
  }

  async function remove(p: PanelDef): Promise<void> {
    await changing(p, () => PanelsService.remove(p.id), `${p.title} is removed`)
  }

  /** One change of a saved panel, which its notice can undo. */
  async function changing(p: PanelDef, work: () => Promise<unknown>, done: string): Promise<boolean> {
    busy.value = p.id
    try {
      return await undo.around('panel', p.id, async () => {
        try {
          await work()
          await load()
          refresh.bump(self)
          return true
        } catch (e) {
          toast.error(errorMessage(e, 'That did not work.'))
          return false
        }
      }, done)
    } finally {
      busy.value = ''
    }
  }

  async function addOffer(template: PanelTemplate): Promise<void> {
    if (await templates.add(template)) await load()
  }

  return { answer, panels, sources, views, rows, chips, filter, active, hasWidgets, query, layout, shownPanels, shownRows, loading, error, busy, offerBusy: templates.busy, load, changedElsewhere, isOnHome, putOnHome, refreshNow, duplicate, rename, remove, addOffer }
}
