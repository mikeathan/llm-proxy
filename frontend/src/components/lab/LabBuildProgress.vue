<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import Sparkline from "../common/display/Sparkline.vue"
import LabTerminal from "./LabTerminal.vue"
import { useBuildProgress } from "../../composables/lab/useBuildProgress"
import { useBuildWritten } from "../../composables/lab/useBuildWritten"
import { BUILD_STAGES } from "../../constants/drafts"
import { LAB_BUILDING, LAB_BUILD_LENGTH, LAB_SECOND_TRY, LAB_SPEED, LAB_SPEED_UNIT, LAB_STOP, LAB_WRITTEN, labQuiet } from "../../constants/lab"
import { formatElapsedSeconds } from "../../utils/format/time"
import { formatShortCount } from "../../utils/format/units"
import type { ScriptBuildView } from "../../types/agentHousekeeping"

// What a running build is doing, so that minutes of work do not look like nothing: its step, how much the model has written and how fast, and the code itself. The numbers are
// outside the status line, which a screen reader says aloud whenever it changes. There is no bar to fill: how much a model will write is not known. It stands in the column of the
// picture (LabExperiment.vue): the line that says what is done goes above the picture, and the rest below, so that the picture stays in view.
const props = defineProps<{ experiment: string; build?: ScriptBuildView; busy: boolean }>()
defineEmits<{ stop: [] }>()

/** Fewer than this would be a few wide blocks, not a line. */
const MIN_DRAWN = 5

const { steps, speeds, speed, quiet } = useBuildProgress(() => props.build)
const { text } = useBuildWritten(() => props.experiment, () => props.build)
const stage = computed(() => (props.build ? BUILD_STAGES[props.build.stage ?? "waiting"] ?? LAB_BUILDING : LAB_BUILDING))
const secondTry = computed(() => (props.build?.try ?? 1) > 1)
const elapsed = computed(() => formatElapsedSeconds(props.build?.elapsed_seconds ?? 0))
const written = computed(() => {
  const what = LAB_WRITTEN[props.build?.stage ?? "waiting"]
  if (!what || !props.build?.chars) return ""
  const pace = speed.value === null ? "" : ` · about ${formatShortCount(speed.value)} a second`
  return `${formatShortCount(props.build.chars)} ${what}${pace}`
})
</script>

<template>
  <div class="contents" data-test="lab-building">
    <div class="order-first flex flex-wrap items-center gap-2">
      <p class="m-0 flex items-center gap-2 text-secondary" role="status"><Icon name="spinner" size="sm" class="shrink-0 text-state-running" />{{ stage }}<template v-if="secondTry"> · {{ LAB_SECOND_TRY }}</template></p>
      <span class="text-[length:var(--text-small)] text-muted">{{ elapsed }}</span>
      <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="lab-stop" @click="$emit('stop')">{{ LAB_STOP }}</BaseButton>
    </div>
    <p v-if="written" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="lab-written">{{ written }}</p>
    <Sparkline v-if="written && speeds.length >= MIN_DRAWN" class="max-w-[320px]" :values="speeds" :label="LAB_SPEED" :unit="LAB_SPEED_UNIT" state="info" data-test="lab-speed" />
    <p v-if="quiet" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="lab-quiet">{{ labQuiet(formatElapsedSeconds(build?.idle_seconds ?? 0)) }}</p>
    <LabTerminal :steps="steps" :code="text" />
    <p class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_BUILD_LENGTH }}</p>
  </div>
</template>
