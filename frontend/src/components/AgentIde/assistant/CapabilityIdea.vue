<script setup lang="ts">
import { ideaPick, shownSentence } from '../../../utils/capabilities'
import type { CapabilityIdea } from '../../../types/capabilities'

// One example: its title, and the sentence it puts in the message box. Plain text on the page, no box around it (the owner found boxes too noisy, ADR-0101).
defineProps<{ idea: CapabilityIdea }>()
const emit = defineEmits<{ use: [text: string, tool?: string] }>()
</script>

<template>
  <button
    type="button"
    class="flex w-full min-w-0 items-start gap-3 rounded-[var(--radius-md)] px-2 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
    :title="idea.say.trim()" data-test="capability-idea" @click="emit('use', ...ideaPick(idea))"
  >
    <span class="flex min-w-0 flex-col gap-0.5">
      <span class="text-[length:var(--text-body)] font-medium text-primary">{{ idea.title }}</span>
      <span class="line-clamp-2 text-[length:var(--text-small)] text-muted">{{ shownSentence(idea.say) }}</span>
    </span>
  </button>
</template>
