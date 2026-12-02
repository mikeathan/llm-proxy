<script setup lang="ts">
import type { NextStep } from '../../../types/setup'

// What to do next, under the last answer: at most three chips the server wrote from the model's checked picks (never the model's words,
// ADR-0095). A tap puts the step's sentence in the message box, as a capability line on the home screen does; the owner reads it and
// presses Enter.
defineProps<{ steps: NextStep[] }>()
const emit = defineEmits<{ use: [text: string] }>()
</script>

<template>
  <nav class="next-steps" aria-label="Next steps" data-test="next-steps">
    <span class="next-lead" aria-hidden="true">Next</span>
    <button
      v-for="step in steps"
      :key="step.prompt"
      type="button"
      class="next-chip"
      data-test="next-step"
      :title="step.prompt"
      @click="emit('use', step.prompt)"
    >{{ step.label }}</button>
  </nav>
</template>

<style scoped>
.next-steps { @apply flex w-full flex-wrap items-center gap-2; }
.next-lead { @apply font-mono text-[length:var(--text-micro)] uppercase tracking-wider text-muted; }
/* A finger-sized chip on a phone, a compact one where there is a pointer. */
.next-chip { @apply min-h-11 rounded-full border border-strong px-3 text-[length:var(--text-small)] text-secondary hover:text-primary focus-visible:outline-none focus-visible:ring-2 sm:min-h-8; }
</style>
