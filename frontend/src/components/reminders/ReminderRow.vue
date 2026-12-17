<script setup lang="ts">
import { computed } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SnoozeSelect from "./SnoozeSelect.vue"
import { formatRelativeTime } from "../../utils/format/time"
import { channelName } from "../../utils/reminders/channels"
import { reminderEnds, reminderRepeat, reminderWhen } from "../../utils/reminders/present"
import { REMINDER_OUTCOME_TAG, REMINDER_PAUSED_TAG } from "../../constants/reminders"
import type { ReminderItem } from "../../types/reminders"

// One reminder in a list, with the actions that fit its state: upcoming ones can
// be edited, deleted and (when repeating) paused, resumed or skipped; finished ones
// (sent, missed, failed) can be rescheduled or deleted. From `sm` up two columns, the text and then the status with the actions (right-aligned), so the
// status and the actions end at the same place on every row however long the message is; on a phone they go under the text.

// `readonly` shows the row without actions (the Overview summary).
const props = defineProps<{ reminder: ReminderItem; readonly?: boolean }>()
const emit = defineEmits<{
  (e: "edit"): void
  (e: "delete"): void
  (e: "pause"): void
  (e: "resume"): void
  (e: "skip"): void
  (e: "reschedule"): void
  (e: "snooze", minutes: number): void
}>()

const r = computed(() => props.reminder)
const finished = computed(() => r.value.status in REMINDER_OUTCOME_TAG)
const paused = computed(() => r.value.status === "paused")
const repeating = computed(() => Boolean(r.value.cron))
const tag = computed(() => (paused.value ? REMINDER_PAUSED_TAG : REMINDER_OUTCOME_TAG[r.value.status]))
const label = (what: string) => `${what}: ${r.value.message}`
// A snooze pushes the next time later; a paused reminder has none to push, so it is offered only on a scheduled one.
const snoozable = computed(() => r.value.status === "scheduled")
</script>

<template>
  <div class="grid grid-cols-1 sm:grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-2" data-test="reminder-row">
    <div class="min-w-0">
      <p :class="['m-0 break-words', finished ? 'text-muted' : 'text-primary']">{{ r.message }}</p>
      <p class="m-0 font-mono text-[length:var(--text-small)]" :class="finished || paused ? 'text-faint' : 'text-muted'">
        <template v-if="!finished"><span :title="reminderWhen(r)">{{ formatRelativeTime(r.fire_at) }}</span> · </template>
        {{ reminderWhen(r) }} · <span class="whitespace-nowrap">{{ channelName(r.channel) }}</span>
        <template v-if="repeating"> · {{ reminderRepeat(r) }}<template v-if="r.until">, {{ reminderEnds(r) }}</template></template>
      </p>
      <p v-if="r.last_error" class="m-0 font-mono text-[length:var(--text-small)] text-state-error">{{ r.last_error }}</p>
    </div>
    <div class="flex flex-wrap items-center gap-1 sm:justify-end">
      <StatusTag v-if="tag" v-bind="tag" class="mr-1" />
      <template v-if="readonly"></template>
      <template v-else-if="finished">
        <BaseButton variant="ghost" size="sm" icon="refresh" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label('Reschedule reminder')" @click="$emit('reschedule')" />
      </template>
      <template v-else>
        <SnoozeSelect v-if="snoozable" :label="label('Snooze reminder')" data-test="reminder-snooze" @snooze="emit('snooze', $event)" />
        <BaseButton v-if="repeating && !paused" variant="ghost" size="sm" icon="pause" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label('Pause reminder')" @click="$emit('pause')" />
        <BaseButton v-if="paused" variant="ghost" size="sm" icon="play" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label('Resume reminder')" @click="$emit('resume')" />
        <BaseButton v-if="repeating && !paused" variant="ghost" size="sm" icon="skip" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label('Skip next occurrence')" @click="$emit('skip')" />
        <BaseButton variant="ghost" size="sm" icon="edit" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label('Edit reminder')" @click="$emit('edit')" />
      </template>
      <BaseButton v-if="!readonly" variant="ghost" size="sm" icon="trash" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="label('Delete reminder')" @click="$emit('delete')" />
    </div>
  </div>
</template>
