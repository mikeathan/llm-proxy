import { computed, ref, toRaw, toValue, type MaybeRefOrGetter, type Ref } from 'vue'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { useToast } from '../useToast'
import { usePersistedState } from '../ui/usePersistedState'
import { addBoard, addCard, visibleLayout, arrangeLayout, arrangementOf, editBoard, resetToShipped, setSpacing as spacingOf, settleLayout, boardsToOffer, isOnBoard, pinToHome, reconcile, removeBoard, removeCard, putBack, removeCardEverywhere, renameBoard, spotsOf, resizeCard, shippedLayout, sourceIsOn, templateOf } from '../../domain/dashboard'
import * as sections from '../../domain/dashboardSections'
import { HOME_BOARD_ID, LAYOUT_LOAD_FAILED, LAYOUT_SAVE_FAILED } from '../../constants/dashboard'
import { errorMessage } from '../../utils/errors'
import type { DashboardBoard, DashboardBoardTemplate, DashboardCardDef, DashboardCols, DashboardLayout, DashboardPlacement, DashboardRows, DashboardSpacing } from '../../types/dashboard'

const STORAGE_VERSION = 1

/**
 * The dashboard's state: the layout the server keeps for the owner, the board that is open in this browser, and the edits.
 * An edit shows at once and is saved after the one before it; if the save fails the layout goes back to what was last saved,
 * and a toast says so. `defs` may change (the owner's panels are read after the page opens). `knownCards` are the cards the screen can draw, so a card it cannot draw never reaches the grid; `enabledStacks` narrows the boards offered and shown.
 */
export function useDashboard(knownCards: ReadonlySet<string>, enabledStacks: Ref<ReadonlySet<string> | null> = ref(null), defs: MaybeRefOrGetter<ReadonlyMap<string, DashboardCardDef>> = new Map()) {
  const toast = useToast()
  const layout = ref<DashboardLayout | null>(null)
  const loading = ref(true)
  const error = ref('')
  const arrange = ref(false)
  const activeId = usePersistedState<string>('dashboard-board', { version: STORAGE_VERSION, parse: (d) => (typeof d === 'string' ? d : null), fallback: HOME_BOARD_ID })

  let confirmed: DashboardLayout | null = null
  let queue: Promise<void> = Promise.resolve()

  // A stack that is off has no board and no cards on the screen; its saved boards are kept for when it is back on.
  const boards = computed<DashboardBoard[]>(() => (layout.value ? visibleLayout(layout.value, toValue(defs), enabledStacks.value).boards : []))
  // A board removed in another browser must not leave this one on a page that does not exist: it falls back to Home.
  const board = computed<DashboardBoard | null>(() => boards.value.find((b) => b.id === activeId.value) ?? boards.value.find((b) => b.id === HOME_BOARD_ID) ?? null)
  const offeredBoards = computed<DashboardBoardTemplate[]>(() => boardsToOffer({ boards: boards.value }, enabledStacks.value))

  /** How the open board is arranged: as shipped, one column choice in every section, or custom. Read from the stored board, because the board on
   * screen leaves out the cards of a stack that is off, and would never match the shipped one. */
  const arrangement = computed(() => {
    const stored = layout.value?.boards.find((b) => b.id === board.value?.id)
    return stored ? arrangementOf(stored) : 'custom'
  })

  async function load(): Promise<void> {
    loading.value = true
    try {
      const stored = await DashboardService.layout()
      const shown = reconcile({ boards: stored.boards ?? [] }, knownCards)
      layout.value = shown
      confirmed = shown
      error.value = ''
    } catch (err) {
      error.value = errorMessage(err, LAYOUT_LOAD_FAILED)
      layout.value ??= reconcile(shippedLayout(), knownCards)
      confirmed ??= layout.value
    } finally {
      loading.value = false
    }
  }

  function change(edited: DashboardLayout): void {
    if (!layout.value || toRaw(edited) === toRaw(layout.value)) return
    // A card added, pinned or put back arrives without a place: every board with sections is settled before it shows or is saved.
    const next = settleLayout(edited)
    layout.value = next
    queue = queue.then(async () => {
      try {
        await DashboardService.save(next)
        confirmed = next
      } catch {
        // Only the newest edit goes back: an older failure under a newer edit is replaced by that edit's own save.
        if (layout.value && toRaw(layout.value) === next && confirmed) layout.value = confirmed
        toast.error(LAYOUT_SAVE_FAILED)
      }
    })
  }

  const edit = (apply: (l: DashboardLayout, boardId: string) => DashboardLayout) => {
    const current = board.value
    if (layout.value && current) change(apply(layout.value, current.id))
  }

  const resize = (cardId: string, size: { cols?: DashboardCols; rows?: DashboardRows }) => edit((l, b) => resizeCard(l, b, cardId, size))
  /** Puts a card in a column of a section: before `beforeId` when that card is in it, else at the end. */
  const moveTo = (cardId: string, sectionId: string, column: number, beforeId: string | null) => edit((l, b) => editBoard(l, b, (x) => sections.moveCardTo(x, cardId, sectionId, column, beforeId)))
  /** One place earlier or later in the card's own column. */
  const moveWithin = (cardId: string, delta: -1 | 1) => edit((l, b) => editBoard(l, b, (x) => sections.moveWithin(x, cardId, delta)))
  const addSection = () => edit((l, b) => editBoard(l, b, sections.addSection))
  const renameSection = (id: string, name: string) => edit((l, b) => editBoard(l, b, (x) => sections.renameSection(x, id, name)))
  const removeSection = (id: string) => edit((l, b) => editBoard(l, b, (x) => sections.removeSection(x, id)))
  const moveSection = (id: string, delta: -1 | 1) => edit((l, b) => editBoard(l, b, (x) => sections.moveSection(x, id, delta)))
  const setColumns = (id: string, widths: readonly number[]) => edit((l, b) => editBoard(l, b, (x) => sections.setColumns(x, id, widths)))
  /** Takes a card off the open board. Returns what puts it back where it was (an Undo). */
  function remove(cardId: string): () => void {
    const boardId = board.value?.id
    const spots = layout.value ? spotsOf(layout.value, cardId).filter((s) => s.boardId === boardId) : []
    edit((l, b) => removeCard(l, b, cardId))
    return () => {
      if (layout.value) change(putBack(layout.value, spots))
    }
  }
  /** Takes a card off every board, as one saved edit (a deleted panel's card). Returns what puts it back where it was (an Undo of that delete). */
  function removeEverywhere(cardId: string): () => void {
    const spots = layout.value ? spotsOf(layout.value, cardId) : []
    if (layout.value) change(removeCardEverywhere(layout.value, cardId))
    return () => {
      if (layout.value) change(putBack(layout.value, spots))
    }
  }
  /** Takes several cards off every board in one saved edit (the cards of panels that are gone). */
  function removeAllEverywhere(cardIds: readonly string[]): void {
    if (!layout.value || cardIds.length === 0) return
    change(cardIds.reduce((l, id) => removeCardEverywhere(l, id), layout.value))
  }
  const add = (card: DashboardPlacement) => edit((l, b) => addCard(l, b, card))
  const pin = (cardId: string) => layout.value && change(pinToHome(layout.value, cardId))
  const pinned = (cardId: string): boolean => (layout.value ? isOnBoard(layout.value, HOME_BOARD_ID, cardId) : false)
  /** Arranges the open board in one choice of the edit bar (rows of columns); every card keeps its height and order, and the cards are dealt out evenly. */
  const arrangeBoard = (rows: readonly (readonly number[])[]) => edit((l, b) => arrangeLayout(l, b, rows))
  const setSpacing = (spacing: DashboardSpacing) => edit((l, b) => spacingOf(l, b, spacing))
  /** Puts the open board back to how it shipped. A board that did not ship has no shipped arrangement, so nothing changes. */
  const resetBoard = () => edit((l, b) => resetToShipped(l, b))

  // A board the stack ships that the saved layout lacks (a sub-tab added since it was saved) is added when it is opened: the owner asked for it by choosing it.
  function open(id: string): void {
    if (boards.value.some((b) => b.id === id)) activeId.value = id
    else {
      const shipped = templateOf(id)
      if (shipped?.source && sourceIsOn(shipped.source, enabledStacks.value)) addBoardFrom(shipped)
    }
  }
  function addBoardFrom(template?: DashboardBoardTemplate): void {
    if (!layout.value) return
    const out = addBoard(layout.value, template)
    if (out.id === null) return
    change(out.layout)
    activeId.value = out.id
  }
  function removeBoardById(id: string): void {
    if (!layout.value) return
    change(removeBoard(layout.value, id))
    if (activeId.value === id) activeId.value = HOME_BOARD_ID
  }
  const rename = (id: string, name: string) => layout.value && change(renameBoard(layout.value, id, name))

  /** Forgets the stored layout, so the shipped boards show again. */
  async function resetAll(): Promise<void> {
    try {
      await DashboardService.reset()
      await load()
      activeId.value = HOME_BOARD_ID
    } catch (err) {
      toast.error(errorMessage(err, LAYOUT_SAVE_FAILED))
    }
  }

  return { layout, boards, board, arrangement, offeredBoards, loading, error, arrange, arrangeBoard, activeId, load, open, resize, moveTo, moveWithin, addSection, renameSection, removeSection, moveSection, setColumns, remove, removeEverywhere, removeAllEverywhere, add, pin, pinned, setSpacing, resetBoard, addBoardFrom, removeBoardById, rename, resetAll }
}
