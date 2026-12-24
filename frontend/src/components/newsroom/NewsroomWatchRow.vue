<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import StatusTag from "../common/display/StatusTag.vue"
import { formatRelativeTime } from "../../utils/format/time"
import { compactInterval } from "../../utils/newsroom/interval"
import {
  checkLeftWords, ENDED_LABEL, FEED_ONLY_WORDS, PAUSE_LABEL, RESUME_LABEL, endedWords, lastFoundWords, WATCH_DELETE_LABEL, WATCH_MORE_LABEL, INTERVAL_OPTIONS, lastCheckedWords, lookingForWords, NEVER_CHECKED, PAUSED_LABEL, UNREAD_SOURCE_LABEL, RUN_NOW_LABEL, RUNNING_LABEL, RUNNING_WORDS, sendsToWords, WATCH_STATUS_TAG,
} from "../../constants/newsroom"
import type { NewsroomWatch } from "../../types/newsroom"
import type { OverflowMenuItem } from "../../types/ui"

// One followed watch: its name, where it reads, how often, where it tells you, and what its last check did. Check now and Edit are the everyday actions;
// Delete is rare and final, so it sits behind one ⋯ (the page asks before it deletes) instead of a red button a thumb can hit by mistake.
const props = defineProps<{ watch: NewsroomWatch; busy: boolean }>()
const emit = defineEmits<{ (e: "run"): void; (e: "switch", on: boolean): void; (e: "edit"): void; (e: "delete"): void }>()

const running = computed(() => props.watch.check?.running === true)
const sourceNames = computed(() => props.watch.sources.map((s) => s.label || s.target).join(", "))
const every = computed(() => {
  const short = compactInterval(props.watch.interval)
  return INTERVAL_OPTIONS.find((o) => o.value === short)?.label ?? short
})
const menu = computed<OverflowMenuItem[]>(() => [
  { id: "switch", label: props.watch.enabled ? PAUSE_LABEL : RESUME_LABEL, disabled: props.busy, dataTest: "watch-switch" },
  { id: "delete", separated: true, label: WATCH_DELETE_LABEL, danger: true, disabled: props.busy, dataTest: "watch-delete" },
])
const pick = (id: string) => (id === "switch" ? emit("switch", !props.watch.enabled) : emit("delete"))
const coverage = computed(() => checkLeftWords(props.watch.last_coverage))
const tag = computed(() => (props.watch.last_status ? WATCH_STATUS_TAG[props.watch.last_status] : null))
</script>

<template>
  <div class="flex min-w-0 flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="m-0 min-w-0 break-words text-[length:var(--text-body)] font-medium text-primary">{{ watch.name }}</h3>
      <StatusTag v-if="!watch.enabled" state="neutral" :label="watch.ended ? ENDED_LABEL : PAUSED_LABEL" />
      <StatusTag v-else-if="tag" :state="tag.state" :label="tag.label" />
    </div>
    <p class="m-0 break-words text-[length:var(--text-small)] text-muted">{{ sourceNames }}</p>
    <p v-if="watch.look_for" class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ lookingForWords(watch.look_for) }}</p>
    <p class="m-0 text-[length:var(--text-small)] text-faint">
      {{ every }} · {{ watch.channel ? sendsToWords(watch.channel) : FEED_ONLY_WORDS }} ·
      {{ watch.last_run ? lastCheckedWords(formatRelativeTime(watch.last_run)) : NEVER_CHECKED }}<template v-if="watch.last_found"> · {{ lastFoundWords(formatRelativeTime(watch.last_found)) }}</template>
    </p>
    <p v-if="!watch.enabled && watch.ended" class="m-0 text-[length:var(--text-small)] text-muted" data-test="watch-ended">{{ endedWords(formatRelativeTime(watch.ended)) }}</p>
    <div v-if="watch.last_problems?.length" role="status" class="flex min-w-0 flex-col items-start gap-1" data-test="watch-problems">
      <StatusTag state="error" :label="UNREAD_SOURCE_LABEL" />
      <p v-for="p in watch.last_problems" :key="p" class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ p }}</p>
    </div>
    <p v-if="coverage.length" class="m-0 break-words text-[length:var(--text-small)] text-faint" data-test="watch-coverage">{{ coverage.join(" · ") }}</p>
    <p v-if="watch.last_detail" class="m-0 break-words text-[length:var(--text-small)] text-faint">{{ watch.last_detail }}</p>
    <p v-if="running" role="status" class="m-0 text-[length:var(--text-small)] text-secondary">{{ RUNNING_WORDS }}</p>
    <div class="flex flex-wrap gap-2">
      <BaseButton v-if="watch.enabled" variant="secondary" size="sm" :loading="running" :disabled="busy || running" @click="emit('run')">{{ running ? RUNNING_LABEL : RUN_NOW_LABEL }}</BaseButton>
      <BaseButton v-else variant="secondary" size="sm" :disabled="busy" data-test="watch-resume" @click="emit('switch', true)">{{ RESUME_LABEL }}</BaseButton>
      <BaseButton variant="secondary" size="sm" :disabled="busy" @click="emit('edit')">Edit</BaseButton>
      <OverflowMenu :label="WATCH_MORE_LABEL" :items="menu" data-test="watch-more" width="sm:w-[200px]" @select="pick" />
    </div>
  </div>
</template>
