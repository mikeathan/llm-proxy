<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import DashboardMovePicker from "./DashboardMovePicker.vue"
import { isPanelCard } from "../../domain/panels"
import { PIECE_REMOVE_NOTE } from "../../constants/panels"
import { PINNED_LABEL, PIN_LABEL, REMOVE_CARD_LABEL, ROWS_OPTIONS } from "../../constants/dashboard"
import type { ChoiceOption } from "../../types/ui"
import type { DashboardCardDef, DashboardPlacement, DashboardRows, MovePickerSection } from "../../types/dashboard"

// The settings of one card while the board is arranged: a panel outside the card, so the card (a long table, a forecast) stays in view and keeps
// its width while it is changed. It is a dock along the bottom of the window. The grid keeps which card it is for, so a card that moves (and is built again) does not close it.
const props = defineProps<{ def: DashboardCardDef; placement: DashboardPlacement; first: boolean; last: boolean; inset: { left: number; right: number }; where: string; destinations: ChoiceOption[]; map: MovePickerSection[]; pinned: boolean; onHome: boolean }>()
const emit = defineEmits<{
  (e: "resize", size: { rows: DashboardRows }): void
  (e: "move", delta: -1 | 1): void
  (e: "move-to", section: string, column: number): void
  (e: "remove"): void
  (e: "pin"): void
  (e: "close"): void
}>()

const rowOptions = ROWS_OPTIONS.map((r) => ({ value: String(r.rows), label: r.label }))
const control = computed(() => props.def.control())
const root = ref<HTMLElement | null>(null)
const title = ref<HTMLElement | null>(null)
onMounted(() => title.value?.focus({ preventScroll: true }))

// A move re-orders the cards: keep the key on the button that was used (or on the other one at the end of the column), so "later" can be pressed again.
async function move(delta: -1 | 1) {
  emit("move", delta)
  await nextTick()
  const pick = (name: string) => root.value?.querySelector<HTMLButtonElement>(`[data-move="${name}"]`) ?? null
  const used = pick(delta < 0 ? "earlier" : "later")
  ;(used && !used.disabled ? used : pick(delta < 0 ? "later" : "earlier"))?.focus({ preventScroll: true })
}
// The picker is a dialog over the dock: a pick moves the card and closes it, and focus goes back to the button that opened it (the moved card is built again,
// but this dock is kept, so the button is still here).
const picking = ref(false)
const opener = ref<HTMLButtonElement | null>(null)
const placeLabel = computed(() => props.destinations.find((d) => d.value === props.where)?.label ?? "")
async function closePicker() {
  picking.value = false
  await nextTick()
  opener.value?.focus({ preventScroll: true })
}
function pick(section: string, column: number) {
  emit("move-to", section, column)
  void closePicker()
}
const heading = "m-0 px-3 pb-1 pt-2 font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted"
const group = "border-t border-hairline md:border-t-0"
const row = "flex min-h-11 items-center justify-between gap-2 px-3"
</script>

<template>
  <div ref="root" role="dialog" :aria-label="`Settings for ${def.title}`" data-test="card-inspector" class="card-inspector" :style="{ '--dock-left': `${inset.left}px`, '--dock-right': `${inset.right}px` }" @keydown.esc.stop="emit('close')">
    <div class="flex min-h-11 items-center justify-between gap-2 px-3">
      <h3 ref="title" tabindex="-1" class="m-0 truncate font-mono text-[length:var(--text-small)] font-medium text-primary focus-visible:outline-none">{{ def.title }} · settings</h3>
      <BaseButton variant="secondary" size="sm" data-test="inspector-done" @click="emit('close')">Done</BaseButton>
    </div>
    <div class="card-inspector__groups">
      <section :class="group">
        <p :class="heading">Size</p>
        <div :class="row">
          <span>Height</span>
          <SegmentedControl :model-value="String(placement.rows)" :options="rowOptions" :label="`Height of ${def.title}`" variant="compact" @update:model-value="emit('resize', { rows: Number($event) as DashboardRows })" />
        </div>
      </section>
      <section :class="group">
        <p :class="heading">Place</p>
        <div :class="row">
          <span>Move earlier or later</span>
          <span class="flex items-center gap-1">
            <BaseButton data-move="earlier" variant="ghost" size="sm" icon="chevron-left" icon-only :label="`Move ${def.title} earlier`" :disabled="first" @click="move(-1)" />
            <BaseButton data-move="later" variant="ghost" size="sm" icon="chevron-right" icon-only :label="`Move ${def.title} later`" :disabled="last" @click="move(1)" />
          </span>
        </div>
        <div v-if="destinations.length > 1" :class="row">
          <span>Move to</span>
          <button ref="opener" type="button" class="inline-flex min-h-11 min-w-0 items-center gap-2 rounded-[var(--radius-md)] border border-control px-3 font-mono text-[length:var(--text-small)] text-primary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2" aria-haspopup="dialog" :aria-label="`Move ${def.title} to another column or section. Now in ${placeLabel}`" data-test="card-move-to" @click="picking = true">
            <span class="truncate">{{ placeLabel }}</span><span aria-hidden="true">▾</span>
          </button>
          <DashboardMovePicker v-if="picking" :title="def.title" :sections="map" :where="where" @pick="pick" @close="closePicker" />
        </div>
      </section>
      <section :class="group">
        <p :class="heading">Board</p>
        <div v-if="!onHome" :class="row">
          <span>Pin to Home</span>
          <BaseButton variant="ghost" size="sm" :disabled="pinned" data-test="card-pin" @click="emit('pin')">{{ pinned ? PINNED_LABEL : PIN_LABEL }}</BaseButton>
        </div>
        <div :class="row">
          <span>Settings and source</span>
          <RouterLink :to="control" :aria-label="`Open ${def.title}: control and settings`" class="inline-flex min-h-11 items-center px-2 font-mono text-muted hover:text-primary focus-visible:outline-none focus-visible:ring-2">Open ↗</RouterLink>
        </div>
      </section>
      <section :class="group">
        <p :class="[heading, '!text-state-error']">Danger</p>
        <div :class="row">
          <span>Remove this card from the board<template v-if="isPanelCard(def.id)"><br><small class="text-muted" data-test="piece-remove-note">{{ PIECE_REMOVE_NOTE }}</small></template></span>
          <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="`${REMOVE_CARD_LABEL}: ${def.title}`" data-test="card-remove" @click="emit('remove')" />
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
/* A dock along the bottom of the window, on a phone and a wide screen alike: the card being changed (a long table, a forecast, a card of any width) stays in
   view above it, and the board keeps its width, so no card swaps to another version while it is edited. The grid leaves room under the board for it. */
.card-inspector {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 40;
  max-height: 58vh;
  overflow-y: auto;
  padding-bottom: env(safe-area-inset-bottom);
  background: rgb(var(--surface-raised));
  border-top: 1px solid rgb(var(--border-control));
  border-radius: 16px 16px 0 0;
  box-shadow: 0 -8px 28px rgb(0 0 0 / 0.28);
  font-family: var(--font-mono);
  font-size: var(--text-small);
  color: rgb(var(--text-primary));
}
@media (min-width: 768px) {
  /* Under the board, not under the sidebar: the grid says where the board's edges are. */
  .card-inspector {
    left: var(--dock-left, 0);
    right: var(--dock-right, 0);
    max-height: 16rem;
    border-radius: 0;
  }
  .card-inspector__groups {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    border-top: 1px solid rgb(var(--border-hairline));
  }
  .card-inspector__groups > section + section {
    border-left: 1px solid rgb(var(--border-hairline));
  }
}
</style>
