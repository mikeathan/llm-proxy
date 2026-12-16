<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, provide, ref, toRef } from "vue"
import DashboardCardBody from "./DashboardCardBody.vue"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import Panel from "../common/layout/Panel.vue"
import Icon from "../icons/Icon.vue"
import { DASHBOARD_CARD_ARRANGE, DASHBOARD_CARD_SIZE, DASHBOARD_CARD_VISIBLE, SOURCE_CHIPS } from "../../constants/dashboard"
import { sizeForWidth } from "../../domain/dashboard"
import type { ChoiceOption } from "../../types/ui"
import type { DashboardCardDef, DashboardCardSize, DashboardPlacement } from "../../types/dashboard"

// One card of the dashboard: the frame every card shares. It draws the title, the source chip and the arrow to the control page, and
// (while the board is being arranged) a grip and one button that opens the card's settings (height, place, pinning, removing) in the inspector, which the grid draws outside the card. What the card shows is its own
// component, which fills the room it is given. The frame measures the card's own width and provides its size (small, medium or large), so
// a card is built once and shows the version that fits; only that version is drawn.
const props = defineProps<{ def: DashboardCardDef; placement: DashboardPlacement; arrange: boolean; where: string; destinations: ChoiceOption[]; inspecting: boolean }>()
const emit = defineEmits<{ (e: "inspect"): void; (e: "grip", event: PointerEvent): void }>()
const control = computed(() => props.def.control())

// One short line of what is set: the height and, when the board has several, the place.
const summary = computed(() => {
  const place = props.destinations.length > 1 ? props.destinations.find((d) => d.value === props.where)?.label : undefined
  return [props.placement.rows > 1 ? "Tall" : "Normal", place].filter(Boolean).join(" · ")
})

const body = ref<HTMLElement | null>(null)
// Below the tablet width the grid is one column and every card is its own full-width block with all the height it needs, so it shows its
// full detail; from the tablet width up the card's own measured width decides.
const { breakpoint } = useResponsiveLayout()
const stacked = computed(() => breakpoint.value === "base" || breakpoint.value === "sm")
const measured = ref<DashboardCardSize>("lg")
const size = computed<DashboardCardSize>(() => (stacked.value ? "lg" : measured.value))
provide(DASHBOARD_CARD_SIZE, size)
provide(DASHBOARD_CARD_ARRANGE, toRef(props, "arrange"))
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
</script>

<template>
  <Panel :title="def.title" class="h-full" :data-test="`card-${def.id}`">
    <template #actions>
      <span class="rounded-[var(--radius-sm)] bg-surface-active px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] tracking-[var(--tracking-micro)] text-secondary" data-test="card-source">{{ SOURCE_CHIPS[def.source] }}</span>
      <RouterLink :to="control" :aria-label="`Open ${def.title}: control and settings`" class="inline-flex min-h-8 items-center rounded-[var(--radius-sm)] px-1.5 font-mono text-muted hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" data-test="card-open">↗</RouterLink>
    </template>
    <div v-if="arrange" class="mb-3 flex items-center gap-1 border-b border-hairline pb-3" data-test="card-controls">
      <!-- The grip drags the card (with a mouse or a finger: `touch-none` keeps the page scrolling everywhere else); the button opens the card's settings in the inspector, outside the card. -->
      <span data-drag-grip title="Drag to move" aria-hidden="true" class="inline-flex min-h-11 min-w-11 cursor-grab touch-none select-none items-center justify-center font-mono text-muted hover:text-primary active:cursor-grabbing" @pointerdown="emit('grip', $event)">⠿</span>
      <button type="button" class="flex min-h-11 min-w-0 flex-1 items-center justify-between gap-2 rounded-[var(--radius-md)] border border-control px-3 text-left font-mono text-[length:var(--text-small)] text-primary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2" :aria-pressed="inspecting" :aria-label="`Edit ${def.title}: ${summary}`" data-test="card-inspect" @click="emit('inspect')">
        <span class="inline-flex items-center gap-2 whitespace-nowrap"><Icon name="nav-settings" size="sm" />Edit card</span>
        <span class="truncate text-muted max-sm:hidden">{{ summary }}</span>
      </button>
    </div>
    <div ref="body" class="min-w-0" :data-size="size">
      <DashboardCardBody><component :is="def.component" /></DashboardCardBody>
    </div>
  </Panel>
</template>

