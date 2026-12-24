<script setup lang="ts">
import { nextTick, ref } from "vue"
import { useScrollEdges } from "../../../composables/ui/useScrollEdges"
import type { ChoiceOption } from "../../../types/ui"

// One-of-n choice drawn as joined segments: a radio group, so only the checked
// segment is in the tab order and the arrow keys move (and wrap).
// `tone="running"` fills the chosen segment with the theme's brand colour while something runs, so it is clear at a glance that the
// page is live (the brand fill and its label colour are a contrast-proven pair in every theme); an option marked `live` carries a
// pulsing dot and, while it is not the chosen one, a brand outline so the way to the running view stands out (the dot is in the label
// colour on the chosen segment, and still while motion is reduced).
// Each segment is 44 px high on a phone (the quiet ones by the area around them).
// `strip` keeps many choices on one row that scrolls sideways, its cut edge fading, instead of wrapping them over several.
// `variant="tabs"` draws the same radio group as an underlined row (scrolls sideways on a phone) for the parts of one page;
// `variant="compact"` is the quiet look at 28 px high on every screen, whose tap area is still 44 px: an invisible layer reaches 8 px
// above and below each word, so a control in a page header does not make the header taller.
// `variant="pills"` is a row of separate rounded choices that scrolls sideways, the chosen one filled, for a filter above a result;
// `variant="quiet"` as plain words with the chosen one softly filled, no frame, for a setting that sits beside a title.
const props = defineProps<{ modelValue: string; options: ChoiceOption[]; label: string; tone?: 'running'; variant?: 'tabs' | 'quiet' | 'compact' | 'pills'; strip?: boolean }>()
const emit = defineEmits<{ (e: "update:modelValue", value: string): void }>()

// 28 px high, with a layer 8 px above and below that makes the tap area 44 px (see `variant="compact"` above).
const COMPACT_SEGMENT = "relative h-7 rounded-[var(--radius-sm)] px-2 text-[length:var(--text-small)] transition-colors duration-fast before:absolute before:inset-x-0 before:-inset-y-2 before:content-[''] focus-visible:outline-none focus-visible:ring-2"
// 36 px on a phone inside a row with 4 px above and below, which the tap area takes in (5 px, as it is measured from inside the 1 px border).
const PILL = "relative h-8 rounded-full border px-3 text-[length:var(--text-small)] font-medium transition-colors duration-fast max-sm:h-9 max-sm:before:absolute max-sm:before:inset-x-0 max-sm:before:-inset-y-[5px] max-sm:before:content-[''] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset"
const row = ref<HTMLElement | null>(null)
const { moreBefore, moreAfter } = useScrollEdges(row)
const buttons = ref<HTMLButtonElement[]>([])
const STEP: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }

async function onKeydown(event: KeyboardEvent, index: number) {
  const step = STEP[event.key]
  if (!step) return
  event.preventDefault()
  const next = (index + step + props.options.length) % props.options.length
  emit("update:modelValue", props.options[next]!.value)
  await nextTick()
  buttons.value[next]?.focus()
}
</script>

<template>
  <div ref="row" role="radiogroup" :aria-label="label" :class="strip || variant === 'pills' ? ['strip flex max-w-full overflow-x-auto', variant === 'pills' ? 'gap-1.5 max-sm:py-1' : 'rounded-[var(--radius-md)] border border-control', { 'strip--before': moreBefore, 'strip--after': moreAfter }] : variant === 'tabs' ? 'flex max-w-full overflow-x-auto border-b border-hairline' : variant === 'quiet' || variant === 'compact' ? 'inline-flex gap-0.5' : 'inline-flex flex-wrap overflow-hidden rounded-[var(--radius-md)] border border-control'">
    <button
      v-for="(option, index) in options"
      :key="option.value"
      ref="buttons"
      type="button"
      role="radio"
      :aria-checked="option.value === modelValue"
      :tabindex="option.value === modelValue ? 0 : -1"
      :class="[strip || variant === 'pills' ? 'flex-none whitespace-nowrap' : '', variant === 'pills' ? [
        PILL,
        option.value === modelValue ? 'border-text-primary bg-text-primary text-inverse' : 'border-hairline bg-surface-raised text-secondary hover:bg-surface-hover hover:text-primary',
      ] : variant === 'compact' ? [
        COMPACT_SEGMENT,
        option.value === modelValue ? 'bg-surface-active text-primary' : 'text-muted hover:bg-surface-hover hover:text-primary',
      ] : variant === 'quiet' ? [
        'relative h-7 max-sm:before:absolute max-sm:before:inset-x-0 max-sm:before:-inset-y-2 rounded-[var(--radius-sm)] px-2.5 text-[length:var(--text-small)] transition-colors duration-fast focus-visible:outline-none focus-visible:ring-2',
        option.value === modelValue ? 'bg-surface-active text-primary' : 'text-muted hover:bg-surface-hover hover:text-primary',
      ] : variant === 'tabs' ? [
        'h-11 flex-none whitespace-nowrap border-b-2 px-3.5 text-[length:var(--text-body)] transition-colors duration-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset',
        option.value === modelValue ? 'border-accent-brand font-medium text-primary [border-image:var(--brand-line)_1]' : 'border-transparent text-muted hover:text-primary',
      ] : [
        'h-7 max-sm:h-11 px-3 font-mono text-[length:var(--text-small)] font-medium transition-colors duration-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset',
        index > 0 ? 'border-l border-hairline' : '',
        option.value === modelValue ? (tone === 'running' ? 'bg-accent-brand text-on-accent' : 'bg-surface-active text-primary') : (tone === 'running' && option.live ? 'text-primary ring-1 ring-inset ring-accent-brand hover:bg-surface-hover' : 'text-muted hover:bg-surface-hover hover:text-primary'),
      ]]"
      @click="emit('update:modelValue', option.value)"
      @keydown="onKeydown($event, index)"
    >
      <span v-if="option.live" data-test="live-dot" aria-hidden="true" :class="['mr-1.5 inline-block size-1.5 rounded-full motion-safe:animate-pulse', tone === 'running' && option.value === modelValue ? 'bg-text-on-accent' : 'bg-accent-brand']" />{{ option.label }}<span v-if="option.live" class="sr-only"> (running)</span>
    </button>
  </div>
</template>

<style scoped>
.strip { scrollbar-width: none; }
.strip--before,
.strip--after {
  --before: 0px;
  --after: 0px;
  mask-image: linear-gradient(90deg, transparent, #000 var(--before), #000 calc(100% - var(--after)), transparent);
}
.strip--before { --before: 36px; }
.strip--after { --after: 36px; }
</style>
