<script setup lang="ts">
import { computed } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { FOLLOWUP_CANCEL, FOLLOWUP_KIND_CUE, FOLLOWUP_TAG, REMINDER_SNOOZE_CHOICES, REMINDER_SNOOZE_PROMPT } from "../../constants/reminders"
import type { FollowUpItem } from "../../types/followups"

// One follow-up: the assistant's note, when it comes due (or ran), and what it found. A waiting one can be snoozed or cancelled; there is nothing to
// edit, because the note is the assistant's own and was written for one chat's access.
// `readonly` shows the row without actions (the dashboard card, which shows and links, ADR-0064).
const props = defineProps<{ item: FollowUpItem; readonly?: boolean }>()
const emit = defineEmits<{ (e: "cancel"): void; (e: "snooze", minutes: number): void }>()

const waiting = computed(() => props.item.status === "open")
const tag = computed(() => FOLLOWUP_TAG[props.item.status])
const when = computed(() => (waiting.value ? formatRelativeTime(props.item.due_at) : formatAbsoluteTime(props.item.finished_at ?? props.item.due_at)))
const label = (what: string) => `${what}: ${props.item.task}`
// The choice is an action, not a setting: the box goes back to its prompt after it is taken.
function snoozeBy(e: Event) {
  const el = e.target as HTMLSelectElement
  const minutes = Number(el.value)
  el.value = ""
  if (minutes) emit("snooze", minutes)
}
</script>

<template>
  <div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2" data-test="followup-row">
    <div class="min-w-0">
      <p :class="['m-0 break-words', waiting ? 'text-primary' : 'text-muted']">{{ item.task }}</p>
      <p class="m-0 font-mono text-[length:var(--text-small)] text-muted">
        <template v-if="readonly"><span data-test="followup-kind">{{ FOLLOWUP_KIND_CUE }}</span> · </template><span :title="formatAbsoluteTime(item.due_at)">{{ when }}</span>
      </p>
      <p v-if="item.result" class="m-0 line-clamp-4 whitespace-pre-line break-words text-[length:var(--text-small)] text-secondary" data-test="followup-result">{{ item.result }}</p>
      <p v-else-if="item.note" class="m-0 line-clamp-2 break-words font-mono text-[length:var(--text-small)] text-faint" :title="item.note" data-test="followup-note">{{ item.note }}</p>
    </div>
    <div class="flex items-center gap-1">
      <StatusTag v-bind="tag" class="mr-1" />
      <template v-if="waiting && !readonly">
        <select class="followup-snooze" data-test="followup-snooze" :aria-label="label('Snooze follow-up')" @change="snoozeBy">
          <option value="">{{ REMINDER_SNOOZE_PROMPT }}</option>
          <option v-for="c in REMINDER_SNOOZE_CHOICES" :key="c.minutes" :value="c.minutes">{{ c.label }}</option>
        </select>
        <BaseButton variant="ghost" size="sm" icon="trash" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label(FOLLOWUP_CANCEL)" data-test="followup-cancel" @click="emit('cancel')" />
      </template>
    </div>
  </div>
</template>

<style scoped>
.followup-snooze { @apply min-h-8 rounded-[var(--radius-md)] border border-hairline bg-surface px-2 font-mono text-[length:var(--text-small)] text-muted hover:text-secondary; }
@media (pointer: coarse) { .followup-snooze { @apply min-h-11; } }
</style>
