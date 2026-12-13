<script setup lang="ts">
import { computed, ref, useId } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import GoalJournal from "./GoalJournal.vue"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { goalCue, goalLimits } from "../../utils/reminders/goals"
import {
  GOAL_ACTIONS, GOAL_ACTION_LABEL, GOAL_ANSWER_LABEL, GOAL_DETAILS, GOAL_HIDE_DETAILS, GOAL_STATUS_TAG, GOAL_STEERABLE, GOAL_STEER_HINT, GOAL_STEER_LABEL,
  GOAL_STEER_MAX, GOAL_STEER_SEND,
} from "../../constants/goals"
import type { GoalAction, GoalItem } from "../../types/goals"

// One goal: its name and state, the one line that says what it is doing or waiting for, its newest note, and the buttons its state allows. A goal that
// asks a question has the answer box right here; everything else (the owner's words, the success check, the limits, the notes) is under Details,
// which is read when it is first opened. The buttons only ask: the page decides (a confirm for giving up) and the server refuses any other move.
const props = defineProps<{ item: GoalItem; detail?: GoalItem; busy?: boolean }>()
const emit = defineEmits<{ (e: "act", action: GoalAction): void; (e: "steer", text: string): void; (e: "open"): void }>()

const open = ref(false)
const regionId = useId()
const answer = ref("")
const steerText = ref("")

const tag = computed(() => GOAL_STATUS_TAG[props.item.status])
const asking = computed(() => props.item.status === "waiting_for_you" && Boolean(props.item.question))
// A goal that asks a question waits for the answer, not for a verdict: "It is done" and "Not yet" answer a goal that says it is finished.
const actions = computed(() => (asking.value ? { ...GOAL_ACTIONS[props.item.status], main: [] } : GOAL_ACTIONS[props.item.status]))
const steerable = computed(() => GOAL_STEERABLE.includes(props.item.status))
const shown = computed(() => props.detail ?? props.item)
const label = (what: string) => `${what}: ${props.item.title}`
const buttonVariant = (a: GoalAction) => (a === "approve" || a === "confirm" || a === "resume" ? "primary" : "secondary")

function toggle() {
  open.value = !open.value
  if (open.value) emit("open")
}
function send(text: string, clear: () => void) {
  const value = text.trim()
  if (!value) return
  emit("steer", value)
  clear()
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-2" data-test="goal-row">
    <div class="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
      <p class="m-0 min-w-0 break-words font-medium text-primary" data-test="goal-title">{{ item.title }}</p>
      <StatusTag v-bind="tag" />
    </div>
    <p class="m-0 text-[length:var(--text-small)] text-muted" data-test="goal-cue">{{ goalCue(item) }}</p>

    <p v-if="asking" class="m-0 break-words border-l-2 border-state-running pl-3 text-secondary" data-test="goal-question">{{ item.question }}</p>
    <form v-if="asking" class="flex flex-col gap-2 sm:flex-row sm:items-start" @submit.prevent="send(answer, () => (answer = ''))">
      <textarea v-model="answer" rows="2" :maxlength="GOAL_STEER_MAX" :aria-label="label(GOAL_ANSWER_LABEL)" class="form-control min-h-11 flex-1" data-test="goal-answer"></textarea>
      <BaseButton type="submit" size="sm" class-name="max-sm:!h-11" :disabled="busy || !answer.trim()">{{ GOAL_STEER_SEND }}</BaseButton>
    </form>

    <p v-if="item.last" class="m-0 line-clamp-3 break-words text-[length:var(--text-small)] text-secondary" data-test="goal-last">
      <span class="font-mono text-faint" :title="formatAbsoluteTime(item.last.at)">{{ formatRelativeTime(item.last.at) }}</span> · {{ item.last.summary }}
    </p>

    <div class="flex flex-wrap items-center gap-2">
      <BaseButton
        v-for="a in actions.main"
        :key="a"
        :variant="buttonVariant(a)"
        size="sm"
        class-name="max-sm:!h-11"
        :disabled="busy"
        :aria-label="label(GOAL_ACTION_LABEL[a])"
        :data-test="`goal-${a}`"
        @click="emit('act', a)"
      >{{ GOAL_ACTION_LABEL[a] }}</BaseButton>
      <button
        type="button"
        class="inline-flex min-h-8 items-center gap-1 px-1 max-sm:min-h-11 font-mono text-[length:var(--text-small)] text-muted hover:text-primary focus-visible:outline-none focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11"
        :aria-expanded="open"
        :aria-controls="regionId"
        data-test="goal-details-toggle"
        @click="toggle"
      >
        {{ open ? GOAL_HIDE_DETAILS : GOAL_DETAILS }}
        <Icon name="chevron-down" size="xs" :class-name="open ? 'rotate-180' : ''" />
      </button>
    </div>

    <div v-if="open" :id="regionId" class="flex flex-col gap-4 rounded-[var(--radius-md)] bg-canvas p-3" data-test="goal-details">
      <dl class="m-0 flex flex-col gap-2 text-[length:var(--text-small)]">
        <div><dt class="font-mono text-faint">Goal</dt><dd class="m-0 whitespace-pre-line break-words text-secondary">{{ shown.outcome }}</dd></div>
        <div v-if="shown.success_check"><dt class="font-mono text-faint">Done when</dt><dd class="m-0 whitespace-pre-line break-words text-secondary">{{ shown.success_check }}</dd></div>
        <div v-if="shown.constraints"><dt class="font-mono text-faint">Limits</dt><dd class="m-0 whitespace-pre-line break-words text-secondary">{{ shown.constraints }}</dd></div>
        <div><dt class="font-mono text-faint">Schedule</dt><dd class="m-0 text-secondary">{{ goalLimits(shown) }}</dd></div>
      </dl>

      <form v-if="steerable && !asking" class="flex flex-col gap-1.5" @submit.prevent="send(steerText, () => (steerText = ''))">
        <label :for="`${regionId}-steer`" class="text-[length:var(--text-small)] font-medium text-secondary">{{ GOAL_STEER_LABEL }}</label>
        <div class="flex flex-col gap-2 sm:flex-row sm:items-start">
          <textarea :id="`${regionId}-steer`" v-model="steerText" rows="2" :maxlength="GOAL_STEER_MAX" class="form-control min-h-11 flex-1" data-test="goal-steer"></textarea>
          <BaseButton type="submit" size="sm" variant="secondary" class-name="max-sm:!h-11" :disabled="busy || !steerText.trim()">{{ GOAL_STEER_SEND }}</BaseButton>
        </div>
        <p class="m-0 text-[length:var(--text-small)] text-faint">{{ GOAL_STEER_HINT }}</p>
      </form>

      <GoalJournal :entries="shown.journal ?? []" />

      <div v-if="actions.more.length" class="flex flex-wrap gap-2">
        <BaseButton
          v-for="a in actions.more"
          :key="a"
          variant="danger"
          size="sm"
          class-name="max-sm:!h-11"
          :disabled="busy"
          :aria-label="label(GOAL_ACTION_LABEL[a])"
          :data-test="`goal-${a}`"
          @click="emit('act', a)"
        >{{ GOAL_ACTION_LABEL[a] }}</BaseButton>
      </div>
    </div>
  </div>
</template>
