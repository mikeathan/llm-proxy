<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import StatusTag from "../common/display/StatusTag.vue"
import Callout from "../common/feedback/Callout.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import ModelTuneGoals from "./ModelTuneGoals.vue"
import ModelTuneResults from "./ModelTuneResults.vue"
import { useModelTune } from "../../composables/models/useModelTune"
import { argsDifference, busiest, cardFreeText, changeText, isOutdatedTune, limitText, sameArgs, speedNowText, speedThenText, spentText, timeText, tuneChoices } from "../../domain/modelTune"
import { formatMegabytes, formatPercent, formatTokenCount } from "../../utils/format/units"
import {
  TUNE_AGAIN, TUNE_AGAIN_NOTE, TUNE_AS_NOW, TUNE_BACK, TUNE_BACK_HINT, TUNE_BUSY_NOTE, TUNE_BUSY_TITLE, TUNE_FASTER_TITLE, TUNE_FREER_TITLE, TUNE_INTRO, TUNE_KEEP_FREE, TUNE_KEEP_FREE_LABEL, TUNE_KEEP_FREE_NONE, TUNE_KEEP_FREE_NOTE, TUNE_KINDS, TUNE_KIND_LABEL, TUNE_KIND_NOTES, TUNE_LIMITS, TUNE_LIMIT_LABEL, TUNE_LIMIT_NOTE, TUNE_LOADING, TUNE_NEVER, TUNE_NOTHING_BETTER, TUNE_SAVE, TUNE_SAVE_NEXT, TUNE_START, TUNE_STATE_LABELS,
  TUNE_STATE_TAGS, TUNE_STEP_WORDS, TUNE_STOP, TUNE_TITLE, TUNE_UNREAD, TUNE_UNTESTED, TUNE_USE, TUNE_WORKING_TITLE,
} from "../../constants/modelTune"
import type { ArgsChoice, TuneKind } from "../../types/modelTune"

// The tune of a saved local model: the owner starts a quick or a full one, sees what it found, and may put that in the editor. It
// saves nothing itself: it asks the editor to, when the owner presses Save here.
const props = defineProps<{ model: string; saveDisabled?: boolean; saving?: boolean }>()
const emit = defineEmits<{ (e: "use", choice: ArgsChoice): void; (e: "save"): void }>()

const { view, loadError, actionError, busy, active, start, stop } = useModelTune(props.model)
const open = ref(false)
const kind = ref<TuneKind>("quick")
const chosenLimit = ref<number | null>(null)
const chosenKeepFree = ref<number | null>(null)
const taken = ref(false)

const tune = computed(() => view.value?.tune ?? null)
const preset = computed(() => tune.value?.preset ?? null)
const limit = computed(() => (kind.value === "quick" ? view.value?.quick_limit_minutes : (chosenLimit.value ?? view.value?.default_limit_minutes)) ?? 0)
const limits = TUNE_LIMITS.map((m) => ({ value: String(m), label: limitText(m) }))
// A last tune without a limit starts from the usual one: tunes from before the choice existed read as no limit too.
const keepFree = computed(() => chosenKeepFree.value ?? (tune.value?.keep_free_mb || view.value?.default_keep_free_mb) ?? 0)
const keepFreeOptions = computed(() => [...new Set([...TUNE_KEEP_FREE, keepFree.value])].sort((a, b) => a - b).map((mb) => ({ value: String(mb), label: mb ? formatMegabytes(mb) : TUNE_KEEP_FREE_NONE })))
function begin(again = false) {
  taken.value = false
  return start({ kind: kind.value, keep_free_mb: keepFree.value, ...(kind.value === "full" && { limit_minutes: limit.value }), ...(again && { again }) })
}
const trying = computed(() => (sameArgs(tune.value?.trying, view.value?.args) ? TUNE_AS_NOW : argsDifference(tune.value?.trying ?? [], view.value?.args ?? [])))
const busyPercent = computed(() => (view.value ? busiest(view.value) : 0))
const notes = computed(() => [TUNE_LIMIT_NOTE(limitText(limit.value)), ...(keepFree.value ? [TUNE_KEEP_FREE_NOTE] : []), ...(measuredBefore.value ? [TUNE_AGAIN_NOTE] : [])].join(" "))
const measuredBefore = computed(() => !!view.value?.measurements.some((m) => !m.outdated))
const choices = computed(() => (view.value && !isOutdatedTune(view.value) ? tuneChoices(view.value) : []))
const hasGoals = computed(() => choices.value.some((c) => c.option.goals?.length))
/** The model runs with what this tune found, so there is a way back. */
const foundInUse = computed(() => !!tune.value && !sameArgs(view.value?.args, tune.value.base_args) && [preset.value, ...(tune.value.options ?? [])].some((o) => o && sameArgs(view.value?.args, o.args)))
/** What the suggested arguments bring: more speed, more free card memory at the cost of speed, or that the model runs at all. */
const outcome = computed(() => {
  const gain = preset.value?.faster ?? 0
  if (gain > 0) return { title: TUNE_FASTER_TITLE, text: `The same questions take ${timeText(gain)}.` }
  if (gain < 0) return { title: TUNE_FREER_TITLE, text: `The settings the model has now leave less free than you asked for. With these, the same questions take ${timeText(gain)}.` }
  return { title: TUNE_WORKING_TITLE, text: "The model runs with these. It did not with the settings it has now." }
})
const speedNow = computed(() => (view.value ? speedNowText(view.value) : ""))
const speedThen = computed(() => (view.value ? speedThenText(view.value) : ""))
const cardFree = computed(() => (view.value ? cardFreeText(view.value) : ""))
const summary = computed(() => {
  if (loadError.value) return TUNE_UNREAD
  if (!view.value) return TUNE_LOADING
  return tune.value ? TUNE_STATE_LABELS[tune.value.state] : TUNE_NEVER
})

function use(choice: ArgsChoice) {
  taken.value = true
  emit("use", choice)
}
const usePreset = () => { if (preset.value) use({ args: preset.value.args, defaults: false }) }
const goBack = () => { if (tune.value) use({ args: tune.value.base_args ?? [], defaults: !!tune.value.base_from_defaults }) }
</script>

<template>
  <Disclosure v-model:open="open" :title="TUNE_TITLE" :summary="summary" quiet data-test="model-tune">
    <div class="flex flex-col gap-4">
      <p v-if="!tune" class="m-0 text-[length:var(--text-small)] text-muted">{{ TUNE_INTRO }}</p>
      <p v-if="loadError" role="alert" class="m-0 break-words text-[length:var(--text-small)] text-state-error">{{ TUNE_UNREAD }}: {{ loadError }}</p>
      <template v-if="view">
        <Callout v-if="view.error" tone="warning" title="This model cannot be tuned now" data-test="tune-blocked">{{ view.error }}</Callout>

        <div v-if="tune" class="flex flex-col gap-1 text-[length:var(--text-small)]" role="status" data-test="tune-state">
          <span class="flex flex-wrap items-center gap-2"><StatusTag :state="TUNE_STATE_TAGS[tune.state]" :label="TUNE_STATE_LABELS[tune.state]" /><span class="text-muted">{{ spentText(tune) }}</span><span v-if="tune.state === 'running' && tune.step" class="text-secondary" data-test="tune-step">{{ TUNE_STEP_WORDS[tune.step] }}: <span class="break-words">{{ trying }}</span></span></span>
          <span v-if="speedNow" class="font-medium text-primary" data-test="tune-speed">{{ speedNow }}</span>
          <span v-if="tune.reason" class="break-words text-secondary">{{ tune.reason }}</span>
          <span v-if="tune.context_room" class="text-muted">The computer's memory and its graphics card together had room for a context of up to {{ formatTokenCount(tune.context_room) }} tokens, by an estimate. It was not tried, and nothing was changed.</span>
        </div>

        <template v-if="!active">
          <Callout v-if="busyPercent" tone="warning" :title="TUNE_BUSY_TITLE" data-test="tune-busy">{{ TUNE_BUSY_NOTE(formatPercent(busyPercent)) }}</Callout>
          <ModelTuneGoals v-if="hasGoals" :choices="choices" @use="use({ args: $event, defaults: false })" />
          <Callout v-else-if="preset && !foundInUse" tone="info" :title="outcome.title" data-test="tune-preset">
            <div class="flex flex-col items-start gap-2">
              <span>{{ outcome.text }}</span>
              <span v-if="speedThen">{{ speedThen }}</span>
              <span v-if="cardFree">{{ cardFree }}</span>
              <ul class="m-0 list-none p-0"><li v-for="c in preset.changes ?? []" :key="c.setting">{{ changeText(c) }}</li></ul>
              <span class="text-muted">{{ TUNE_UNTESTED }}</span>
              <BaseButton size="sm" variant="primary" data-test="tune-use" @click="usePreset">{{ TUNE_USE }}</BaseButton>
            </div>
          </Callout>
          <p v-else-if="!preset && tune?.state === 'done' && !tune.reason" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="tune-nothing">{{ TUNE_NOTHING_BETTER }}</p>
          <div v-if="foundInUse" class="flex flex-wrap items-center gap-3 text-[length:var(--text-small)] text-secondary">
            <span>{{ TUNE_BACK_HINT }}</span>
            <BaseButton size="sm" variant="secondary" data-test="tune-back" @click="goBack">{{ TUNE_BACK }}</BaseButton>
          </div>
          <div v-if="taken" role="status" class="flex flex-wrap items-center gap-3 text-[length:var(--text-small)] text-secondary" data-test="tune-taken">
            <span>{{ TUNE_SAVE_NEXT }}</span>
            <BaseButton size="sm" variant="primary" icon="check" :disabled="saveDisabled" :loading="saving" data-test="tune-save" @click="emit('save')">{{ TUNE_SAVE }}</BaseButton>
          </div>
        </template>

        <div v-if="!active" class="flex flex-col items-start gap-2 text-[length:var(--text-small)]">
          <div class="flex flex-wrap items-center gap-3">
            <SegmentedControl :model-value="kind" :options="[...TUNE_KINDS]" :label="TUNE_KIND_LABEL" data-test="tune-kind" @update:model-value="kind = $event as TuneKind" />
            <SelectInput v-if="kind === 'full'" :model-value="String(limit)" :options="limits" :label="TUNE_LIMIT_LABEL" data-test="tune-limit" @update:model-value="chosenLimit = Number($event)" />
            <label class="flex flex-wrap items-center gap-2 text-secondary">{{ TUNE_KEEP_FREE_LABEL }}<SelectInput :model-value="String(keepFree)" :options="keepFreeOptions" :label="TUNE_KEEP_FREE_LABEL" data-test="tune-keep-free" @update:model-value="chosenKeepFree = Number($event)" /></label>
            <BaseButton variant="secondary" icon="play" :disabled="!!view.error" :loading="busy" data-test="tune-start" @click="begin()">{{ TUNE_START }}</BaseButton>
            <BaseButton v-if="measuredBefore" variant="ghost" :disabled="!!view.error || busy" data-test="tune-again" @click="begin(true)">{{ TUNE_AGAIN }}</BaseButton>
          </div>
          <span class="text-secondary" data-test="tune-kind-note">{{ TUNE_KIND_NOTES[kind] }}</span>
          <span class="text-muted">{{ notes }}</span>
        </div>
        <div v-else><BaseButton variant="secondary" icon="stop" :loading="busy" data-test="tune-stop" @click="stop">{{ TUNE_STOP }}</BaseButton></div>
        <p v-if="actionError" role="alert" class="m-0 break-words text-[length:var(--text-small)] text-state-error">{{ actionError }}</p>

        <ModelTuneResults :view="view" />
      </template>
    </div>
  </Disclosure>
</template>
