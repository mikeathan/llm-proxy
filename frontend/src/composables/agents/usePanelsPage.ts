import { computed, ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { SourcesService } from '../../services/agents/sourcesService'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { placeOnHome } from '../panels/usePanelDraftActions'
import { usePanelTemplates } from './usePanelTemplates'
import { useUndoOffer } from './useUndoOffer'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import { offersOf } from '../../domain/panelBuilder'
import { panelCardId } from '../../domain/panels'
import { reconcile } from '../../domain/dashboard'
import { KNOWN_CARD_IDS } from '../../components/dashboard/cardRegistry'
import { HOME_BOARD_ID } from '../../constants/dashboard'
import { panelCopyTitle, panelDuplicated } from '../../constants/panels'
import { errorMessage } from '../../utils/errors'
import type { HttpSource, PanelDef, PanelsAnswer, PanelTemplate, PanelView } from '../../types/panels'

/**
 * The Panels page (plan panels-redesign-and-read-explorer, F3): the saved panels, each with one reading so the page shows it as Home does and
 * says how it stands, which of them are on Home, and what every source offers to add. Each change needs the passphrase (the shared client asks)
 * and a removal is undone from its notice (ADR-0110). A panel's reading is read once when the page opens; the page does not poll.
 */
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
  const templates = usePanelTemplates()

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
  const offers = computed(() => offersOf(sources.value))
  const isOnHome = (p: PanelDef) => onHome.value.has(panelCardId(p.id))

  async function run(p: PanelDef, work: () => Promise<unknown>, done: string): Promise<void> {
    busy.value = p.id
    try {
      await work()
      toast.success(done)
      await load()
      refresh.bump()
    } catch (e) {
      toast.error(errorMessage(e, 'That did not work.'))
    } finally {
      busy.value = ''
    }
  }

  const putOnHome = (p: PanelDef) => run(p, () => placeOnHome(p), `${p.title} is on Home`)
  const duplicate = (p: PanelDef) => run(p, () => PanelsService.add({ ...p, id: '', title: panelCopyTitle(p.title) }), panelDuplicated(p.title))

  async function remove(p: PanelDef): Promise<void> {
    busy.value = p.id
    try {
      await undo.around('panel', p.id, async () => {
        try {
          await PanelsService.remove(p.id)
          await load()
          refresh.bump()
          return true
        } catch (e) {
          toast.error(errorMessage(e, 'That did not work.'))
          return false
        }
      }, `${p.title} is removed`)
    } finally {
      busy.value = ''
    }
  }

  async function addOffer(template: PanelTemplate): Promise<void> {
    if (await templates.add(template)) await load()
  }

  return { answer, panels, sources, views, offers, loading, error, busy, offerBusy: templates.busy, load, isOnHome, putOnHome, duplicate, remove, addOffer }
}
