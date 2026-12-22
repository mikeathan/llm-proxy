<script setup lang="ts">
import Icon from '../../icons/Icon.vue'
import { shownSentence } from '../../../utils/capabilities'
import type { CapabilityIdea } from '../../../types/capabilities'

// One example: its title, and the sentence it puts in the message box. Plain text on the page, no box around it (the owner found boxes too noisy, ADR-0101). `brief` keeps the sentence to
// one line, for the new chat, which has to fit a small laptop without scrolling.
defineProps<{ idea: CapabilityIdea; icon?: string; brief?: boolean }>()
const emit = defineEmits<{ use: [text: string, tool?: string] }>()
const TOOL_PREFIX = 'propose_'
// Only a draft tool is named along with the sentence, as for a line (CapabilityItems).
const pick = (i: CapabilityIdea) => (i.tool?.startsWith(TOOL_PREFIX) ? emit('use', i.say, i.tool) : emit('use', i.say))
</script>

<template>
  <button
    type="button"
    class="flex w-full min-w-0 items-start gap-3 rounded-[var(--radius-md)] px-2 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
    :title="idea.say.trim()" data-test="capability-idea" @click="pick(idea)"
  >
    <Icon v-if="icon" :name="icon" size="sm" class-name="mt-0.5 flex-none text-faint" />
    <span class="flex min-w-0 flex-col gap-0.5">
      <span class="text-[length:var(--text-body)] text-primary">{{ idea.title }}</span>
      <span :class="['text-[length:var(--text-small)] text-muted', brief ? 'truncate' : 'line-clamp-2']">{{ shownSentence(idea.say) }}</span>
    </span>
  </button>
</template>
