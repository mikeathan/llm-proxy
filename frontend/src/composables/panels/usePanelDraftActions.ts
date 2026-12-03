import { ref, type Ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { addCard, reconcile } from '../../domain/dashboard'
import { panelCardCols, panelCardId } from '../../domain/panels'
import { KNOWN_CARD_IDS } from '../../components/dashboard/cardRegistry'
import { HOME_BOARD_ID } from '../../constants/dashboard'
import { errorMessage } from '../../utils/errors'
import type { PanelDef, PanelDraftState, PanelView } from '../../types/panels'

/** Puts a saved panel's card on Home, as wide as what it shows (panelCardCols); a card already there is left as it is. */
export async function placeOnHome(panel: PanelDef): Promise<void> {
  const stored = reconcile(await DashboardService.layout(), KNOWN_CARD_IDS)
  await DashboardService.save(addCard(stored, HOME_BOARD_ID, { id: panelCardId(panel.id), cols: panelCardCols(panel), rows: 1 }))
}

/**
 * What the owner can do with a proposed panel: preview it (one read of its tools, with the passphrase, nothing saved) and add it (saved with
 * the passphrase, then placed on Home). A draft that replaces a saved panel is saved over it (same id), so its card stays where it is. The
 * shared HTTP client asks for the passphrase. A panel that saved but could not be placed says so, so the owner adds the card from the
 * dashboard instead of saving it twice.
 */
export function usePanelDraftActions(panel: Ref<PanelDef>, replaces: Ref<boolean> = ref(false)) {
  const state = ref<PanelDraftState>('idle')
  const preview = ref<PanelView | null>(null)
  const message = ref('')

  async function showPreview(): Promise<void> {
    state.value = 'previewing'
    message.value = ''
    try {
      preview.value = await PanelsService.preview(panel.value)
    } catch (err) {
      message.value = errorMessage(err, 'The preview could not be read.')
    } finally {
      state.value = 'idle'
    }
  }

  async function add(): Promise<boolean> {
    state.value = 'adding'
    message.value = ''
    let saved: PanelDef
    try {
      saved = replaces.value ? await PanelsService.change(panel.value) : await PanelsService.add(panel.value)
    } catch (err) {
      message.value = errorMessage(err, 'The panel could not be saved.')
      state.value = 'idle'
      return false
    }
    if (replaces.value) {
      state.value = 'added'
      return true
    }
    try {
      await placeOnHome(saved)
    } catch {
      message.value = 'The panel is saved, but its card could not be put on Home. Add it from the dashboard: Edit, then Add card.'
    }
    state.value = 'added'
    return true
  }

  return { state, preview, message, showPreview, add }
}
