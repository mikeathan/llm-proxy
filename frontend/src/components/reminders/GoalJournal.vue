<script setup lang="ts">
import { computed } from "vue"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { GOAL_ENTRY_LABEL, GOAL_JOURNAL_EMPTY, GOAL_PROGRESS_LABEL } from "../../constants/goals"
import type { GoalEntry } from "../../types/goals"

// A goal's notes, newest first: what each check did and found, the owner's own words, and the changes of state. The summaries are the assistant's text
// shown as plain text, never as markup.
const props = defineProps<{ entries: GoalEntry[] }>()
const newestFirst = computed(() => [...props.entries].reverse())
</script>

<template>
  <p v-if="!entries.length" class="m-0 text-[length:var(--text-small)] text-faint" data-test="goal-journal-empty">{{ GOAL_JOURNAL_EMPTY }}</p>
  <ol v-else class="m-0 flex list-none flex-col gap-3 p-0" aria-label="Notes" data-test="goal-journal">
    <li v-for="(e, i) in newestFirst" :key="`${e.at}-${i}`" class="flex flex-col gap-0.5 border-l-2 border-hairline pl-3" data-test="goal-entry">
      <p class="m-0 flex flex-wrap items-baseline gap-x-2 font-mono text-[length:var(--text-small)] text-muted">
        <span :class="e.kind === 'steer' ? 'text-primary' : ''">{{ GOAL_ENTRY_LABEL[e.kind] }}</span>
        <span :title="formatAbsoluteTime(e.at)">{{ formatRelativeTime(e.at) }}</span>
        <span v-if="e.progress && e.progress !== 'none'" class="text-faint">· {{ GOAL_PROGRESS_LABEL[e.progress] }}</span>
      </p>
      <p class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ e.summary }}</p>
      <ul v-if="e.findings?.length" class="m-0 list-disc pl-5 text-[length:var(--text-small)] text-secondary">
        <li v-for="f in e.findings" :key="f" class="break-words">{{ f }}</li>
      </ul>
    </li>
  </ol>
</template>
