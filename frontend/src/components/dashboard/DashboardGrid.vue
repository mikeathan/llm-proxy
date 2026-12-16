<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"
import DashboardCardFrame from "./DashboardCardFrame.vue"
import DashboardCardInspector from "./DashboardCardInspector.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import { ADD_SECTION_LABEL, COLUMN_CHOICES, EMPTY_BOARD_BODY, EMPTY_BOARD_TITLE, EMPTY_COLUMN_LABEL, GRID_WIDTH, MAX_BOARD_NAME, MAX_SECTIONS, MIN_COLUMN_WIDTH, REMOVE_SECTION_LABEL, SECTION_FALLBACK_NAME } from "../../constants/dashboard"
import { choiceOf, destinationsOf, resizeDivider, sectionViews } from "../../domain/dashboardSections"
import { useCardDrag } from "../../composables/dashboard/useCardDrag"
import type { ChoiceOption, OverflowMenuItem } from "../../types/ui"
import type { DashboardBoard, DashboardCardDef, DashboardCols, DashboardRows, DropColumnRect, MovePickerSection } from "../../types/dashboard"

// The cards of one board as sections of columns (ADR-0144, replacing the brick packing of ADR-0065). Sections stack; each is a grid of twelve whose columns
// are flex stacks of cards, so a short card leaves no hole under it and a tall one never stretches its neighbour. Below the tablet width every column
// stacks full width, one after another. While arranging, a card moves by dragging its grip with a mouse or a finger (nothing is drawn at rest: while a card
// is dragged the column under it is tinted and one line shows where it will land), or from the inspector (the Move picker, earlier and later); a divider
// between columns drags (snapping to the grid) or takes the arrow keys. The grid only places cards: it never reads their data.
const root = ref<HTMLElement | null>(null)
const props = defineProps<{ board: DashboardBoard; defs: ReadonlyMap<string, DashboardCardDef>; arrange: boolean; pinned: (cardId: string) => boolean }>()
const emit = defineEmits<{
  (e: "resize", cardId: string, size: { cols?: DashboardCols; rows?: DashboardRows }): void
  (e: "move-to", cardId: string, section: string, column: number, before: string | null): void
  (e: "move-within", cardId: string, delta: -1 | 1): void
  (e: "remove", cardId: string): void
  (e: "pin", cardId: string): void
  (e: "add-section"): void
  (e: "rename-section", id: string, name: string): void
  (e: "remove-section", id: string): void
  (e: "move-section", id: string, delta: -1 | 1): void
  (e: "set-columns", id: string, widths: number[]): void
}>()

// A placement whose card the screen cannot draw is skipped (the layout pruning already drops it; this is the grid's own guard).
const views = computed(() =>
  sectionViews(props.board).map((v) => ({ ...v, columns: v.columns.map((c) => ({ ...c, cards: c.cards.map((x) => ({ ...x, def: props.defs.get(x.placement.id) })).filter((x) => x.def) })) })),
)
const shownCount = computed(() => views.value.reduce((n, v) => n + v.columns.reduce((m, c) => m + c.cards.length, 0), 0))
const destinations = computed(() => destinationsOf(props.board))
const destinationOptions = computed<ChoiceOption[]>(() => destinations.value.map((d) => ({ value: `${d.section}|${d.column}`, label: d.label })))
// The board drawn small, for the Move picker.
const pickerMap = computed<MovePickerSection[]>(() =>
  views.value.map((v) => ({ id: v.section.id, name: v.section.name, columns: v.columns.map((c) => ({ width: c.width, titles: c.cards.map((x) => x.def!.title) })) })),
)
const onHome = computed(() => props.board.id === "home")

// ---- Dragging a card. Only the grip on a card starts a drag, so the card's own buttons, selects and text keep working.
// The card whose settings are open in the inspector (kept here, outside the card, because a moved card is built again).
const inspecting = ref<string | null>(null)
// Where the board's left and right edges are in the window, so the dock on a wide screen sits under the board and not the sidebar. Read again when the board
// changes width (a collapsed sidebar, a resized window).
const inset = ref({ left: 0, right: 0 })
function measureInset() {
  const box = root.value?.getBoundingClientRect()
  if (box) inset.value = { left: Math.max(0, Math.round(box.left)), right: Math.max(0, Math.round(window.innerWidth - box.right)) }
}
let boardWidth: ResizeObserver | undefined
onMounted(() => {
  measureInset()
  if (typeof ResizeObserver !== "undefined" && root.value) {
    boardWidth = new ResizeObserver(measureInset)
    boardWidth.observe(root.value)
  }
})
onBeforeUnmount(() => boardWidth?.disconnect())
const inspected = computed(() => {
  for (const v of views.value) for (const [ci, col] of v.columns.entries()) for (const [i, c] of col.cards.entries()) if (c.placement.id === inspecting.value) return { c, where: columnKey(v.section.id, ci), first: i === 0, last: i === col.cards.length - 1 }
  return null
})
function inspect(cardId: string) {
  if (inspecting.value === cardId) return closeInspector()
  measureInset()
  inspecting.value = cardId
  showCard(cardId)
}
// The dock covers the lower part of the window: bring the card up into the part that is left (on opening, and after a move puts it somewhere else).
function showCard(cardId: string) {
  nextTick(() => root.value?.querySelector<HTMLElement>(`[data-card-id="${cardId}"]`)?.scrollIntoView?.({ block: "start", behavior: "smooth" }))
}
// Removing the card unmounts the dock, and the browser would drop focus on the page: put it on the Edit button of the card that took its place (or the one before it).
async function removeInspected() {
  const id = inspecting.value!
  const buttons = [...(root.value?.querySelectorAll<HTMLElement>("[data-card-id]") ?? [])]
  const at = buttons.findIndex((el) => el.dataset.cardId === id)
  const next = buttons[at + 1] ?? buttons[at - 1]
  emit("remove", id)
  await nextTick()
  // The only card: the board itself takes focus, so it does not fall to the page.
  const target = next?.querySelector<HTMLElement>('[data-test="card-inspect"]') ?? root.value
  target?.focus({ preventScroll: true })
}
function moveInspected(delta: -1 | 1) {
  emit("move-within", inspecting.value!, delta)
  showCard(inspecting.value!)
  void settled(inspecting.value!, false)
}
function moveInspectedTo(section: string, column: number) {
  emit("move-to", inspecting.value!, section, column, null)
  showCard(inspecting.value!)
  void settled(inspecting.value!, false)
}
async function closeInspector() {
  const id = inspecting.value
  inspecting.value = null
  await nextTick()
  if (id) root.value?.querySelector<HTMLElement>(`[data-card-id="${id}"] [data-test="card-inspect"]`)?.focus({ preventScroll: true })
}
// Leaving arrange mode, or removing the card, closes it.
watch(() => [props.arrange, inspected.value === null], ([arranging, gone]) => {
  if (!arranging || gone) inspecting.value = null
})
const columnKey = (section: string, column: number) => `${section}|${column}`
const splitKey = (key: string) => {
  const at = key.lastIndexOf("|")
  return { section: key.slice(0, at), column: Number(key.slice(at + 1)) }
}

// ---- Dragging a card by its grip (useCardDrag: a mouse or a finger). The grid measures the columns and the cards in them; where a card lands is domain/dropTarget.
function measureColumns(draggedId: string): DropColumnRect[] {
  return [...(root.value?.querySelectorAll<HTMLElement>("[data-section-column]") ?? [])].map((el) => {
    const box = el.getBoundingClientRect()
    return {
      ...splitKey(el.dataset.sectionColumn!),
      left: box.left,
      right: box.right,
      top: box.top,
      bottom: box.bottom,
      cards: [...el.querySelectorAll<HTMLElement>("[data-card-id]")]
        .filter((c) => c.dataset.cardId !== draggedId)
        .map((c) => ({ id: c.dataset.cardId!, top: c.getBoundingClientRect().top, bottom: c.getBoundingClientRect().bottom })),
    }
  })
}
function placeOf(cardId: string) {
  for (const v of views.value)
    for (const [ci, col] of v.columns.entries()) {
      const i = col.cards.findIndex((c) => c.placement.id === cardId)
      if (i >= 0) return { section: v.section.id, sectionName: v.section.name, sectionIndex: views.value.indexOf(v), column: ci, columns: v.columns.length, position: i + 1, next: col.cards[i + 1]?.placement.id ?? null }
  }
  return null
}
const drag = useCardDrag({
  measure: measureColumns,
  current: (id) => placeOf(id),
  drop: (id, t) => {
    emit("move-to", id, t.section, t.column, t.before)
    settled(id)
  },
})
const dragging = computed(() => drag.dragging.value)
// Where the one insertion line goes: before a card, after the last card of the column (the dragged card is not counted), or in an empty column.
const line = computed(() => {
  const t = drag.target.value
  const id = dragging.value?.id
  if (!t) return null
  const cards = views.value.find((v) => v.section.id === t.section)?.columns[t.column]?.cards.filter((c) => c.placement.id !== id) ?? []
  return { column: columnKey(t.section, t.column), before: t.before, after: t.before === null ? (cards[cards.length - 1]?.placement.id ?? null) : null, empty: !cards.length }
})

// ---- After any move: say where the card went (a live region, for a screen reader), flash it, and keep it in view.
const announcement = ref("")
const flashing = ref<string | null>(null)
let flashTimer = 0
onBeforeUnmount(() => clearTimeout(flashTimer))
async function settled(cardId: string, scroll = true) {
  await nextTick()
  const at = placeOf(cardId)
  const title = props.defs.get(cardId)?.title ?? ""
  if (at) announcement.value = `${title} moved to ${nameOf(at.sectionName, at.sectionIndex)}${at.columns > 1 ? `, column ${at.column + 1}` : ""}, position ${at.position}`
  flashing.value = cardId
  clearTimeout(flashTimer)
  flashTimer = window.setTimeout(() => (flashing.value = null), 1200)
  if (scroll) root.value?.querySelector<HTMLElement>(`[data-card-id="${cardId}"]`)?.scrollIntoView?.({ block: "nearest", behavior: "smooth" })
}

// ---- The divider between two columns. A drag shows the new widths as it goes and saves once, on release; the arrow keys step by one grid column.
const preview = ref<{ section: string; widths: number[] } | null>(null)
const widthsOf = (section: string, widths: number[]) => (preview.value?.section === section ? preview.value.widths : widths)
function dividerDown(section: string, widths: number[], index: number, e: PointerEvent) {
  const track = (e.currentTarget as HTMLElement).closest(".dash-columns")
  if (!track) return
  const handle = e.currentTarget as HTMLElement
  const unit = track.getBoundingClientRect().width / GRID_WIDTH
  if (!(unit > 0)) return
  const startX = e.clientX
  handle.setPointerCapture?.(e.pointerId)
  const next = (x: number) => resizeDivider(widths, index, Math.round((x - startX) / unit))
  const move = (m: PointerEvent) => (preview.value = { section, widths: next(m.clientX) })
  const up = (m: PointerEvent) => {
    handle.removeEventListener("pointermove", move)
    handle.removeEventListener("pointerup", up)
    handle.removeEventListener("pointercancel", cancel)
    const out = next(m.clientX)
    preview.value = null
    if (out.some((w, i) => w !== widths[i])) emit("set-columns", section, out)
  }
  const cancel = () => {
    handle.removeEventListener("pointermove", move)
    handle.removeEventListener("pointerup", up)
    handle.removeEventListener("pointercancel", cancel)
    preview.value = null
  }
  handle.addEventListener("pointermove", move)
  handle.addEventListener("pointerup", up)
  handle.addEventListener("pointercancel", cancel)
}
function dividerKey(section: string, widths: number[], index: number, e: KeyboardEvent) {
  const delta = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0
  if (!delta) return
  e.preventDefault()
  const out = resizeDivider(widths, index, delta)
  if (out.some((w, i) => w !== widths[i])) emit("set-columns", section, out)
}
const after = (widths: number[], index: number) => widths.slice(0, index + 1).reduce((a, b) => a + b, 0)

// One ⋯ menu per section: the column layouts (the current one ticked), then order and removal.
function sectionItems(widths: number[], index: number): OverflowMenuItem[] {
  const current = choiceOf(widths)?.id
  return [
    ...COLUMN_CHOICES.map((c) => ({ id: `columns:${c.id}`, label: `${c.id === current ? "✓ " : ""}${c.label} (${c.widths.join(" / ")})`, dataTest: `section-columns-${c.id}` })),
    { id: "up", label: "Move section up", disabled: index === 0, separated: true, dataTest: "section-up" },
    { id: "down", label: "Move section down", disabled: index === views.value.length - 1, dataTest: "section-down" },
    { id: "remove", label: REMOVE_SECTION_LABEL, disabled: views.value.length < 2, danger: true, separated: true, dataTest: "section-remove" },
  ]
}
function sectionAction(section: string, id: string) {
  if (id.startsWith("columns:")) {
    const choice = COLUMN_CHOICES.find((c) => c.id === id.slice("columns:".length))
    if (choice) emit("set-columns", section, [...choice.widths])
  } else if (id === "up") void moveSection(section, -1)
  else if (id === "down") void moveSection(section, 1)
  else if (id === "remove") emit("remove-section", section)
}
async function moveSection(section: string, delta: -1 | 1) {
  emit("move-section", section, delta)
  await nextTick()
  root.value?.querySelector<HTMLElement>(`[data-section="${section}"] [data-test="section-menu"]`)?.focus({ preventScroll: true })
}
const nameOf = (name: string, i: number) => name || SECTION_FALLBACK_NAME(i + 1)
function rename(section: string, e: Event) {
  const input = e.target as HTMLInputElement
  emit("rename-section", section, input.value)
}
</script>

<template>
  <EmptyState v-if="!shownCount && (!arrange || !board.sections?.length)" :title="EMPTY_BOARD_TITLE" :body="EMPTY_BOARD_BODY" />
  <div v-else ref="root" tabindex="-1" :class="['flex flex-col gap-4 outline-none', { 'pb-[58vh] md:pb-72': arrange && inspected, 'dash-dragging': dragging }]" data-test="dashboard-grid">
    <p class="sr-only" role="status" aria-live="polite" data-test="move-announcement">{{ announcement }}</p>
    <section v-for="(v, si) in views" :key="v.section.id" class="flex flex-col gap-2" :data-section="v.section.id" :aria-label="nameOf(v.section.name, si)">
      <div v-if="arrange" class="flex items-center gap-1" data-test="section-controls">
        <input
          :value="v.section.name"
          :maxlength="MAX_BOARD_NAME"
          :placeholder="SECTION_FALLBACK_NAME(si + 1)"
          :aria-label="`Name of section ${si + 1}`"
          class="dash-title min-h-11 min-w-0 flex-1 md:min-h-8 md:max-w-72"
          data-test="section-name"
          @change="rename(v.section.id, $event)"
        />
        <OverflowMenu :label="`Section options: ${nameOf(v.section.name, si)}`" :items="sectionItems(v.section.columns, si)" width="sm:w-[300px]" data-test="section-menu" align="left" @select="sectionAction(v.section.id, $event)" />
      </div>
      <h2 v-else-if="v.section.name" class="m-0 font-mono text-[length:var(--text-small)] font-medium uppercase tracking-[var(--tracking-micro)] text-secondary" data-test="section-title">{{ v.section.name }}</h2>
      <div class="dash-columns" :data-columns="v.columns.length">
        <div
          v-for="(col, ci) in v.columns"
          :key="ci"
          :class="['dash-column', { 'dash-column--target': dragging && line?.column === columnKey(v.section.id, ci) }]"
          :style="{ '--span': widthsOf(v.section.id, v.section.columns)[ci] }"
          :data-column="ci"
          :data-section-column="columnKey(v.section.id, ci)"
        >
          <div
            v-for="c in col.cards"
            :key="c.placement.id"
            :data-card-id="c.placement.id"
            :class="[
              'dash-cell',
              {
                'dash-cell--tall': c.placement.rows > 1,
                'dash-cell--line-before': line?.before === c.placement.id && dragging?.id !== c.placement.id,
                'dash-cell--line-after': line?.after === c.placement.id && dragging?.id !== c.placement.id,
                'dash-cell--flash': flashing === c.placement.id,
                'opacity-40': dragging?.id === c.placement.id,
              },
            ]"
          >
            <DashboardCardFrame
              :def="c.def!"
              :placement="c.placement"
              :arrange="arrange"
              :where="columnKey(v.section.id, ci)"
              :destinations="destinationOptions"
              :inspecting="inspecting === c.placement.id"
              @inspect="inspect(c.placement.id)"
              @grip="drag.start($event, c.placement.id, c.def!.title)"
            />
          </div>
          <!-- Nothing is drawn at rest for a column that has cards. An empty one says so, and is the place the line shows while a card is dragged to it. -->
          <div v-if="arrange && !col.cards.length" :class="['dash-empty', { 'dash-empty--target': dragging && line?.column === columnKey(v.section.id, ci) }]" data-test="empty-column">{{ EMPTY_COLUMN_LABEL }}</div>
          <div
            v-if="arrange && ci < v.columns.length - 1"
            class="dash-divider"
            role="separator"
            aria-orientation="vertical"
            tabindex="0"
            :aria-label="`Width of ${nameOf(v.section.name, si)} column ${ci + 1}`"
            :aria-valuenow="after(widthsOf(v.section.id, v.section.columns), ci)"
            :aria-valuemin="after(widthsOf(v.section.id, v.section.columns), ci - 1) + MIN_COLUMN_WIDTH"
            :aria-valuemax="after(widthsOf(v.section.id, v.section.columns), ci + 1) - MIN_COLUMN_WIDTH"
            :style="{ '--k': after(widthsOf(v.section.id, v.section.columns), ci) }"
            data-test="column-divider"
            @pointerdown.prevent="dividerDown(v.section.id, v.section.columns, ci, $event)"
            @keydown="dividerKey(v.section.id, v.section.columns, ci, $event)"
          ><span v-if="preview?.section === v.section.id" class="dash-readout" data-test="divider-readout">{{ preview.widths.join(' | ') }}</span></div>
        </div>
      </div>
    </section>
    <button v-if="arrange" type="button" class="dash-add" :disabled="views.length >= MAX_SECTIONS" data-test="add-section" @click="emit('add-section')">+ {{ ADD_SECTION_LABEL }}</button>
    <div v-if="dragging" class="dash-ghost" :style="{ left: `${dragging.x}px`, top: `${dragging.y}px` }" aria-hidden="true" data-test="drag-chip">⠿ {{ dragging.title }}</div>
    <DashboardCardInspector
      v-if="arrange && inspected"
      :key="inspected.c.placement.id"
      :def="inspected.c.def!"
      :placement="inspected.c.placement"
      :inset="inset"
      :first="inspected.first"
      :last="inspected.last"
      :where="inspected.where"
      :destinations="destinationOptions"
      :map="pickerMap"
      :pinned="pinned(inspected.c.placement.id)"
      :on-home="onHome"
      @resize="(size) => emit('resize', inspected!.c.placement.id, size)"
      @move="moveInspected"
      @move-to="moveInspectedTo"
      @remove="removeInspected"
      @pin="emit('pin', inspected!.c.placement.id)"
      @close="closeInspector"
    />
  </div>
</template>

<style scoped>
.dash-columns {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  position: relative;
}
.dash-column {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  min-width: 0;
}
@media (min-width: 768px) {
  .dash-columns {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    align-items: start;
  }
  .dash-column {
    grid-column: span var(--span);
    /* A column is as tall as the section, so a drop anywhere in it lands in it. */
    align-self: stretch;
  }
}
/* Two rows tall is a minimum height, on every screen: a short card gets room to spare, a long card (the radar) keeps all of its content with no
   scroll of its own. A phone stacks the cards, so there it is most of the screen. */
.dash-cell--tall {
  min-height: min(max(28rem, 60svh), 40rem);
}
.dash-cell {
  /* Scrolled into view, a card stops below the sticky header (3 rem) with a little room. */
  scroll-margin-top: 4rem;
  display: grid;
  min-width: 0;
  position: relative;
}
/* While a card is dragged: the column under it is tinted, and one line shows exactly where it will land (before a card, or after the last one). */
.dash-column--target {
  background: rgb(var(--accent-brand) / 0.07);
  border-radius: var(--radius-md);
  outline: 1px dashed rgb(var(--accent-brand) / 0.55);
  outline-offset: 4px;
}
.dash-cell--line-before::before,
.dash-cell--line-after::after {
  content: "";
  position: absolute;
  left: 0;
  right: 0;
  height: 3px;
  border-radius: 2px;
  background: rgb(var(--accent-brand));
  z-index: 5;
  pointer-events: none;
}
.dash-cell--line-before::before {
  top: -0.6rem;
}
.dash-cell--line-after::after {
  bottom: -0.6rem;
}
/* A column with no card: a faint label that only lights up while a card is dragged to it. */
.dash-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 5rem;
  flex: 1 1 auto;
  border-radius: var(--radius-md);
  color: rgb(var(--text-muted));
  font-size: var(--text-micro);
  opacity: 0.6;
}
.dash-empty--target {
  opacity: 1;
  color: rgb(var(--accent-brand));
}
/* The chip that follows the pointer: the card's title only, so the columns stay in view. */
.dash-ghost {
  position: fixed;
  z-index: 70;
  max-width: 16rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transform: translate(14px, 14px);
  padding: 0.4rem 0.7rem;
  border-radius: var(--radius-md);
  border: 1px solid rgb(var(--accent-brand));
  background: rgb(var(--surface-raised));
  box-shadow: 0 6px 18px rgb(0 0 0 / 0.25);
  font-family: var(--font-mono);
  font-size: var(--text-small);
  color: rgb(var(--text-primary));
  pointer-events: none;
}
.dash-dragging {
  cursor: grabbing;
  user-select: none;
  -webkit-user-select: none;
}
@media (prefers-reduced-motion: no-preference) {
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
/* The section's name: an inline title, a field only once it is hovered or focused. */
.dash-title {
  padding: 0 0.4rem;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  font-family: var(--font-mono);
  font-size: var(--text-small);
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: var(--tracking-micro);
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
.dash-add {
  min-height: 2.75rem;
  border: 1px dashed rgb(var(--border-hairline));
  border-radius: var(--radius-md);
  background: transparent;
  font-family: var(--font-mono);
  font-size: var(--text-small);
  color: rgb(var(--text-muted));
  cursor: pointer;
}
.dash-add:hover:enabled,
.dash-add:focus-visible {
  border-color: rgb(var(--accent-brand));
  color: rgb(var(--accent-brand));
  outline: none;
}
.dash-add:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.dash-divider {
  display: none;
}
@media (min-width: 768px) {
  /* Centred on the gap after grid column --k of twelve: k columns and (k - 1) gaps, plus half a gap. */
  .dash-divider {
    display: block;
    position: absolute;
    top: 0;
    bottom: 0;
    left: calc(var(--k) * ((100% - 11rem) / 12) + (var(--k) - 0.5) * 1rem);
    width: 1rem;
    transform: translateX(-50%);
    cursor: col-resize;
    touch-action: none;
  }
  .dash-divider::after {
    content: "";
    position: absolute;
    left: 50%;
    top: 0;
    bottom: 0;
    width: 2px;
    transform: translateX(-50%);
    background: rgb(var(--border-hairline));
    border-radius: 1px;
    opacity: 0.6;
    transition: width 120ms, opacity 120ms;
  }
  .dash-divider:hover::after,
  .dash-divider:focus-visible::after,
  .dash-divider:active::after {
    width: 4px;
    opacity: 1;
    background: rgb(var(--accent-brand));
  }
  .dash-divider:focus-visible {
    outline: none;
  }
  .dash-readout {
    position: absolute;
    top: 0.25rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: 5;
    padding: 0.1rem 0.5rem;
    border-radius: var(--radius-sm);
    background: rgb(var(--accent-brand));
    color: rgb(var(--surface-raised));
    font-family: var(--font-mono);
    font-size: var(--text-micro);
    white-space: nowrap;
    pointer-events: none;
  }
}
</style>
