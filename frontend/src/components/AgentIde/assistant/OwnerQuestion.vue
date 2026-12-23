<script setup lang="ts">
import type { OwnerQuestion } from '../../../types/message'

// The assistant's question in the place of its answer, one button per choice. A press sends that choice as the owner's next message; typing
// an answer works as always. Once the conversation has moved on, only the question stays. The words are the model's: drawn as text only.
defineProps<{ ask: OwnerQuestion; open: boolean }>()
const emit = defineEmits<{ choose: [choice: string] }>()
</script>

<template>
  <section class="owner-question" :class="{ 'is-open': open }" aria-label="Question from the assistant" data-test="owner-question">
    <p class="owner-question-text">{{ ask.question }}</p>
    <template v-if="open">
      <button v-for="choice in ask.choices" :key="choice" type="button" class="owner-choice" data-test="owner-choice" @click="emit('choose', choice)">{{ choice }}</button>
      <p class="owner-question-hint">Or type your own answer below.</p>
    </template>
  </section>
</template>

<style scoped>
.owner-question { @apply flex min-w-0 flex-col gap-2 rounded-[var(--radius-md)] border border-hairline bg-surface p-3.5 text-[15px]; max-width: var(--chat-measure, none); }
.owner-question.is-open { @apply border-strong; }
.owner-question p { @apply m-0; }
.owner-question-text { @apply break-words text-secondary; }
.is-open .owner-question-text { @apply mb-1 font-semibold text-primary; }
.owner-choice { @apply min-h-11 w-full break-words rounded-[var(--radius-md)] border border-control bg-transparent px-3.5 py-2 text-left text-primary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2; cursor: pointer; }
.owner-question-hint { @apply mt-1 text-[length:var(--text-small)] text-muted; }
</style>
