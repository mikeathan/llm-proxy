<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { LAB_AGAIN, LAB_CONTROLS, LAB_MARKS, LAB_PAUSE, LAB_PLAY, LAB_PLAYER, LAB_SPEEDS, LAB_SPEED_LABEL, LAB_TIMELINE, labPlace } from "../../constants/lab"
import { WIDGET_FULL } from "../../constants/widgets"
import { formatClock } from "../../utils/format/time"
import { usePhoneFill } from "../../composables/ui/usePhoneFill"
import { useSeenWhenZoomed } from "../../composables/ui/useSeenWhenZoomed"

// The player under an experiment that moves, as that of a film: a timeline over its whole width, and one row with play, start again, the time, the speed and
// the full screen. A simulation has no end, so the line has a scale of times under it and says of none that it is the length. It is filled up to now and lightly to
// the furthest that was played. While it is dragged it follows the hand, and the experiment goes there when it is let go. The player stays at the foot of the
// window while a tall experiment reaches below it, on a phone right above the menu: a picture there fills the screen and takes every touch, so that nobody
// could scroll past it to Play. On the full screen (`full`), and where the page has the phone to itself (usePhoneFill), there is no menu. A phone has all of it
// in one row, for the picture's sake, and a page that is zoomed in keeps it in the part that is seen.
const props = defineProps<{ time: number; furthest: number; span: number; playing: boolean; seeking: boolean; speed: number; canFill?: boolean; full?: boolean; hasInputs?: boolean; inputsOver?: boolean; inputsShown?: boolean }>()
const emit = defineEmits<{ toggle: []; again: []; seek: [seconds: number]; speed: [value: number]; fill: []; inputs: [] }>()

const { filled } = usePhoneFill()
const foot = computed(() => (props.full ? 'bottom-0' : filled.value ? 'bottom-[env(safe-area-inset-bottom)]' : 'bottom-0 max-lg:bottom-[calc(3.5rem+env(safe-area-inset-bottom))]'))
const root = ref<HTMLElement | null>(null)
useSeenWhenZoomed(root, () => !!props.full)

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
  <div ref="root" role="group" :aria-label="LAB_PLAYER" :class="['sticky z-10 bg-surface max-sm:flex max-sm:items-center max-sm:pr-1', foot]" data-test="lab-player">
    <input
      type="range" min="0" :max="span" :step="STEP" :value="at" :aria-label="LAB_TIMELINE" :aria-valuetext="place" :aria-busy="seeking"
      :class="['timeline max-sm:order-3 max-sm:min-w-0 max-sm:flex-1', { 'is-live': playing || seeking }]" :style="{ '--at': share(at), '--been': share(Math.max(at, furthest)) }" data-test="lab-timeline"
      @input="held = valueOf($event)" @change="drop"
    />
    <div class="pointer-events-none relative -mt-1.5 flex max-sm:hidden justify-between font-mono text-[length:var(--text-micro)] leading-none tabular-nums text-muted" aria-hidden="true">
      <span v-for="mark in LAB_MARKS" :key="mark">{{ formatClock(mark * span) }}</span>
    </div>
    <div class="relative flex items-center max-sm:contents">
      <BaseButton variant="ghost" icon-only :icon="playing ? 'pause' : 'play'" :label="playing ? LAB_PAUSE : LAB_PLAY" class-name="max-sm:order-1 text-primary [&_svg]:h-6 [&_svg]:w-6" data-test="lab-play" @click="emit('toggle')" />
      <BaseButton variant="ghost" icon-only icon="refresh" class-name="max-sm:order-4" :label="LAB_AGAIN" data-test="lab-again" @click="emit('again')" />
      <span class="ml-1 flex-1 max-sm:order-2 max-sm:mr-2 max-sm:flex-none font-mono text-[length:var(--text-body)] tabular-nums text-primary" data-test="lab-time">{{ formatClock(at) }}</span>
      <select
        :value="String(speed)" :aria-label="LAB_SPEED_LABEL" :title="LAB_SPEED_LABEL" data-test="lab-speed-choice"
        class="speed h-[30px] min-w-11 cursor-pointer rounded-[var(--radius-sm)] border-0 bg-transparent px-2 text-center font-mono text-[length:var(--text-small)] text-secondary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:order-5 max-sm:h-11"
        @change="emit('speed', Number(($event.target as HTMLSelectElement).value))"
      >
        <option v-for="s in LAB_SPEEDS" :key="s.value" :value="s.value">{{ s.label }}</option>
      </select>
      <BaseButton v-if="hasInputs" variant="ghost" icon-only icon="filter" :label="LAB_CONTROLS" :aria-expanded="!!inputsShown" :class-name="`max-sm:order-6 ${inputsOver ? '' : 'sm:hidden'} ${inputsShown ? 'bg-surface-active text-primary' : ''}`" data-test="lab-inputs-toggle" @click="emit('inputs')" />
      <BaseButton v-if="canFill" variant="ghost" icon-only icon="expand" class-name="max-sm:order-7" :label="WIDGET_FULL" data-test="widget-full" @click="emit('fill')" />
    </div>
  </div>
</template>

<style scoped>
.timeline {
  --line: 4px;
  --knob: 14px;
  display: block;
  width: 100%;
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
/* The arrow of a select costs a phone more room than it tells. */
.speed { appearance: none; }
/* 44 px for a finger. */
@media (max-width: 639px) { .timeline { height: 44px; } }
@media (prefers-reduced-motion: reduce) { .timeline::-webkit-slider-thumb { transition: none; } }
</style>
