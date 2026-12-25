import { computed, ref, toRaw, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { useToast } from '../useToast'
import { usePersistedState } from '../ui/usePersistedState'
import { addBoard, addCard, introduce, visibleLayout, arrangementOf, editBoard, resetToShipped, setSpacing as spacingOf, settleLayout, boardsToOffer, isOnBoard, pinToHome, reconcile, removeBoard, removeCard, putBack, removeCardEverywhere, renameBoard, spotsOf, shippedLayout, sourceIsOn, templateOf } from '../../domain/dashboard'
import * as grid from '../../domain/dashboardGrid'
import { HOME_BOARD_ID, LAYOUT_LOAD_FAILED, LAYOUT_SAVE_FAILED, MAX_SECTIONS } from '../../constants/dashboard'
import { errorMessage } from '../../utils/errors'
import type { DashboardBoard, DashboardBoardTemplate, DashboardCardDef, DashboardLayout, DashboardPlacement, DashboardSpacing } from '../../types/dashboard'

const STORAGE_VERSION = 1
const MAX_UNDO = 30
const readTabs = (d: unknown): Record<string, string> | null =>
  d && typeof d === 'object' && !Array.isArray(d) ? Object.fromEntries(Object.entries(d).filter((e): e is [string, string] => typeof e[1] === 'string')) : null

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
  let introduced: string[] = []
  let queue: Promise<void> = Promise.resolve()

  // A stack that is off has no board and no cards on the screen; its saved boards are kept for when it is back on.
  const boards = computed<DashboardBoard[]>(() => (layout.value ? visibleLayout(layout.value, toValue(defs), enabledStacks.value).boards : []))
  // A board removed in another browser must not leave this one on a page that does not exist: it falls back to Home.
  const board = computed<DashboardBoard | null>(() => boards.value.find((b) => b.id === activeId.value) ?? boards.value.find((b) => b.id === HOME_BOARD_ID) ?? null)
  const offeredBoards = computed<DashboardBoardTemplate[]>(() => boardsToOffer({ boards: boards.value }, enabledStacks.value))

  // The tab open on each board, remembered in this browser; none (or one that is gone) shows every tab, one under the other.
  const openTabs = usePersistedState<Record<string, string>>('dashboard-tabs', { version: STORAGE_VERSION, parse: readTabs, fallback: {} })
  // The tabs are those of the board as a grid: one saved before it had untitled sections, which are no tabs of their own.
  const settled = computed<DashboardBoard | null>(() => board.value && grid.settleBoard(board.value))
  const tabsFull = computed(() => (settled.value?.sections?.length ?? 0) >= MAX_SECTIONS)
  const tab = computed<string | null>(() => {
    const id = settled.value && openTabs.value[settled.value.id]
    return id && settled.value?.sections?.some((s) => s.id === id) ? id : null
  })
  function openTab(id: string | null): void {
    if (!board.value) return
    const { [board.value.id]: _was, ...rest } = openTabs.value
    openTabs.value = id ? { ...rest, [board.value.id]: id } : rest
  }

  /** How the open tab (or the whole board) is arranged: as shipped, one of the choices, or custom. Read from the stored board, because the board on
   * screen leaves out the cards of a stack that is off, and would never match the shipped one. */
  const arrangement = computed(() => {
    const stored = layout.value?.boards.find((b) => b.id === board.value?.id)
    return stored ? arrangementOf(stored, tab.value) : 'custom'
  })

  async function load(): Promise<void> {
    loading.value = true
    try {
      const stored = await DashboardService.layout()
      const given = introduce(reconcile({ boards: stored.boards ?? [] }, knownCards), stored.introduced ?? [])
      const shown = given.layout
      introduced = given.introduced
      layout.value = shown
      confirmed = shown
      past.value = []
      error.value = ''
    } catch (err) {
      error.value = errorMessage(err, LAYOUT_LOAD_FAILED)
      layout.value ??= reconcile(shippedLayout(), knownCards)
      confirmed ??= layout.value
    } finally {
      loading.value = false
    }
  }

  // What the layout was before each edit made while editing, so a slip is one press to take back. Leaving Edit, or reading the layout again, forgets it.
  const past = ref<DashboardLayout[]>([])
  const canUndo = computed(() => past.value.length > 0)
  watch(arrange, () => (past.value = []))
  function undo(): void {
    const last = past.value[past.value.length - 1]
    if (!last) return
    past.value = past.value.slice(0, -1)
    change(last, false)
  }

  function change(edited: DashboardLayout, remember = true): void {
    if (!layout.value || toRaw(edited) === toRaw(layout.value)) return
    if (remember && arrange.value) past.value = [...past.value, toRaw(layout.value)].slice(-MAX_UNDO)
    // A card added, pinned or put back arrives without a place: every board with sections is settled before it shows or is saved.
    const next = settleLayout(edited)
    layout.value = next
    queue = queue.then(async () => {
      try {
        await DashboardService.save({ ...next, introduced })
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

  /** Applies one edit of the grid (domain/dashboardGrid) to the open board as it is stored, so the cards of a stack that is off are kept. */
  const editOpen = (apply: (b: DashboardBoard) => DashboardBoard) => edit((l, b) => editBoard(l, b, apply))
  /** Adds a tab and opens it. */
  function addTab(): void {
    const stored = layout.value?.boards.find((b) => b.id === board.value?.id)
    if (!stored) return
    const id = grid.freshSectionId(stored)
    editOpen(grid.addSection)
    if (board.value?.sections?.some((s) => s.id === id)) openTab(id)
  }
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
  const add = (card: DashboardPlacement) => edit((l, b) => addCard(l, b, card, tab.value ?? undefined))
  const pin = (cardId: string) => layout.value && change(pinToHome(layout.value, cardId))
  const pinned = (cardId: string): boolean => (layout.value ? isOnBoard(layout.value, HOME_BOARD_ID, cardId) : false)
  /** Arranges the open tab (or every tab) in one choice of the edit bar; every card keeps its height and order. */
  const arrangeBoard = (rows: readonly (readonly number[])[]) => editOpen((b) => grid.arrangeBoard(b, rows, tab.value))
  /** Closes the gaps between the cards of the open tab (or every tab), keeping their sizes. */
  const tidy = () => editOpen((b) => grid.tidyBoard(b, tab.value))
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

  /** Opens the tab a card is on, when another tab is open. */
  function showCard(cardId: string): void {
    const at = settled.value?.cards.find((c) => c.id === cardId)?.section
    if (tab.value && at && at !== tab.value) openTab(at)
  }

  return { layout, boards, board, arrangement, offeredBoards, loading, error, arrange, arrangeBoard, tidy, activeId, tab, openTab, addTab, tabsFull, showCard, load, open, editOpen, undo, canUndo, remove, removeEverywhere, removeAllEverywhere, add, pin, pinned, setSpacing, resetBoard, addBoardFrom, removeBoardById, rename, resetAll }
}
