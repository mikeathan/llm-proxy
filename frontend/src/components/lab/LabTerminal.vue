<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { BUILD_STAGES } from "../../constants/drafts"
import { LAB_COLLAPSE, LAB_EXPAND, LAB_FOLLOW, LAB_SECOND_TRY, LAB_TERMINAL, LAB_TERMINAL_TEXT } from "../../constants/lab"
import { formatClock } from "../../utils/format/time"
import type { LabBuildStep } from "../../types/lab"

// A running build as a terminal: the steps it reached and the code the model writes, as text. It is a strip of its last lines until it is expanded, so that
// what the page is about stays in view, above all on a phone; the strip does not scroll, so a finger on it moves the page. Expanded it follows the end until
// one scrolls up to read, and Follow goes on. It is not a live region: a screen reader would read all of the code aloud.
const props = defineProps<{ steps: readonly LabBuildStep[]; code: string }>()

/** Nearer to the end than this, in pixels, is at the end. */
const NEAR = 24
const pane = ref<HTMLElement | null>(null)
const expanded = ref(false)
const following = ref(true)

/** The code stands after the step that wrote it. */
const written = computed(() => props.steps.map((s) => s.stage).lastIndexOf("writing") + 1)
const lineOf = (s: LabBuildStep) => `${formatClock(s.at)}  ${BUILD_STAGES[s.stage]}${s.attempt > 1 ? ` · ${LAB_SECOND_TRY}` : ""}`

function toEnd() {
  following.value = true
  if (pane.value) pane.value.scrollTop = pane.value.scrollHeight
}
function scrolled() {
  const p = pane.value
  if (p && expanded.value) following.value = p.scrollHeight - p.scrollTop - p.clientHeight < NEAR
}
async function toggle() {
  expanded.value = !expanded.value
  await nextTick()
  toEnd()
}
watch(() => [props.steps.length, props.code], async () => {
  if (!following.value) return
  await nextTick()
  toEnd()
})
onMounted(toEnd)
</script>

<template>
  <section class="min-w-0 rounded-[var(--radius-md)] border border-default bg-canvas" :aria-label="LAB_TERMINAL" data-test="lab-terminal">
    <div class="flex items-center gap-2 border-b border-hairline pl-3">
      <span class="flex-1 font-mono text-[length:var(--text-small)] text-muted">{{ LAB_TERMINAL }}</span>
      <BaseButton v-if="!following" variant="ghost" size="sm" icon="arrow-down" data-test="lab-terminal-follow" @click="toEnd">{{ LAB_FOLLOW }}</BaseButton>
      <BaseButton variant="ghost" size="sm" :icon="expanded ? 'chevron-up' : 'chevron-down'" :aria-expanded="expanded" data-test="lab-terminal-expand" @click="toggle">{{ expanded ? LAB_COLLAPSE : LAB_EXPAND }}</BaseButton>
    </div>
    <div
      ref="pane" role="region" :aria-label="LAB_TERMINAL_TEXT" :tabindex="expanded ? 0 : undefined" data-test="lab-terminal-text"
      :class="['px-3 font-mono text-[length:var(--text-small)] leading-[1.6]', expanded ? 'h-[60dvh] overflow-auto overscroll-contain py-2' : 'my-2 h-[4.8em] overflow-hidden']"
      @scroll="scrolled"
    >
      <p v-for="(step, i) in steps.slice(0, written)" :key="i" class="m-0 text-muted" data-test="lab-step">{{ lineOf(step) }}</p>
      <pre v-if="code" class="m-0 whitespace-pre-wrap font-mono text-primary [overflow-wrap:anywhere]" data-test="lab-terminal-code">{{ code }}</pre>
      <p v-for="(step, i) in steps.slice(written)" :key="i" class="m-0 text-muted" data-test="lab-step">{{ lineOf(step) }}</p>
    </div>
  </section>
</template>
