import { ref, type Ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { addDraftedBoard, reconcile } from '../../domain/dashboard'
import { KNOWN_CARD_IDS } from '../../components/dashboard/cardRegistry'
import { MAX_BOARDS } from '../../constants/dashboard'
import { errorMessage } from '../../utils/errors'
import type { BoardDraft } from '../../types/panels'

type BoardDraftState = 'idle' | 'adding' | 'added'

/**
 * What the owner can do with a proposed board: add it. Each panel is saved (the same signed-in save a single panel uses), then one layout save puts
 * the new board beside the others. Panels go first: a panel with no card is harmless (it is on the Panels page), a card with no panel is not. There is
 * no rollback across the two stores: a failure says what is saved, and pressing Add again skips the panels already saved. The board limit is checked
 * first, so a board that could never be placed saves nothing.
 */
export function useBoardDraftActions(board: Ref<BoardDraft>) {
  const state = ref<BoardDraftState>('idle')
  const message = ref('')
  // The id each draft panel was saved under (the server may give another when one is taken), kept across a retry.
  const savedAs = new Map<string, string>()

  const panelsOf = () => board.value.sections.flatMap((s) => s.panels)

  async function saveMissingPanels(): Promise<boolean> {
    const all = panelsOf()
    for (const panel of all) {
      if (savedAs.has(panel.id)) continue
      try {
        savedAs.set(panel.id, (await PanelsService.add(panel)).id)
      } catch (err) {
        const count = `${savedAs.size} of ${all.length} panels saved.`
        message.value = `${count} ${errorMessage(err, 'A panel could not be saved.')} Press Add board again to go on with the rest.`
        return false
      }
    }
    return true
  }

  async function add(): Promise<boolean> {
    state.value = 'adding'
    message.value = ''
    const finish = (ok: boolean): boolean => {
      state.value = ok ? 'added' : 'idle'
      return ok
    }
    let stored
    try {
      stored = reconcile(await DashboardService.layout(), KNOWN_CARD_IDS)
    } catch (err) {
      message.value = errorMessage(err, 'The dashboard could not be read.')
      return finish(false)
    }
    if (stored.boards.length >= MAX_BOARDS) {
      message.value = `You already have ${MAX_BOARDS} boards, the most there can be. Remove one, then add this board.`
      return finish(false)
    }
    if (!(await saveMissingPanels())) return finish(false)
    const rows = board.value.sections.map((s) => ({ name: s.title ?? '', panelIds: s.panels.map((p) => savedAs.get(p.id) ?? p.id) }))
    try {
      await DashboardService.save(addDraftedBoard(stored, board.value.title, rows).layout)
    } catch (err) {
      message.value = `${savedAs.size} panels are saved, but the board could not be added: ${errorMessage(err, 'the layout was not saved')}. Press Add board to try again.`
      return finish(false)
    }
    return finish(true)
  }

  return { state, message, add }
}
