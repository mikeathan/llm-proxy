<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { LAB_FOLLOW, LAB_LOG, LAB_LOG_TEXT, LAB_STAGES, labAttempt } from "../../constants/lab"
import { formatClock } from "../../utils/format/time"
import type { LabBuildStep } from "../../types/lab"

// The log of a running build: the steps it reached and the code the model writes, as text. It is there only while it is open (LabBuildProgress.vue). It follows
// the end until one scrolls up to read, and Follow goes on. It is not a live region: a screen reader would read all of the code aloud. The slot is for what
// stands in its head.
const props = defineProps<{ steps: readonly LabBuildStep[]; code: string }>()
defineSlots<{ default?(): unknown }>()

/** Nearer to the end than this, in pixels, is at the end. */
const NEAR = 24
const pane = ref<HTMLElement | null>(null)
const following = ref(true)

/** The code stands after the step that wrote it. */
const written = computed(() => props.steps.map((s) => s.stage).lastIndexOf("writing") + 1)
const lineOf = (s: LabBuildStep) => `${formatClock(s.at)}  ${LAB_STAGES[s.stage]}${s.attempt > 1 ? ` · ${labAttempt(s.attempt)}` : ""}`

function toEnd() {
  following.value = true
  if (pane.value) pane.value.scrollTop = pane.value.scrollHeight
}
function look() {
  const p = pane.value
  if (p) following.value = p.scrollHeight - p.scrollTop - p.clientHeight < NEAR
}
watch(() => [props.steps.length, props.code], async () => {
  // Asked of the pane before the new text is in it: the browser tells of a scroll a moment late, and one made just now would be undone.
  look()
  if (!following.value) return
  await nextTick()
  toEnd()
})
onMounted(toEnd)
</script>

<template>
  <section class="min-w-0 rounded-[var(--radius-md)] border border-default bg-canvas" :aria-label="LAB_LOG" data-test="lab-terminal">
    <div class="flex h-9 items-center gap-2 border-b border-hairline pl-3 pr-2">
      <span class="flex-1 font-mono text-[length:var(--text-small)] text-muted">{{ LAB_LOG }}</span>
      <BaseButton v-if="!following" variant="ghost" size="sm" icon="arrow-down" data-test="lab-terminal-follow" @click="toEnd">{{ LAB_FOLLOW }}</BaseButton>
      <slot />
    </div>
    <div
      ref="pane" role="region" :aria-label="LAB_LOG_TEXT" tabindex="0" data-test="lab-terminal-text"
      class="max-h-[40dvh] overflow-auto overscroll-contain px-3 py-2 font-mono text-[length:var(--text-small)] leading-[1.6]" @scroll="look"
    >
      <p v-for="(step, i) in steps.slice(0, written)" :key="i" class="m-0 text-muted" data-test="lab-step">{{ lineOf(step) }}</p>
      <pre v-if="code" class="m-0 whitespace-pre-wrap font-mono text-primary [overflow-wrap:anywhere]" data-test="lab-terminal-code">{{ code }}</pre>
      <p v-for="(step, i) in steps.slice(written)" :key="i" class="m-0 text-muted" data-test="lab-step">{{ lineOf(step) }}</p>
    </div>
  </section>
</template>
