<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"
import DashboardCardFrame from "./DashboardCardFrame.vue"
import DashboardTabs from "./DashboardTabs.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import { cardWidthWord, EMPTY_BOARD_BODY, EMPTY_BOARD_TITLE, EMPTY_TAB, EMPTY_TAB_EDIT, GRID_WIDTH, HOME_BOARD_ID, MAX_BOARD_NAME, NARROW_TRACKS, PHONE_BOARD_BELOW_PX, SPACING_GAP, TAB_NAME_LABEL, TAB_OPTIONS_LABEL, WIDE_BOARD_FROM_PX } from "../../constants/dashboard"
import { dropSpot, keySpot, layoutCards, moveSection, moveToSection, placeCard, pxToRows, removeSection, renameSection, scaleCard, sectionName, sectionsOf, setNarrow, settleBoard, sizeCard } from "../../domain/dashboardGrid"
import { useCardDrag } from "../../composables/dashboard/useCardDrag"
import type { OverflowMenuItem } from "../../types/ui"
import type { CardRect, CardSpotOnGrid, DashboardBoard, DashboardCardDef, GridKey, GridMode, GridView } from "../../types/dashboard"

// The cards of one board on a grid of twelve (ADR-0169). Every card has its own column, width and height; domain/dashboardGrid says where each is drawn, and
// this component measures, draws and edits. A card that fits its content says how high that is (its frame measures it); the board's own width decides whether
// it is the grid of twelve, or two tracks on a tablet or a phone. The board's tabs each hold a grid of their own; All shows them one under the other.
// A card is edited with the board (Edit in the page head) or on its own (its pencil, until Done, Esc or a press outside it). Dragging its grip moves it and the
// others make room as it goes; dragging its corner sizes it; the arrow keys on either do the same. An edit is given to the dashboard as a function of the
// board, because the board stored may hold cards this one does not show (those of a stack that is off).
const props = defineProps<{ board: DashboardBoard; defs: ReadonlyMap<string, DashboardCardDef>; arrange: boolean; pinned: (cardId: string) => boolean; tab: string | null }>()
const emit = defineEmits<{
  (e: "edit", apply: (b: DashboardBoard) => DashboardBoard): void
  (e: "remove", cardId: string): void
  (e: "pin", cardId: string): void
  (e: "open-tab", id: string | null): void
  (e: "add-tab"): void
}>()

const root = ref<HTMLElement | null>(null)
const settled = computed(() => settleBoard(props.board))
// A card the screen cannot draw is skipped (the layout pruning already drops it; this is the grid's own guard).
const tabs = computed(() => sectionsOf(settled.value).map((s, i) => ({ id: s.section.id, name: sectionName(s.section, i), title: s.section.name, cards: s.cards.filter((c) => props.defs.has(c.id)) })))
const shown = computed(() => (props.tab ? tabs.value.filter((t) => t.id === props.tab) : tabs.value))
const several = computed(() => tabs.value.length > 1)
const tabList = computed(() => tabs.value.map((t) => ({ id: t.id, name: t.name, count: t.cards.length })))
const isEmpty = computed(() => tabs.value.every((t) => !t.cards.length))
const onHome = computed(() => props.board.id === HOME_BOARD_ID)
const titleOf = (id: string) => props.defs.get(id)?.title ?? ""

// ---- Measuring: the board's width gives the kind of grid, and each card's frame says how high its content is.
const width = ref(0)
const mode = computed<GridMode>(() => (width.value === 0 || width.value >= WIDE_BOARD_FROM_PX ? "wide" : width.value < PHONE_BOARD_BELOW_PX ? "phone" : "medium"))
const view = computed<GridView>(() => ({ mode: mode.value, gap: SPACING_GAP[props.board.spacing ?? "normal"] }))
const tracks = computed(() => (mode.value === "wide" ? GRID_WIDTH : NARROW_TRACKS))
const heights = ref<ReadonlyMap<string, number>>(new Map())
function setHeight(id: string, px: number) {
  if (heights.value.get(id) !== px) heights.value = new Map(heights.value).set(id, px)
}
let observer: ResizeObserver | undefined
watch(root, (el) => {
  observer?.disconnect()
  if (!el) return
  width.value = el.clientWidth
  if (typeof ResizeObserver === "undefined") return
  observer = new ResizeObserver(() => (width.value = el.clientWidth))
  observer.observe(el)
}, { flush: "post" })
onBeforeUnmount(() => observer?.disconnect())

// ---- Moving and sizing with the pointer. The board is laid out as it would be if the card were let go now, so the others make room as it goes.
interface Moving { id: string; from: DOMRect; grabX: number; grabY: number; left: number; top: number; section: string; spot: CardSpotOnGrid | null; overTab: string | null }
interface Sizing { id: string; x: number; y: number; from: DOMRect; cols?: number; h?: number }
const moving = ref<Moving | null>(null)
const sizing = ref<Sizing | null>(null)
const preview = computed<DashboardBoard>(() => {
  const m = moving.value
  const s = sizing.value
  if (m?.spot) return placeCard(settled.value, m.id, m.section, m.spot)
  return s?.cols ? sizeCard(settled.value, s.id, { cols: s.cols, h: s.h }) : settled.value
})
const layouts = computed(() => {
  const known = preview.value.cards.filter((c) => props.defs.has(c.id))
  return new Map(shown.value.map((t) => [t.id, layoutCards(known.filter((c) => c.section === t.id), heights.value, view.value)]))
})
const rectOf = (section: string, id: string): CardRect | undefined => layouts.value.get(section)?.rects.get(id)
// The place the dragged card would take, drawn in the tab it is over.
const landing = (section: string) => (moving.value?.spot && moving.value.section === section ? rectOf(section, moving.value.id) : undefined)
const boxStyle = (r: CardRect) => ({
  left: `calc(${r.x} * (100% + ${view.value.gap}px) / ${tracks.value})`,
  top: `${r.top}px`,
  width: `calc(${r.cols} * (100% + ${view.value.gap}px) / ${tracks.value} - ${view.value.gap}px)`,
  height: `${r.height}px`,
})
function cellStyle(section: string, id: string) {
  const m = moving.value
  if (m?.id === id) return { left: `${m.left}px`, top: `${m.top}px`, width: `${m.from.width}px`, height: `${m.from.height}px` }
  const rect = rectOf(section, id)
  return rect ? boxStyle(rect) : undefined
}
const cardOf = (id: string) => settled.value.cards.find((c) => c.id === id)
const placementOf = (id: string) => (sizing.value?.id === id ? preview.value.cards.find((c) => c.id === id) : undefined) ?? cardOf(id)!
const cardsOf = (section: string) => tabs.value.find((t) => t.id === section)?.cards ?? []
const sectionOf = (id: string) => cardOf(id)?.section ?? ""
const cellEl = (id: string) => root.value?.querySelector<HTMLElement>(`[data-card-id="${id}"]`) ?? null
const gridEl = (section: string) => root.value?.querySelector<HTMLElement>(`[data-grid="${section}"]`) ?? null
const inside = (r: DOMRect, x: number, y: number) => x >= r.left && x <= r.right && y >= r.top && y <= r.bottom

const move = useCardDrag({
  move(x, y) {
    const m = moving.value
    const card = m && cardOf(m.id)
    const home = m && gridEl(sectionOf(m.id))?.getBoundingClientRect()
    if (!m || !card || !home) return
    const next = { ...m, left: x - m.grabX - home.left, top: y - m.grabY - home.top }
    const over = [...(root.value?.querySelectorAll<HTMLElement>("[data-tab-id]") ?? [])].find((el) => inside(el.getBoundingClientRect(), x, y))?.dataset.tabId
    if (over) {
      moving.value = { ...next, overTab: over, spot: null }
      return
    }
    // The tab whose grid the pointer is over, or the nearest one above or below it.
    const grids = shown.value.map((t) => ({ id: t.id, box: gridEl(t.id)!.getBoundingClientRect() }))
    const away = (b: DOMRect) => Math.max(b.top - y, y - b.bottom, 0)
    const target = grids.reduce((a, b) => (away(b.box) < away(a.box) ? b : a))
    const { box } = target
    const at = view.value.mode === "wide"
      ? { x: (x - m.grabX - box.left) / ((box.width + view.value.gap) / GRID_WIDTH), y: y - m.grabY - box.top }
      : { x: (x - box.left) / box.width, y: y - box.top }
    moving.value = { ...next, overTab: null, section: target.id, spot: dropSpot(cardsOf(target.id), card, at, heights.value, view.value) }
  },
  drop() {
    const m = moving.value
    if (m?.overTab) toTab(m.id, m.overTab)
    else if (m?.spot) {
      const { id, section, spot } = m
      emit("edit", (b) => placeCard(b, id, section, spot))
      void saySettled(id)
    }
  },
  end: () => (moving.value = null),
})
function startMove(e: PointerEvent, id: string) {
  const from = cellEl(id)?.getBoundingClientRect()
  if (!from || !move.start(e, id)) return
  grabbed = { id, from, grabX: e.clientX - from.left, grabY: e.clientY - from.top }
}
// Set on the press; it becomes `moving` once the pointer has really moved, so a tap on the grip changes nothing.
let grabbed: Pick<Moving, "id" | "from" | "grabX" | "grabY"> | null = null
watch(move.dragging, (id) => {
  if (id && grabbed) moving.value = { ...grabbed, left: 0, top: 0, section: sectionOf(id), spot: null, overTab: null }
}, { flush: "sync" })

const size = useCardDrag({
  move(x, y) {
    const s = sizing.value
    const card = s && cardOf(s.id)
    const box = card && gridEl(card.section!)?.getBoundingClientRect()
    if (!s || !card || !box) return
    const { gap } = view.value
    const cols = Math.min(Math.max(Math.round((s.from.width + x - s.x + gap) / ((box.width + gap) / GRID_WIDTH)), 1), GRID_WIDTH - (card.x ?? 0))
    // A card that fits its content goes on doing so while only its width is dragged.
    const tall = pxToRows(s.from.height + y - s.y, gap)
    const h = card.h || Math.abs(y - s.y) > SIZE_SLACK_PX ? tall : undefined
    sizing.value = { ...s, cols, h }
  },
  drop() {
    const s = sizing.value
    if (s?.cols) resize(s.id, { cols: s.cols, h: s.h })
  },
  end: () => (sizing.value = null),
})
const SIZE_SLACK_PX = 28
function startSize(e: PointerEvent, id: string) {
  const from = cellEl(id)?.getBoundingClientRect()
  if (from && size.start(e, id)) pressed = { id, x: e.clientX, y: e.clientY, from }
}
let pressed: Sizing | null = null
watch(size.dragging, (id) => {
  if (id && pressed) sizing.value = pressed
}, { flush: "sync" })
const busy = computed(() => !!moving.value || !!sizing.value)

// ---- The same with keys and buttons
function resize(id: string, to: { cols?: number; h?: number | null }) {
  emit("edit", (b) => sizeCard(b, id, to))
  void saySize(id)
}
function sizeKey(id: string, key: GridKey) {
  const card = cardOf(id)
  const rect = rectOf(sectionOf(id), id)
  if (!card || !rect) return
  if (key === "left" || key === "right") resize(id, { cols: card.cols + (key === "right" ? 1 : -1) })
  else resize(id, { h: (card.h || pxToRows(rect.height, view.value.gap)) + (key === "down" ? 1 : -1) })
}
function scale(id: string, delta: -1 | 1) {
  emit("edit", (b) => scaleCard(b, id, delta))
  void saySize(id)
}
function moveKey(id: string, key: GridKey) {
  const section = sectionOf(id)
  const spot = keySpot(cardsOf(section), id, key, heights.value, view.value)
  if (!spot) return
  emit("edit", (b) => placeCard(b, id, section, spot))
  void saySettled(id).then(() => focusIn(id, "card-grip"))
}
function toTab(id: string, tab: string) {
  emit("edit", (b) => moveToSection(b, id, tab))
  void saySettled(id)
}

// ---- After any change: say it (a live region, for a screen reader), flash the card and keep it in view.
const announcement = ref("")
const flashing = ref<string | null>(null)
let flashTimer = 0
onBeforeUnmount(() => clearTimeout(flashTimer))
async function saySettled(id: string) {
  await nextTick()
  const at = tabs.value.find((t) => t.cards.some((c) => c.id === id))
  if (!at) return
  announcement.value = `${titleOf(id)} moved to ${several.value ? `${at.name}, ` : ""}position ${at.cards.findIndex((c) => c.id === id) + 1}`
  flashing.value = id
  clearTimeout(flashTimer)
  flashTimer = window.setTimeout(() => (flashing.value = null), 1200)
  cellEl(id)?.scrollIntoView?.({ block: "nearest", behavior: "smooth" })
}
async function saySize(id: string) {
  await nextTick()
  const card = cardOf(id)
  if (card) announcement.value = `${titleOf(id)}: ${cardWidthWord(card.cols)} wide${card.h ? `, ${card.h} rows high` : ""}`
}

// ---- Editing one card on its own (its pencil). Editing the board edits every card, so it ends this.
const solo = ref<string | null>(null)
const editing = (id: string) => props.arrange || solo.value === id
watch(() => props.arrange, (on) => {
  if (on) solo.value = null
})
async function focusIn(id: string, test: string) {
  await nextTick()
  cellEl(id)?.querySelector<HTMLElement>(`[data-test="${test}"]`)?.focus({ preventScroll: true })
}
function editOne(id: string) {
  solo.value = id
  void focusIn(id, "card-grip")
}
function doneOne() {
  if (busy.value) return // Escape during a drag gives up the drag only
  const id = solo.value
  solo.value = null
  if (id) void focusIn(id, "card-edit")
}
// A press outside the card edited on its own ends its edit. Its ⋯ menu is drawn on the page itself, so a press in a dialog is not outside.
function pressOutside(e: PointerEvent) {
  if (!solo.value || busy.value) return
  const target = e.target as Element | null
  if (target && !target.closest?.(`[data-card-id="${solo.value}"], [role="dialog"]`)) solo.value = null
}
onMounted(() => document.addEventListener("pointerdown", pressOutside, true))
onBeforeUnmount(() => document.removeEventListener("pointerdown", pressOutside, true))

// Removing a card unmounts it, and the browser would drop focus on the page: put it on the card that took its place (or the one before it).
async function removeCard(id: string) {
  const cells = [...(root.value?.querySelectorAll<HTMLElement>("[data-card-id]") ?? [])]
  const at = cells.findIndex((el) => el.dataset.cardId === id)
  const next = (cells[at + 1] ?? cells[at - 1])?.dataset.cardId
  if (solo.value === id) solo.value = null
  emit("remove", id)
  await nextTick()
  // The only card: the board itself takes focus, so it does not fall to the page.
  const target = next ? cellEl(next)?.querySelector<HTMLElement>('[data-test="card-grip"], [data-test="card-edit"]') : root.value
  ;(target ?? root.value)?.focus({ preventScroll: true })
}

// ---- The tabs
function tabItems(index: number): OverflowMenuItem[] {
  return [
    { id: "up", label: "Move tab earlier", disabled: index === 0, dataTest: "tab-earlier" },
    { id: "down", label: "Move tab later", disabled: index === tabs.value.length - 1, dataTest: "tab-later" },
    { id: "remove", label: "Remove tab, keep its cards", danger: true, separated: true, dataTest: "tab-remove" },
  ]
}
function tabAction(id: string, action: string) {
  if (action === "remove") {
    emit("edit", (b) => removeSection(b, id))
    if (props.tab === id) emit("open-tab", null)
  } else emit("edit", (b) => moveSection(b, id, action === "up" ? -1 : 1))
}
const indexOf = (id: string) => tabs.value.findIndex((t) => t.id === id)
const otherTabs = (section: string) => tabList.value.filter((t) => t.id !== section)
// The edit bar's Add tab: the new tab opens with its name ready to type.
async function addTab() {
  emit("add-tab")
  await nextTick()
  const names = root.value?.querySelectorAll<HTMLInputElement>('[data-test="tab-name"]')
  names?.[names.length - 1]?.focus()
}
defineExpose({ addTab })
</script>

<template>
  <EmptyState v-if="isEmpty && !several && !arrange" :title="EMPTY_BOARD_TITLE" :body="EMPTY_BOARD_BODY" />
  <div
    v-else ref="root" tabindex="-1" :class="['dash-board flex min-w-0 flex-col gap-4 outline-none', { 'dash-busy': busy, 'dash-animate': arrange || solo }]"
    :data-spacing="board.spacing ?? 'normal'" :data-mode="mode" data-test="dashboard-grid"
  >
    <p class="sr-only" role="status" aria-live="polite" data-test="move-announcement">{{ announcement }}</p>
    <DashboardTabs
      v-if="several" class="print:hidden" :board="board.name" :tabs="tabList" :active="tab" :over="moving?.overTab ?? null"
      @open="emit('open-tab', $event)"
    />
    <section v-for="t in shown" :key="t.id" class="flex min-w-0 flex-col gap-2" :data-section="t.id" :aria-label="several ? t.name : undefined">
      <div v-if="arrange && several" class="flex items-center gap-1" data-test="tab-controls">
        <input
          :value="t.title" :maxlength="MAX_BOARD_NAME" :placeholder="t.name" :aria-label="TAB_NAME_LABEL" class="dash-title min-h-11 min-w-0 flex-1 sm:min-h-8 md:max-w-72" data-test="tab-name"
          @change="emit('edit', (b) => renameSection(b, t.id, ($event.target as HTMLInputElement).value))"
        />
        <OverflowMenu :label="TAB_OPTIONS_LABEL(t.name)" :items="tabItems(indexOf(t.id))" data-test="tab-menu" align="left" @select="tabAction(t.id, $event)" />
      </div>
      <!-- One tab open: the strip already names it. -->
      <h2 v-else-if="several && !tab && t.cards.length" class="m-0 text-[length:var(--text-body)] font-medium text-secondary" data-test="section-title">{{ t.name }}</h2>
      <div :class="['dash-grid', { 'dash-grid--editing': arrange }]" :style="{ height: `${layouts.get(t.id)?.height ?? 0}px` }" :data-grid="t.id">
        <p v-if="!t.cards.length && (arrange || tab)" class="dash-empty" data-test="empty-tab">{{ arrange ? EMPTY_TAB_EDIT : EMPTY_TAB }}</p>
        <!-- The columns show only while a card is moved or sized. -->
        <div v-if="busy" class="dash-guides" :style="{ gap: `${view.gap}px`, gridTemplateColumns: `repeat(${tracks}, minmax(0, 1fr))` }" aria-hidden="true"><span v-for="n in tracks" :key="n" /></div>
        <div v-if="landing(t.id)" class="dash-landing" :style="boxStyle(landing(t.id)!)" aria-hidden="true" data-test="landing" />
        <div
          v-for="c in t.cards" :key="c.id" :data-card-id="c.id" :style="cellStyle(t.id, c.id)"
          :class="['dash-cell', { 'dash-cell--moving': moving?.id === c.id, 'dash-cell--sizing': sizing?.id === c.id, 'dash-cell--flash': flashing === c.id, 'dash-cell--editing': solo === c.id }]"
        >
          <DashboardCardFrame
            :def="defs.get(c.id)!" :placement="placementOf(c.id)" :editing="editing(c.id)" :solo="solo === c.id" :pinned="pinned(c.id)" :on-home="onHome"
            :mode="mode" :half="mode !== 'wide' && rectOf(t.id, c.id)?.cols === 1" :tabs="otherTabs(t.id)"
            @height="setHeight(c.id, $event)" @edit="editOne(c.id)" @done="doneOne"
            @grip="startMove($event, c.id)" @grip-key="moveKey(c.id, $event)" @corner="startSize($event, c.id)" @corner-key="sizeKey(c.id, $event)"
            @scale="scale(c.id, $event)" @fit="resize(c.id, { h: null })" @narrow="(w) => emit('edit', (b) => setNarrow(b, c.id, w))"
            @move-to="toTab(c.id, $event)" @pin="emit('pin', c.id)" @remove="removeCard(c.id)"
          />
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.dash-grid {
  position: relative;
  min-width: 0;
}
/* Room to drop a card on a tab that has none. */
.dash-grid--editing {
  min-height: 7rem;
}
.dash-cell {
  position: absolute;
  min-width: 0;
  /* Scrolled into view, a card stops below the sticky header (3 rem) with a little room. */
  scroll-margin: 4rem 0 1rem;
}
.dash-busy {
  cursor: grabbing;
  user-select: none;
  -webkit-user-select: none;
}
/* The card in the hand: it follows the pointer above the others, which make room for it. */
.dash-cell--moving {
  z-index: 20;
  opacity: 0.92;
  pointer-events: none;
  border-radius: var(--radius-md);
  outline: 1px solid rgb(var(--accent-brand));
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.3);
}
.dash-cell--sizing {
  z-index: 10;
  border-radius: var(--radius-md);
  outline: 1px solid rgb(var(--accent-brand));
}
/* The card edited on its own: a quiet dashed ring, so it is clear which card the header actions belong to. */
.dash-cell--editing {
  z-index: 5;
  border-radius: var(--radius-md);
  outline: 1px dashed rgb(var(--accent-brand) / 0.7);
  outline-offset: 3px;
}
.dash-landing {
  position: absolute;
  border: 1px dashed rgb(var(--accent-brand) / 0.7);
  border-radius: var(--radius-md);
  background: rgb(var(--accent-brand) / 0.08);
}
.dash-guides {
  position: absolute;
  inset: 0;
  display: grid;
  pointer-events: none;
}
.dash-guides span {
  border-radius: var(--radius-sm);
  background: rgb(var(--border-hairline) / 0.25);
}
.dash-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0;
  min-height: 7rem;
  padding: 1rem;
  border: 1px dashed rgb(var(--border-hairline));
  border-radius: var(--radius-md);
  text-align: center;
  color: rgb(var(--text-muted));
}
/* Cards glide to their new place while the board is edited; at rest a card that loads must not set the others sliding. */
@media (prefers-reduced-motion: no-preference) {
  .dash-animate .dash-cell:not(.dash-cell--moving, .dash-cell--sizing),
  .dash-landing {
    transition: left 160ms ease-out, top 160ms ease-out, width 160ms ease-out, height 160ms ease-out;
  }
  .dash-cell--flash {
    animation: dash-flash 1.1s ease-out;
  }
}
@keyframes dash-flash {
  0% {
    box-shadow: 0 0 0 3px rgb(var(--accent-brand));
  }
  100% {
    box-shadow: 0 0 0 3px rgb(var(--accent-brand) / 0);
  }
}
/* The tab's name: an inline title, a field only once it is hovered or focused. */
.dash-title {
  padding: 0 0.4rem;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  font-size: var(--text-body);
  font-weight: 500;
  color: rgb(var(--text-primary));
}
.dash-title::placeholder {
  color: rgb(var(--text-muted));
}
.dash-title:hover {
  border-color: rgb(var(--border-control));
}
.dash-title:focus-visible {
  outline: none;
  border-color: rgb(var(--accent-brand));
  box-shadow: 0 0 0 2px rgb(var(--accent-brand) / 0.35);
}
@media (max-width: 639px) {
  .dash-title {
    font-size: var(--text-input-phone);
  }
}
</style>
