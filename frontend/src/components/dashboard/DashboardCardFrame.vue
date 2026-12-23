<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, provide, ref, watch } from "vue"
import DashboardCardBody from "./DashboardCardBody.vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import {
  CARD_CORNER_LABEL, CARD_EDIT_DONE, CARD_EDIT_LABEL, CARD_FIT, CARD_FULL, CARD_GRIP_LABEL, CARD_HALF, CARD_LARGER, CARD_MORE_LABEL, CARD_MOVE_TO, CARD_OPEN_LABEL, CARD_SMALLER, cardWidthWord,
  DASHBOARD_CARD_ARRANGE, DASHBOARD_CARD_SIZE, DASHBOARD_CARD_VISIBLE, PINNED_LABEL, PIN_LABEL, REMOVE_CARD_LABEL, SOURCE_CHIPS,
} from "../../constants/dashboard"
import { sizeForWidth } from "../../domain/dashboard"
import { nextWidth } from "../../domain/dashboardGrid"
import type { OverflowMenuItem } from "../../types/ui"
import type { DashboardCardDef, DashboardCardSize, DashboardPlacement, GridKey, GridMode } from "../../types/dashboard"

// One card of the dashboard: the frame every card shares. At rest its header is the title, which opens the card's control page, the source chip
// and a pencil that edits this one card. While the card is edited (its pencil, or every card while the board is edited) the header holds the
// card's actions instead: a grip to drag it (or to move it with the arrow keys), − and + for its size, a ⋯ menu for what is done less often, remove,
// and Done when it is edited on its own; its bottom right corner drags to any size. On a phone or tablet a card is half or full width, so one button switches
// that in place of − and +. What the card shows is its own component. The frame measures the card's own width and provides its size (small, medium or
// large), so a card is built once and shows the version that fits; and it tells the grid how high its content is, which is the height of a card that fits it.
const props = withDefaults(
  defineProps<{ def: DashboardCardDef; placement: DashboardPlacement; editing: boolean; solo: boolean; pinned: boolean; onHome: boolean; mode?: GridMode; half?: boolean; tabs?: readonly { id: string; name: string }[] }>(),
  { mode: "wide", half: false, tabs: () => [] },
)
const emit = defineEmits<{
  (e: "edit"): void
  (e: "done"): void
  (e: "grip", event: PointerEvent): void
  (e: "grip-key", key: GridKey): void
  (e: "corner", event: PointerEvent): void
  (e: "corner-key", key: GridKey): void
  (e: "scale", delta: -1 | 1): void
  (e: "fit"): void
  (e: "narrow", width: "half" | "full"): void
  (e: "move-to", tab: string): void
  (e: "pin"): void
  (e: "remove"): void
  (e: "height", px: number): void
}>()
const control = computed(() => props.def.control())
const wide = computed(() => props.mode === "wide")
// A height the owner gave is kept only on the grid of twelve; on a narrow screen every card fits its content.
const fixed = computed(() => wide.value && !!props.placement.h)
const KEYS: Record<string, GridKey> = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" }
function arrow(e: KeyboardEvent, send: (key: GridKey) => void) {
  const key = KEYS[e.key]
  if (!key) return
  e.preventDefault()
  send(key)
}

const FIT = "fit"
const PIN = "pin"
const TAB = "tab:"
const menu = computed<OverflowMenuItem[]>(() => [
  ...(fixed.value ? [{ id: FIT, label: CARD_FIT, dataTest: "card-fit" }] : []),
  ...(props.onHome ? [] : [{ id: PIN, label: props.pinned ? PINNED_LABEL : PIN_LABEL, disabled: props.pinned, dataTest: "card-pin" }]),
  ...props.tabs.map((t, i) => ({ id: TAB + t.id, label: CARD_MOVE_TO(t.name), separated: i === 0 && (fixed.value || !props.onHome), dataTest: "card-move-to" })),
])
function pick(id: string) {
  if (id === FIT) emit("fit")
  else if (id === PIN) emit("pin")
  else emit("move-to", id.slice(TAB.length))
}

const body = ref<HTMLElement | null>(null)
// On a phone a card that has the whole width shows its full detail; anywhere else the card's own measured width decides.
const stacked = computed(() => props.mode === "phone" && !props.half)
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
// How high the card would be if it fitted its content: the header, the room around the body, and the content itself (which never depends on the height given).
function tellHeight() {
  const holder = body.value?.parentElement
  if (!body.value || !holder) return
  const style = getComputedStyle(holder)
  const px = Math.ceil(holder.offsetTop + (parseFloat(style.paddingTop) || 0) + body.value.offsetHeight + (parseFloat(style.paddingBottom) || 0))
  if (body.value.offsetHeight > 0) emit("height", px)
}
onMounted(() => {
  if (!body.value) return
  tellHeight()
  if (typeof ResizeObserver !== "undefined") {
    observer = new ResizeObserver((entries) => {
      const width = entries[0]?.contentRect.width
      if (width !== undefined) measured.value = sizeForWidth(width)
      tellHeight()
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
// The header grows when its actions wrap, which moves the body without changing it.
watch(() => [props.editing, props.solo, props.mode, props.half], () => void nextTick(tellHeight))
</script>

<template>
  <Panel :title="def.title" :fill="fixed ? 'scroll' : 'grow'" :data-test="`card-${def.id}`" @keydown.esc="solo && emit('done')">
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
        <!-- A small card keeps its header for its title. -->
        <span v-if="size !== 'xs'" class="rounded-[var(--radius-sm)] bg-surface-active px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] tracking-[var(--tracking-micro)] text-secondary max-sm:hidden" data-test="card-source">{{ SOURCE_CHIPS[def.source] }}</span>
        <BaseButton variant="ghost" size="sm" icon="edit" icon-only :label="CARD_EDIT_LABEL(def.title)" class-name="card-pencil text-muted hover:text-primary" data-test="card-edit" @click="emit('edit')" />
      </template>
      <div v-else class="flex flex-wrap items-center gap-0.5" role="toolbar" :aria-label="CARD_EDIT_LABEL(def.title)" data-test="card-controls">
        <!-- The grip drags the card (a mouse or a finger: `touch-none` keeps the page scrolling everywhere else); focused, the arrow keys move it. -->
        <button
          type="button" data-drag-grip :aria-label="CARD_GRIP_LABEL(def.title)" :title="CARD_GRIP_LABEL(def.title)"
          class="inline-flex h-8 w-8 cursor-grab touch-none select-none items-center justify-center rounded-[var(--radius-sm)] text-muted hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 active:cursor-grabbing max-sm:h-11 max-sm:w-11"
          data-test="card-grip" @pointerdown="emit('grip', $event)" @keydown="arrow($event, (key) => emit('grip-key', key))"
        ><Icon name="grip" size="sm" /></button>
        <template v-if="wide">
          <BaseButton variant="ghost" size="sm" icon="minus" icon-only :label="CARD_SMALLER(def.title)" :disabled="nextWidth(placement.cols, -1) === null" data-test="card-smaller" @click="emit('scale', -1)" />
          <span class="min-w-[1.75rem] text-center font-mono text-[length:var(--text-micro)] tabular-nums text-secondary" data-test="card-width">{{ cardWidthWord(placement.cols) }}</span>
          <BaseButton variant="ghost" size="sm" icon="plus" icon-only :label="CARD_LARGER(def.title)" :disabled="nextWidth(placement.cols, 1) === null" data-test="card-larger" @click="emit('scale', 1)" />
        </template>
        <BaseButton v-else variant="ghost" size="sm" data-test="card-narrow" @click="emit('narrow', half ? 'full' : 'half')">{{ half ? CARD_FULL : CARD_HALF }}</BaseButton>
        <OverflowMenu :label="CARD_MORE_LABEL(def.title)" :items="menu" floating width="sm:w-[240px]" data-test="card-more" @select="pick" />
        <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="`${REMOVE_CARD_LABEL}: ${def.title}`" class-name="hover:!text-state-error" data-test="card-remove" @click="emit('remove')" />
        <BaseButton v-if="solo" variant="secondary" size="sm" icon="check" class-name="ml-1" data-test="card-done" @click="emit('done')">{{ CARD_EDIT_DONE }}</BaseButton>
      </div>
    </template>
    <div ref="body" :class="['card-body min-w-0', { 'card-body--fixed': fixed }]" :data-size="size" data-test="card-body">
      <DashboardCardBody><component :is="def.component" /></DashboardCardBody>
    </div>
    <button
      v-if="editing && wide" type="button" class="card-corner" :aria-label="CARD_CORNER_LABEL(def.title)" :title="CARD_CORNER_LABEL(def.title)"
      data-test="card-corner" @pointerdown.prevent="emit('corner', $event)" @keydown="arrow($event, (key) => emit('corner-key', key))"
    ><span aria-hidden="true" /></button>
  </Panel>
</template>

<style scoped>
/* A block of its own, so the margins of what is inside count in its height. */
.card-body {
  display: flow-root;
}
/* A card given a height hands it on, so what can grow (a chart, a picture) fills it. */
.card-body--fixed {
  display: flex;
  flex-direction: column;
  min-height: 100%;
  --card-room: 100cqh;
}
.card-body--fixed > :deep(*) {
  flex: 1 0 auto;
}
/* The pencil waits for the pointer, so a board at rest is its content; a touch screen always shows it. */
@media (hover: hover) {
  .card-pencil {
    opacity: 0;
    transition: opacity 120ms;
  }
  section:hover .card-pencil,
  .card-pencil:focus-visible {
    opacity: 1;
  }
}
.card-corner {
  position: absolute;
  right: 0;
  bottom: 0;
  z-index: 3;
  width: 1.75rem;
  height: 1.75rem;
  border: 0;
  background: transparent;
  cursor: nwse-resize;
  touch-action: none;
}
.card-corner span {
  position: absolute;
  right: 0.35rem;
  bottom: 0.35rem;
  width: 0.7rem;
  height: 0.7rem;
  border: solid rgb(var(--text-muted));
  border-width: 0 2px 2px 0;
  border-bottom-right-radius: 4px;
}
.card-corner:hover span,
.card-corner:focus-visible span {
  border-color: rgb(var(--accent-brand));
}
.card-corner:focus-visible {
  outline: 2px solid rgb(var(--accent-brand));
  outline-offset: -2px;
  border-radius: var(--radius-sm);
}
@media (pointer: coarse) {
  .card-corner {
    width: 2.75rem;
    height: 2.75rem;
  }
}
</style>
