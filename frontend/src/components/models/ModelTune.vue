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
import { changeText, isOutdatedTune, limitText, sameArgs, spentText, tuneChoices } from "../../domain/modelTune"
import { formatPercent, formatTokenCount } from "../../utils/format/units"
import {
  TUNE_BACK, TUNE_BACK_HINT, TUNE_INTRO, TUNE_KINDS, TUNE_KIND_LABEL, TUNE_KIND_NOTES, TUNE_LIMITS, TUNE_LIMIT_LABEL, TUNE_LIMIT_NOTE, TUNE_LOADING, TUNE_NEVER, TUNE_NOTHING_BETTER, TUNE_SAVE_NEXT, TUNE_START, TUNE_STATE_LABELS,
  TUNE_STATE_TAGS, TUNE_STEP_WORDS, TUNE_STOP, TUNE_TITLE, TUNE_UNREAD, TUNE_UNTESTED, TUNE_USE,
} from "../../constants/modelTune"
import type { ArgsChoice, TuneKind } from "../../types/modelTune"

// The tune of a saved local model: the owner starts a quick or a full one, sees what it found, and may put that in the editor. It
// saves nothing itself.
const props = defineProps<{ model: string }>()
const emit = defineEmits<{ (e: "use", choice: ArgsChoice): void }>()

const { view, loadError, actionError, busy, active, start, stop } = useModelTune(props.model)
const open = ref(false)
const kind = ref<TuneKind>("quick")
const chosenLimit = ref<number | null>(null)
const taken = ref(false)

const tune = computed(() => view.value?.tune ?? null)
const preset = computed(() => tune.value?.preset ?? null)
const limit = computed(() => (kind.value === "quick" ? view.value?.quick_limit_minutes : (chosenLimit.value ?? view.value?.default_limit_minutes)) ?? 0)
const limits = TUNE_LIMITS.map((m) => ({ value: String(m), label: limitText(m) }))
const begin = () => (kind.value === "quick" ? start("quick") : start("full", limit.value))
const choices = computed(() => (view.value && !isOutdatedTune(view.value) ? tuneChoices(view.value) : []))
const hasGoals = computed(() => choices.value.some((c) => c.option.goals?.length))
/** The model runs with what this tune found, so there is a way back. */
const foundInUse = computed(() => !!tune.value && !sameArgs(view.value?.args, tune.value.base_args) && [preset.value, ...(tune.value.options ?? [])].some((o) => o && sameArgs(view.value?.args, o.args)))
const faster = computed(() => (preset.value && preset.value.faster > 0 ? `About ${formatPercent(preset.value.faster * 100)} less time for the same questions` : "It runs where the arguments of this model did not"))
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
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ TUNE_INTRO }}</p>
      <p v-if="loadError" role="alert" class="m-0 break-words text-[length:var(--text-small)] text-state-error">{{ TUNE_UNREAD }}: {{ loadError }}</p>
      <template v-if="view">
        <Callout v-if="view.error" tone="warning" title="This model cannot be tuned now" data-test="tune-blocked">{{ view.error }}</Callout>

        <div v-if="tune" class="flex flex-col gap-1 text-[length:var(--text-small)]" role="status" data-test="tune-state">
          <span class="flex flex-wrap items-center gap-2"><StatusTag :state="TUNE_STATE_TAGS[tune.state]" :label="TUNE_STATE_LABELS[tune.state]" /><span class="text-muted">{{ spentText(tune) }}</span><span v-if="tune.state === 'running' && tune.step" class="text-secondary" data-test="tune-step">{{ TUNE_STEP_WORDS[tune.step] }}</span></span>
          <span v-if="tune.reason" class="break-words text-secondary">{{ tune.reason }}</span>
          <span v-if="tune.context_room" class="text-muted">The free memory had room for a context of up to {{ formatTokenCount(tune.context_room) }} tokens, by an estimate.</span>
        </div>

        <div v-if="!active" class="flex flex-col items-start gap-2 text-[length:var(--text-small)]">
          <div class="flex flex-wrap items-center gap-3">
            <SegmentedControl :model-value="kind" :options="[...TUNE_KINDS]" :label="TUNE_KIND_LABEL" data-test="tune-kind" @update:model-value="kind = $event as TuneKind" />
            <SelectInput v-if="kind === 'full'" :model-value="String(limit)" :options="limits" :label="TUNE_LIMIT_LABEL" data-test="tune-limit" @update:model-value="chosenLimit = Number($event)" />
            <BaseButton variant="secondary" icon="play" :disabled="!!view.error" :loading="busy" data-test="tune-start" @click="begin">{{ TUNE_START }}</BaseButton>
          </div>
          <span class="text-secondary" data-test="tune-kind-note">{{ TUNE_KIND_NOTES[kind] }}</span>
          <span class="text-muted">{{ TUNE_LIMIT_NOTE(limitText(limit)) }}</span>
        </div>
        <div v-else><BaseButton variant="secondary" icon="stop" :loading="busy" data-test="tune-stop" @click="stop">{{ TUNE_STOP }}</BaseButton></div>
        <p v-if="actionError" role="alert" class="m-0 break-words text-[length:var(--text-small)] text-state-error">{{ actionError }}</p>

        <template v-if="!active">
          <ModelTuneGoals v-if="hasGoals" :choices="choices" @use="use({ args: $event, defaults: false })" />
          <Callout v-else-if="preset && !foundInUse" tone="info" :title="TUNE_UNTESTED" data-test="tune-preset">
            <div class="flex flex-col items-start gap-2">
              <span>{{ faster }}.</span>
              <ul class="m-0 list-none p-0"><li v-for="c in preset.changes ?? []" :key="c.setting">{{ changeText(c) }}</li></ul>
              <BaseButton size="sm" variant="secondary" data-test="tune-use" @click="usePreset">{{ TUNE_USE }}</BaseButton>
            </div>
          </Callout>
          <p v-else-if="!preset && tune?.state === 'done' && !tune.reason" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="tune-nothing">{{ TUNE_NOTHING_BETTER }}</p>
          <div v-if="foundInUse" class="flex flex-wrap items-center gap-3 text-[length:var(--text-small)] text-secondary">
            <span>{{ TUNE_BACK_HINT }}</span>
            <BaseButton size="sm" variant="secondary" data-test="tune-back" @click="goBack">{{ TUNE_BACK }}</BaseButton>
          </div>
          <p v-if="taken" role="status" class="m-0 text-[length:var(--text-small)] text-secondary">{{ TUNE_SAVE_NEXT }}</p>
        </template>

        <ModelTuneResults :view="view" />
      </template>
    </div>
  </Disclosure>
</template>
