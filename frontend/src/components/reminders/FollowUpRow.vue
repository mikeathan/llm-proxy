<script setup lang="ts">
import { computed, ref } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import MarkdownViewer from "../common/display/MarkdownViewer.vue"
import SnoozeSelect from "./SnoozeSelect.vue"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import {
  FOLLOWUP_CANCEL, FOLLOWUP_DELETE, FOLLOWUP_FOLD_CHARS, FOLLOWUP_KIND_CUE, FOLLOWUP_SHOW_LESS, FOLLOWUP_SHOW_MORE, FOLLOWUP_TAG,
} from "../../constants/reminders"
import type { FollowUpItem } from "../../types/followups"

// One follow-up: when it comes due (or ran), the assistant's note, and what it found. A waiting one can be snoozed or cancelled; one that
// ended can be deleted. There is nothing to edit, because the note is the assistant's own and was written for one chat's access.
// From `sm` up the row is two columns, the text and then the status with the actions, so the status sits at the same place on every row however long
// the text is. The note is a prompt the model wrote, not a title: it is drawn small and folded to two lines, and the answer (model-written
// markdown, drawn through the one safe path) to a few; Show more opens both.
// `readonly` shows the row without actions (the dashboard card, which shows and links, ADR-0064). `busy` holds the actions while a change
// to this follow-up is on its way.
const props = defineProps<{ item: FollowUpItem; readonly?: boolean; busy?: boolean }>()
const emit = defineEmits<{ (e: "cancel"): void; (e: "snooze", minutes: number): void; (e: "delete"): void }>()

const waiting = computed(() => props.item.status === "open")
const ended = computed(() => props.item.status !== "open" && props.item.status !== "running")
const tag = computed(() => FOLLOWUP_TAG[props.item.status])
const when = computed(() => (waiting.value ? formatRelativeTime(props.item.due_at) : formatAbsoluteTime(props.item.finished_at ?? props.item.due_at)))
const label = (what: string) => `${what}: ${props.item.task}`
const foldable = computed(() => props.item.task.length > FOLLOWUP_FOLD_CHARS || (props.item.result ?? "").length > FOLLOWUP_FOLD_CHARS)
const open = ref(false)
const folded = computed(() => foldable.value && !open.value)
</script>

<template>
  <div class="grid grid-cols-1 sm:grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-1" data-test="followup-row">
    <div class="flex min-w-0 flex-col gap-1">
      <p class="m-0 font-mono text-[length:var(--text-micro)] text-faint">
        <template v-if="readonly"><span data-test="followup-kind">{{ FOLLOWUP_KIND_CUE }}</span> · </template><span :title="formatAbsoluteTime(item.due_at)">{{ when }}</span>
      </p>
      <p :class="['m-0 break-words text-[length:var(--text-small)]', waiting ? 'text-primary' : 'text-secondary', folded ? 'line-clamp-2' : '']" :title="folded ? item.task : undefined" data-test="followup-task">{{ item.task }}</p>
      <div v-if="item.result" :class="['followup-result', folded ? 'followup-folded' : '']" data-test="followup-result">
        <MarkdownViewer :content="item.result" variant="compact" />
      </div>
      <p v-else-if="item.note" class="m-0 line-clamp-2 break-words font-mono text-[length:var(--text-small)] text-faint" :title="item.note" data-test="followup-note">{{ item.note }}</p>
      <button
        v-if="foldable" type="button" class="self-start rounded-[var(--radius-sm)] text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
        :aria-expanded="open" data-test="followup-more" @click="open = !open"
      >{{ open ? FOLLOWUP_SHOW_LESS : FOLLOWUP_SHOW_MORE }}</button>
    </div>
    <div class="flex flex-wrap items-center gap-1 sm:justify-end">
      <StatusTag v-bind="tag" class="mr-1" />
      <template v-if="!readonly && waiting">
        <SnoozeSelect :label="label('Snooze follow-up')" :disabled="busy" data-test="followup-snooze" @snooze="emit('snooze', $event)" />
        <BaseButton variant="ghost" size="sm" icon="close" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :disabled="busy" :label="label(FOLLOWUP_CANCEL)" data-test="followup-cancel" @click="emit('cancel')" />
      </template>
      <BaseButton v-else-if="!readonly && ended" variant="ghost" size="sm" icon="trash" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :disabled="busy" :label="label(FOLLOWUP_DELETE)" data-test="followup-delete" @click="emit('delete')" />
    </div>
  </div>
</template>

<style scoped>
.followup-result { @apply text-[length:var(--text-small)]; }
/* A folded answer shows its first few lines and fades out; Show more opens the whole of it. */
.followup-folded { @apply max-h-20 overflow-hidden; mask-image: linear-gradient(to bottom, black 60%, transparent); }
</style>
