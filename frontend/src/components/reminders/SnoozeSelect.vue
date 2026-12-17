<script setup lang="ts">
import { REMINDER_SNOOZE_CHOICES, REMINDER_SNOOZE_PROMPT } from "../../constants/reminders"

// The Snooze… box of a reminder or a follow-up row. The choice is an action, not a setting: it emits the minutes and the box goes back to
// its prompt.
defineProps<{ label: string; disabled?: boolean }>()
const emit = defineEmits<{ (e: "snooze", minutes: number): void }>()

function snoozeBy(e: Event) {
  const el = e.target as HTMLSelectElement
  const minutes = Number(el.value)
  el.value = ""
  if (minutes) emit("snooze", minutes)
}
</script>

<template>
  <select class="snooze-select" :aria-label="label" :disabled="disabled" @change="snoozeBy">
    <option value="">{{ REMINDER_SNOOZE_PROMPT }}</option>
    <option v-for="c in REMINDER_SNOOZE_CHOICES" :key="c.minutes" :value="c.minutes">{{ c.label }}</option>
  </select>
</template>

<style scoped>
.snooze-select { @apply min-h-8 rounded-[var(--radius-md)] border border-hairline bg-surface px-2 font-mono text-[length:var(--text-small)] text-muted hover:text-secondary disabled:opacity-50; }
@media (pointer: coarse) { .snooze-select { @apply min-h-11; } }
</style>
