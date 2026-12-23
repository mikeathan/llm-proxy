<script setup lang="ts">
import { ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import DashboardAddBoard from "./DashboardAddBoard.vue"
import { useDismissable } from "../../composables/ui/useDismissable"
import {
  ADD_CARD_LABEL, ADD_TAB_LABEL, ARRANGE_BOARD_LABEL, ARRANGE_CHOICE_LABEL, ARRANGE_SHIPPED, ARRANGEMENTS, EDITING_BOARD_LABEL, EDIT_HINT, EDIT_HINT_NARROW, SPACING_LABEL, SPACING_OPTIONS, TIDY_HINT, TIDY_LABEL, UNDO_LABEL,
} from "../../constants/dashboard"
import type { DashboardBoardTemplate, DashboardSpacing } from "../../types/dashboard"

// The bar shown while editing the dashboard (Edit in the page head), under the tabs: everything that changes the whole board waits here, so
// reading shows only the title, Edit and the tabs. Layout arranges the open tab (or every tab) at once, each choice drawn as the columns and rows it
// gives (As shipped puts a shipped board back as it came); each card keeps its height and its order, and the cards are dealt so the columns come out
// even. Tidy up only closes the gaps. Spacing sets the room between the cards, and Undo takes back the last change made since Edit was pressed.
// A phone shows a card half or full width whatever its columns, so the layout choices are left out below the tablet width (As shipped stays). The card list is the slot.
// What changes one card (move, height, pin, remove) is in that card's own header.
// `cards` false: the board is one page (ADR-0089), so the columns, spacing, Add card, Add tab and the shipped arrangement, which only place cards, are left out.
const props = withDefaults(
  defineProps<{ arrangement: string; shipped: boolean; spacing: DashboardSpacing; boardName: string; offered: DashboardBoardTemplate[]; atLimit: boolean; tabsFull?: boolean; canUndo?: boolean; cards?: boolean }>(),
  { cards: true, canUndo: false, tabsFull: false },
)
const emit = defineEmits<{
  (e: "arrange", rows: number[][]): void
  (e: "shipped"): void
  (e: "tidy"): void
  (e: "undo"): void
  (e: "spacing", value: DashboardSpacing): void
  (e: "add-tab"): void
  (e: "add-board", template?: DashboardBoardTemplate): void
  (e: "reset-all"): void
}>()
defineSlots<{ catalogue(props: { close: () => void }): unknown }>()

const spacingOptions = SPACING_OPTIONS.map((o) => ({ value: o.value, label: o.label }))
const setSpacing = (value: string) => {
  const found = SPACING_OPTIONS.find((o) => o.value === value)
  if (found) emit("spacing", found.value)
}
const open = ref(false)
const root = ref<HTMLElement | null>(null)
useDismissable(root, open)
const pressed = (id: string) => props.arrangement === id
const CHOICE = "inline-flex h-9 items-center justify-center gap-1 rounded-[var(--radius-sm)] border px-2 text-secondary hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:h-11"
</script>

<template>
  <div ref="root" class="relative flex flex-col gap-2 rounded-[var(--radius-md)] border border-dashed border-accent-brand p-2.5" data-test="dashboard-toolbar">
    <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <p class="m-0 font-mono text-[11px] font-medium uppercase tracking-[var(--tracking-micro)] text-accent-brand">{{ EDITING_BOARD_LABEL(boardName) }}</p>
      <p v-if="cards" class="m-0 text-[length:var(--text-micro)] text-muted" data-test="edit-hint"><span class="max-lg:hidden">{{ EDIT_HINT }}</span><span class="lg:hidden">{{ EDIT_HINT_NARROW }}</span></p>
    </div>
    <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
      <div v-if="cards" class="flex flex-wrap items-center gap-2" role="group" :aria-label="ARRANGE_BOARD_LABEL" data-test="arrange-choices">
        <span class="text-[length:var(--text-small)] text-secondary max-md:hidden">{{ ARRANGE_BOARD_LABEL }}</span>
        <button
          v-if="shipped" type="button" :class="[CHOICE, 'font-mono text-[length:var(--text-micro)]', pressed('shipped') ? 'border-accent-brand text-primary' : 'border-hairline']"
          :aria-pressed="pressed('shipped')" data-test="arrange-shipped" @click="emit('shipped')"
        >{{ ARRANGE_SHIPPED }}</button>
        <button
          v-for="c in ARRANGEMENTS" :key="c.id" type="button" :class="[CHOICE, 'max-md:hidden', pressed(c.id) ? 'border-accent-brand text-accent-brand' : 'border-hairline']"
          :aria-pressed="pressed(c.id)" :aria-label="ARRANGE_CHOICE_LABEL(c.label, c.rows)" :title="ARRANGE_CHOICE_LABEL(c.label, c.rows)" :data-test="`arrange-${c.id}`"
          @click="emit('arrange', c.rows.map((r) => [...r]))"
        >
          <!-- The choice drawn as what it gives: one bar per column, as wide as the column, and one line of bars per row. -->
          <span class="flex h-4 w-9 flex-col gap-[2px]" aria-hidden="true">
            <span v-for="(row, r) in c.rows" :key="r" class="flex min-h-0 flex-1 gap-[2px]"><span v-for="(w, i) in row" :key="i" class="rounded-[2px] bg-current opacity-80" :style="{ flex: w }" /></span>
          </span>
        </button>
        <BaseButton variant="ghost" size="sm" class-name="max-md:hidden" :title="TIDY_HINT" data-test="tidy" @click="emit('tidy')">{{ TIDY_LABEL }}</BaseButton>
      </div>
      <div v-if="cards" class="flex items-center gap-2 text-[length:var(--text-small)] text-secondary">
        <span aria-hidden="true">{{ SPACING_LABEL }}</span>
        <SegmentedControl :model-value="spacing" :options="spacingOptions" :label="SPACING_LABEL" variant="compact" data-test="spacing" @update:model-value="setSpacing" />
      </div>
      <span class="flex flex-wrap items-center gap-2 md:ml-auto">
        <BaseButton variant="ghost" size="sm" :disabled="!canUndo" data-test="undo" @click="emit('undo')">{{ UNDO_LABEL }}</BaseButton>
        <BaseButton v-if="cards" variant="secondary" size="sm" icon="plus" :aria-expanded="open" aria-controls="card-catalogue" data-test="add-card" @click="open = !open">{{ ADD_CARD_LABEL }}</BaseButton>
        <BaseButton v-if="cards" variant="secondary" size="sm" icon="plus" :disabled="tabsFull" data-test="add-tab" @click="emit('add-tab')">{{ ADD_TAB_LABEL }}</BaseButton>
        <DashboardAddBoard :offered="offered" :at-limit="atLimit" @add="emit('add-board', $event)" @reset-all="emit('reset-all')" />
      </span>
    </div>
    <slot v-if="cards && open" name="catalogue" :close="() => (open = false)" />
  </div>
</template>
