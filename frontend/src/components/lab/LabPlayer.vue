<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import { LAB_AGAIN, LAB_PAUSE, LAB_PLAY, LAB_PLAYER, LAB_SPEEDS, LAB_SPEED_LABEL, LAB_TIMELINE, labPlace } from "../../constants/lab"
import { formatClock } from "../../utils/format/time"

// The bar under an experiment that moves: play and pause, start again, a timeline to drag, and the speed. The line is filled up to now and lightly to the
// furthest that was played. While it is dragged it follows the hand, and the experiment goes there when it is let go. On a wide
// screen it stays at the foot of the window while a tall experiment reaches below it; on a phone the menu is there, and the line has a row of its own.
const props = defineProps<{ time: number; furthest: number; span: number; playing: boolean; seeking: boolean; speed: number }>()
const emit = defineEmits<{ toggle: []; again: []; seek: [seconds: number]; speed: [value: number] }>()

const PERCENT = 100
/** Fine enough to be smooth, and what one press of an arrow key moves by ten of. */
const STEP = 0.1
const held = ref<number | null>(null)
const at = computed(() => held.value ?? props.time)
const share = (seconds: number) => `${Math.min(PERCENT, (seconds / props.span) * PERCENT)}%`
const place = computed(() => labPlace(formatClock(at.value), formatClock(props.span)))
const valueOf = (e: Event) => Number((e.target as HTMLInputElement).value)
function drop(e: Event) {
  held.value = null
  emit("seek", valueOf(e))
}
</script>

<template>
  <div role="group" :aria-label="LAB_PLAYER" class="z-10 flex flex-wrap lg:sticky lg:bottom-2 items-center gap-x-3 gap-y-2 rounded-[var(--radius-md)] border border-default bg-surface-raised px-3 py-2" data-test="lab-player">
    <div class="flex flex-none items-center gap-1.5">
      <BaseButton variant="primary" icon-only :icon="playing ? 'pause' : 'play'" :label="playing ? LAB_PAUSE : LAB_PLAY" data-test="lab-play" @click="emit('toggle')" />
      <BaseButton variant="ghost" icon-only icon="refresh" :label="LAB_AGAIN" data-test="lab-again" @click="emit('again')" />
    </div>
    <div class="flex min-w-[180px] flex-1 items-center gap-2 max-sm:order-first max-sm:basis-full font-mono text-[length:var(--text-small)] tabular-nums">
      <span class="w-11 flex-none text-right text-primary" data-test="lab-time">{{ formatClock(at) }}</span>
      <input
        type="range" min="0" :max="span" :step="STEP" :value="at" :aria-label="LAB_TIMELINE" :aria-valuetext="place" :aria-busy="seeking"
        :class="['timeline min-w-0 flex-1', { 'is-live': playing || seeking }]" :style="{ '--at': share(at), '--been': share(Math.max(at, furthest)) }" data-test="lab-timeline"
        @input="held = valueOf($event)" @change="drop"
      />
      <span class="w-11 flex-none text-muted">{{ formatClock(span) }}</span>
    </div>
    <SegmentedControl :model-value="String(speed)" :options="LAB_SPEEDS" :label="LAB_SPEED_LABEL" data-test="lab-speed-choice" @update:model-value="emit('speed', Number($event))" />
  </div>
</template>

<style scoped>
.timeline {
  --line: 6px;
  --knob: 14px;
  appearance: none;
  height: 28px;
  margin: 0;
  cursor: pointer;
  background: transparent;
}
.timeline::-webkit-slider-runnable-track {
  height: var(--line);
  border-radius: var(--line);
  background: linear-gradient(90deg, rgb(var(--accent-brand)) var(--at), rgb(var(--accent-brand) / 0.35) var(--at) var(--been), rgb(var(--border-control) / 0.45) var(--been));
}
.timeline::-moz-range-track {
  height: var(--line);
  border-radius: var(--line);
  background: linear-gradient(90deg, rgb(var(--accent-brand)) var(--at), rgb(var(--accent-brand) / 0.35) var(--at) var(--been), rgb(var(--border-control) / 0.45) var(--been));
}
.timeline::-webkit-slider-thumb {
  appearance: none;
  width: var(--knob);
  height: var(--knob);
  margin-top: calc((var(--line) - var(--knob)) / 2);
  border: 2px solid rgb(var(--surface-raised));
  border-radius: 50%;
  background: rgb(var(--accent-brand));
  transition: transform var(--duration-fast, 120ms), box-shadow var(--duration-fast, 120ms);
}
.timeline::-moz-range-thumb {
  width: var(--knob);
  height: var(--knob);
  border: 2px solid rgb(var(--surface-raised));
  border-radius: 50%;
  background: rgb(var(--accent-brand));
}
.timeline:hover::-webkit-slider-thumb,
.timeline:active::-webkit-slider-thumb { transform: scale(1.25); }
.timeline.is-live::-webkit-slider-thumb { box-shadow: 0 0 0 4px rgb(var(--accent-brand) / 0.25); }
.timeline.is-live::-moz-range-thumb { box-shadow: 0 0 0 4px rgb(var(--accent-brand) / 0.25); }
.timeline:focus-visible { outline: 2px solid rgb(var(--accent-brand)); outline-offset: 2px; border-radius: var(--radius-sm); }
@media (max-width: 639px) { .timeline { height: 44px; } }
@media (prefers-reduced-motion: reduce) { .timeline::-webkit-slider-thumb { transition: none; } }
</style>
