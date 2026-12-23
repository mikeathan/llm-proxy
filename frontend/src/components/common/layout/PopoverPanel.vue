<script setup lang="ts">
import BaseButton from "../buttons/BaseButton.vue"
import MicroLabel from "../display/MicroLabel.vue"

// The panel under a header control (run pill, host stats): a popover from `sm`
// up, a bottom sheet over a scrim below it. The owner decides when it is open
// (v-if) and dismisses it through useDismissable; this only draws it.
// `align` is the edge the popover hangs from: the right for a control at the end of a
// strip (stats, runs), the left for one at its start (the workspace chip). `placement` is
// which side of its control it opens on: below a header control, above one at the bottom
// of the screen (the composer). A panel taller than the screen scrolls inside itself (the stats panel is ~850 px with the service
// section), so its last row stays reachable on a short laptop screen.
// `plain` leaves the title bar out of the popover, for a short menu that hangs on its own button; the phone's sheet keeps it, with its close button.
// On a phone the sheet and its scrim are z-40, the layer of the app's other bottom sheets: at z-30 a panel opened from the page (not from the header,
// whose sticky z-40 already lifts its own panels) slid under the fixed bottom tabs, and its last items could not be tapped (2026-12-10).
const props = withDefaults(defineProps<{ id: string; title: string; width?: string; align?: "left" | "right"; placement?: "below" | "above"; plain?: boolean }>(), {
  width: "sm:w-[360px]",
  align: "right",
  placement: "below",
})

defineEmits<{ (e: "close"): void }>()
defineSlots<{ default(): unknown }>()
</script>

<template>
  <div aria-hidden="true" class="fixed inset-0 z-40 bg-scrim/50 sm:hidden" @click="$emit('close')"></div>
  <div
    :id="id"
    role="dialog"
    :aria-label="title"
    :class="[
      'z-30 flex flex-col border border-strong bg-surface max-sm:fixed max-sm:z-40 max-sm:inset-x-0 max-sm:bottom-0 max-sm:max-h-[80vh] max-sm:overflow-y-auto max-sm:border-x-0 max-sm:border-b-0 sm:absolute sm:max-h-[calc(100dvh-5rem)] sm:overflow-y-auto sm:rounded-[var(--radius-sm)]',
      props.placement === 'above' ? 'sm:bottom-full sm:mb-2' : 'sm:top-full sm:mt-2',
      props.align === 'left' ? 'sm:left-0' : 'sm:right-0',
      props.width,
    ]"
  >
    <div :class="['flex items-center justify-between gap-2 border-b border-hairline px-3 py-2', { 'sm:hidden': plain }]">
      <MicroLabel>{{ title }}</MicroLabel>
      <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="`Close ${title.toLowerCase()}`" @click="$emit('close')" />
    </div>
    <slot />
  </div>
</template>
