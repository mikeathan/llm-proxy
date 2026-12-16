<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, provide, ref } from "vue"
import DashboardCardBody from "./DashboardCardBody.vue"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import {
  CARD_EDIT_DONE, CARD_EDIT_LABEL, CARD_GRIP_LABEL, CARD_HEIGHT_NOW, CARD_OPEN_LABEL, CARD_SHORTER, CARD_TALLER, DASHBOARD_CARD_ARRANGE, DASHBOARD_CARD_SIZE,
  DASHBOARD_CARD_VISIBLE, PINNED_LABEL, PIN_LABEL, REMOVE_CARD_LABEL, ROWS_OPTIONS, SOURCE_CHIPS,
} from "../../constants/dashboard"
import { sizeForWidth } from "../../domain/dashboard"
import type { DashboardCardDef, DashboardCardSize, DashboardPlacement, DashboardRows, GripKey } from "../../types/dashboard"

// One card of the dashboard: the frame every card shares. At rest its header is the title, which opens the card's control page, the source chip
// and a pencil that edits this one card. While the card is edited (its pencil, or every card while the board is edited) the header holds the
// card's actions instead: a grip to drag it (or to move it with the arrow keys), − and + for its height, Pin to Home (on another board), remove,
// and Done when it is edited on its own. What the card shows is its own component, which fills the room it is given. The frame measures the
// card's own width and provides its size (small, medium or large), so a card is built once and shows the version that fits; only that version is drawn.
const props = defineProps<{ def: DashboardCardDef; placement: DashboardPlacement; editing: boolean; solo: boolean; pinned: boolean; onHome: boolean }>()
const emit = defineEmits<{
  (e: "edit"): void
  (e: "done"): void
  (e: "grip", event: PointerEvent): void
  (e: "grip-key", key: GripKey): void
  (e: "resize", rows: DashboardRows): void
  (e: "pin"): void
  (e: "remove"): void
}>()
const control = computed(() => props.def.control())
const rows = computed(() => props.placement.rows)
// The steps go by their place in ROWS_OPTIONS, not by the stored number (Compact is -1).
const heightAt = computed(() => ROWS_OPTIONS.findIndex((r) => r.rows === rows.value))
const heightName = computed(() => ROWS_OPTIONS[heightAt.value]?.label ?? "")
const atShortest = computed(() => heightAt.value <= 0)
const atTallest = computed(() => heightAt.value >= ROWS_OPTIONS.length - 1)
const step = (delta: -1 | 1) => {
  const next = ROWS_OPTIONS[heightAt.value + delta]
  if (next) emit("resize", next.rows)
}
const KEYS: Record<string, GripKey> = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" }
function gripKey(e: KeyboardEvent) {
  const key = KEYS[e.key]
  if (!key) return
  e.preventDefault()
  emit("grip-key", key)
}

const body = ref<HTMLElement | null>(null)
// Below the tablet width the grid is one column and every card is its own full-width block with all the height it needs, so it shows its
// full detail; from the tablet width up the card's own measured width decides.
const { breakpoint } = useResponsiveLayout()
const stacked = computed(() => breakpoint.value === "base" || breakpoint.value === "sm")
const measured = ref<DashboardCardSize>("lg")
const size = computed<DashboardCardSize>(() => (stacked.value ? "lg" : measured.value))
provide(DASHBOARD_CARD_SIZE, size)
// A card's own edit controls (a panel's × on each piece) show while the card is edited, on its own or with the board.
provide(DASHBOARD_CARD_ARRANGE, computed(() => props.editing))
// Whether the card is on screen: the one place that watches, so a poll inside a card needs no observer of its own. Before it is known (or
// where there is no IntersectionObserver) the card counts as visible.
const visible = ref(true)
provide(DASHBOARD_CARD_VISIBLE, visible)
let observer: ResizeObserver | undefined
let seen: IntersectionObserver | undefined
onMounted(() => {
  if (!body.value) return
  if (typeof ResizeObserver !== "undefined") {
    observer = new ResizeObserver((entries) => {
      const width = entries[0]?.contentRect.width
      if (width !== undefined) measured.value = sizeForWidth(width)
    })
    observer.observe(body.value)
  }
  if (typeof IntersectionObserver !== "undefined") {
    seen = new IntersectionObserver((entries) => {
      const last = entries[entries.length - 1]
      if (last) visible.value = last.isIntersecting
    })
    seen.observe(body.value)
  }
})
onBeforeUnmount(() => {
  observer?.disconnect()
  seen?.disconnect()
})
const ICON_BUTTON = "max-sm:!h-11 max-sm:!w-11"
</script>

<template>
  <Panel :title="def.title" class="h-full" :data-test="`card-${def.id}`" @keydown.esc="solo && emit('done')">
    <template #title>
      <span v-if="editing">{{ def.title }}</span>
      <!-- The visible title names the link (the heading reads the same); on a phone an invisible area makes it a 44 px target without moving anything. -->
      <RouterLink
        v-else :to="control" :title="CARD_OPEN_LABEL(def.title)"
        class="relative rounded-[var(--radius-sm)] hover:text-accent-brand hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:after:absolute max-sm:after:-inset-y-3.5 max-sm:after:inset-x-0 max-sm:after:content-['']"
        data-test="card-open"
      >{{ def.title }}</RouterLink>
    </template>
    <template #actions>
      <template v-if="!editing">
        <span class="rounded-[var(--radius-sm)] bg-surface-active px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] tracking-[var(--tracking-micro)] text-secondary max-sm:hidden" data-test="card-source">{{ SOURCE_CHIPS[def.source] }}</span>
        <BaseButton variant="ghost" size="sm" icon="edit" icon-only :label="CARD_EDIT_LABEL(def.title)" :class-name="`text-muted hover:text-primary ${ICON_BUTTON}`" data-test="card-edit" @click="emit('edit')" />
      </template>
      <div v-else class="flex flex-wrap items-center gap-1" role="toolbar" :aria-label="CARD_EDIT_LABEL(def.title)" data-test="card-controls">
        <!-- The grip drags the card (a mouse or a finger: `touch-none` keeps the page scrolling everywhere else); focused, the arrow keys move it. -->
        <button
          type="button" data-drag-grip :aria-label="CARD_GRIP_LABEL(def.title)" :title="CARD_GRIP_LABEL(def.title)"
          class="inline-flex h-8 w-8 cursor-grab touch-none select-none items-center justify-center rounded-[var(--radius-sm)] text-muted hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 active:cursor-grabbing max-sm:h-11 max-sm:w-11"
          data-test="card-grip" @pointerdown="emit('grip', $event)" @keydown="gripKey"
        ><Icon name="grip" size="sm" /></button>
        <span class="inline-flex items-center rounded-[var(--radius-md)] border border-hairline" role="group" :aria-label="CARD_HEIGHT_NOW(def.title, heightName)">
          <BaseButton variant="ghost" size="sm" icon="minus" icon-only :label="CARD_SHORTER(def.title)" :disabled="atShortest" :class-name="ICON_BUTTON" data-test="card-shorter" @click="step(-1)" />
          <span class="min-w-[3.25rem] text-center font-mono text-[length:var(--text-micro)] text-secondary" aria-hidden="true" data-test="card-height">{{ heightName }}</span>
          <BaseButton variant="ghost" size="sm" icon="plus" icon-only :label="CARD_TALLER(def.title)" :disabled="atTallest" :class-name="ICON_BUTTON" data-test="card-taller" @click="step(1)" />
        </span>
        <BaseButton
          v-if="!onHome" variant="ghost" size="sm" icon="pin" icon-only :label="pinned ? PINNED_LABEL : PIN_LABEL" :disabled="pinned" :aria-pressed="pinned"
          :class-name="`${pinned ? 'text-accent-brand' : ''} ${ICON_BUTTON}`" data-test="card-pin" @click="emit('pin')"
        />
        <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="`${REMOVE_CARD_LABEL}: ${def.title}`" :class-name="`hover:!text-state-error ${ICON_BUTTON}`" data-test="card-remove" @click="emit('remove')" />
        <BaseButton v-if="solo" variant="secondary" size="sm" icon="check" class-name="max-sm:!h-11" data-test="card-done" @click="emit('done')">{{ CARD_EDIT_DONE }}</BaseButton>
      </div>
    </template>
    <!-- A compact card caps its body, which scrolls, so the header and its edit controls always stay in view. -->
    <div ref="body" :class="['min-w-0', { 'dash-card-body--compact': rows === -1 }]" :data-size="size" data-test="card-body">
      <DashboardCardBody><component :is="def.component" /></DashboardCardBody>
    </div>
  </Panel>
</template>

<style scoped>
/* Compact caps the card's body at a small fixed height on every screen; the rest scrolls inside the card. */
.dash-card-body--compact {
  max-height: 12rem;
  overflow-y: auto;
  overscroll-behavior: contain;
}
</style>
