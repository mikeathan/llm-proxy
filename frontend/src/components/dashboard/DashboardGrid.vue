<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"
import DashboardCardFrame from "./DashboardCardFrame.vue"
import DashboardCardInspector from "./DashboardCardInspector.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import { ADD_SECTION_LABEL, COLUMN_CHOICES, CUSTOM_COLUMNS_LABEL, DROP_HERE_LABEL, EMPTY_BOARD_BODY, EMPTY_BOARD_TITLE, GRID_WIDTH, MAX_BOARD_NAME, MAX_SECTIONS, MIN_COLUMN_WIDTH, REMOVE_SECTION_LABEL, SECTION_FALLBACK_NAME } from "../../constants/dashboard"
import { choiceOf, destinationsOf, resizeDivider, sectionViews } from "../../domain/dashboardSections"
import type { ChoiceOption } from "../../types/ui"
import type { DashboardBoard, DashboardCardDef, DashboardCols, DashboardRows } from "../../types/dashboard"

// The cards of one board as sections of columns (ADR-0144, replacing the brick packing of ADR-0065). Sections stack; each is a grid of twelve whose columns
// are flex stacks of cards, so a short card leaves no hole under it and a tall one never stretches its neighbour. Below the tablet width every column
// stacks full width, one after another. While arranging, a card moves by dragging its grip (onto a card to go before it, onto a column to go to its end),
// by the "Move to" list, or by the arrows within its column; a divider between columns drags (snapping to the grid) or takes the arrow keys.
// The grid only places cards: it never reads their data.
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
}
function moveInspectedTo(section: string, column: number) {
  emit("move-to", inspecting.value!, section, column, null)
  showCard(inspecting.value!)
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
const dragging = ref<string | null>(null)
const overCard = ref<string | null>(null)
const overColumn = ref<string | null>(null)
const columnKey = (section: string, column: number) => `${section}|${column}`
function dragStart(cardId: string, e: DragEvent) {
  if (!(e.target instanceof HTMLElement) || !e.target.closest("[data-drag-grip]")) return
  dragging.value = cardId
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = "move"
    e.dataTransfer.setData("text/plain", cardId)
    if (e.currentTarget instanceof HTMLElement) e.dataTransfer.setDragImage(e.currentTarget, 16, 16)
  }
}
function dragEnd() {
  dragging.value = null
  overCard.value = null
  overColumn.value = null
}
function dropOn(section: string, column: number, before: string | null) {
  if (dragging.value !== null && dragging.value !== before) emit("move-to", dragging.value, section, column, before)
  dragEnd()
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

const choiceOptions = (widths: number[]): ChoiceOption[] => [...COLUMN_CHOICES.map((c) => ({ value: c.id, label: c.label })), ...(choiceOf(widths) ? [] : [{ value: "custom", label: CUSTOM_COLUMNS_LABEL }])]
function chooseColumns(section: string, id: string) {
  const choice = COLUMN_CHOICES.find((c) => c.id === id)
  if (choice) emit("set-columns", section, [...choice.widths])
}
async function moveSection(section: string, delta: -1 | 1) {
  emit("move-section", section, delta)
  await nextTick()
  const pick = (name: string) => root.value?.querySelector<HTMLButtonElement>(`[data-section="${section}"] [data-test="section-${name}"]`) ?? null
  const used = pick(delta < 0 ? "up" : "down")
  const target = used && !used.disabled ? used : pick(delta < 0 ? "down" : "up")
  target?.focus({ preventScroll: true })
}
const nameOf = (name: string, i: number) => name || SECTION_FALLBACK_NAME(i + 1)
function rename(section: string, e: Event) {
  const input = e.target as HTMLInputElement
  emit("rename-section", section, input.value)
}
</script>

<template>
  <EmptyState v-if="!shownCount && (!arrange || !board.sections?.length)" :title="EMPTY_BOARD_TITLE" :body="EMPTY_BOARD_BODY" />
  <div v-else ref="root" tabindex="-1" :class="['flex flex-col gap-4 outline-none', { 'pb-[58vh] md:pb-72': arrange && inspected }]" data-test="dashboard-grid">
    <section v-for="(v, si) in views" :key="v.section.id" class="flex flex-col gap-2" :data-section="v.section.id" :aria-label="nameOf(v.section.name, si)">
      <div v-if="arrange" class="flex flex-wrap items-center gap-2" data-test="section-controls">
        <input
          :value="v.section.name"
          :maxlength="MAX_BOARD_NAME"
          :placeholder="SECTION_FALLBACK_NAME(si + 1)"
          :aria-label="`Name of section ${si + 1}`"
          class="h-8 min-w-0 flex-1 rounded-[var(--radius-md)] border border-control bg-canvas px-2 font-mono text-[length:var(--text-small)] text-primary focus-visible:outline-none focus-visible:ring-2 sm:max-w-64"
          data-test="section-name"
          @change="rename(v.section.id, $event)"
        />
        <SelectInput class="max-md:hidden" :model-value="choiceOf(v.section.columns)?.id ?? 'custom'" :options="choiceOptions(v.section.columns)" :label="`Columns of ${nameOf(v.section.name, si)}`" data-test="section-columns" @update:model-value="chooseColumns(v.section.id, $event)" />
        <BaseButton variant="ghost" size="sm" icon="chevron-up" icon-only :label="`Move ${nameOf(v.section.name, si)} up`" :disabled="si === 0" data-test="section-up" @click="moveSection(v.section.id, -1)" />
        <BaseButton variant="ghost" size="sm" icon="chevron-down" icon-only :label="`Move ${nameOf(v.section.name, si)} down`" :disabled="si === views.length - 1" data-test="section-down" @click="moveSection(v.section.id, 1)" />
        <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="`${REMOVE_SECTION_LABEL}: ${nameOf(v.section.name, si)}`" :disabled="views.length < 2" data-test="section-remove" @click="emit('remove-section', v.section.id)" />
      </div>
      <h2 v-else-if="v.section.name" class="m-0 font-mono text-[length:var(--text-small)] font-medium uppercase tracking-[var(--tracking-micro)] text-secondary" data-test="section-title">{{ v.section.name }}</h2>
      <div class="dash-columns" :data-columns="v.columns.length">
        <div
          v-for="(col, ci) in v.columns"
          :key="ci"
          :class="['dash-column', { 'dash-column--over': overColumn === columnKey(v.section.id, ci) }]"
          :style="{ '--span': widthsOf(v.section.id, v.section.columns)[ci] }"
          :data-column="ci"
          :data-section-column="columnKey(v.section.id, ci)"
          @dragover.prevent="overColumn = columnKey(v.section.id, ci)"
          @dragleave.self="overColumn = null"
          @drop.prevent="dropOn(v.section.id, ci, null)"
        >
          <div
            v-for="c in col.cards"
            :key="c.placement.id"
            :data-card-id="c.placement.id"
            :class="['dash-cell', { 'dash-cell--tall': c.placement.rows > 1, 'dash-cell--over': overCard === c.placement.id && dragging !== null && dragging !== c.placement.id, 'opacity-40': dragging === c.placement.id }]"
            @dragstart="dragStart(c.placement.id, $event)"
            @dragend="dragEnd"
            @dragover.prevent.stop="overCard = c.placement.id; overColumn = null"
            @dragleave.self="overCard = null"
            @drop.prevent.stop="dropOn(v.section.id, ci, c.placement.id)"
          >
            <DashboardCardFrame
              :def="c.def!"
              :placement="c.placement"
              :arrange="arrange"
              :where="columnKey(v.section.id, ci)"
              :destinations="destinationOptions"
              :inspecting="inspecting === c.placement.id"
              @inspect="inspect(c.placement.id)"
            />
          </div>
          <!-- While arranging, every column (an empty one too) shows where a card can be dropped. -->
          <div v-if="arrange" :class="['dash-drop', { 'dash-drop--active': dragging !== null, 'dash-drop--empty': !col.cards.length }]" data-test="drop-zone" aria-hidden="true">{{ DROP_HERE_LABEL }}</div>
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
          />
        </div>
      </div>
    </section>
    <div v-if="arrange"><BaseButton variant="secondary" size="sm" icon="plus" :disabled="views.length >= MAX_SECTIONS" class-name="max-sm:!h-11" data-test="add-section" @click="emit('add-section')">{{ ADD_SECTION_LABEL }}</BaseButton></div>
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
/* The insertion line: the dragged card lands before the card it is over. */
.dash-cell--over::before {
  content: "";
  position: absolute;
  left: 0;
  right: 0;
  top: -0.6rem;
  height: 3px;
  border-radius: 2px;
  background: rgb(var(--accent-brand));
}
.dash-drop {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 2.5rem;
  flex: none;
  border: 1px dashed rgb(var(--border-hairline));
  border-radius: var(--radius-md);
  color: rgb(var(--text-muted));
  font-size: var(--text-micro);
}
/* A column with no card is one drop zone, tall enough to aim at. */
.dash-drop--empty {
  flex: 1 1 auto;
  min-height: 8rem;
}
/* A phone has no grip to drag by (Move to does it), so only an empty column keeps its box, as a placeholder. */
@media (max-width: 767px) {
  .dash-drop:not(.dash-drop--empty) {
    display: none;
  }
}
.dash-drop--active,
.dash-column--over .dash-drop {
  border-color: rgb(var(--accent-brand));
  color: rgb(var(--accent-brand));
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
  }
  .dash-divider:hover::after,
  .dash-divider:focus-visible::after {
    background: rgb(var(--accent-brand));
  }
}
</style>
