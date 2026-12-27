<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import Sparkline from "../common/display/Sparkline.vue"
import LabTerminal from "./LabTerminal.vue"
import { useBuildProgress } from "../../composables/lab/useBuildProgress"
import { useBuildWritten } from "../../composables/lab/useBuildWritten"
import { LAB_BUILDING, LAB_BUILD_LENGTH, LAB_LOG_HIDE, LAB_LOG_SHOW, LAB_SPEED, LAB_SPEED_UNIT, LAB_STAGES, LAB_STOP, labAttempt, labQuiet, labRate, labWritten } from "../../constants/lab"
import { formatElapsedSeconds } from "../../utils/format/time"
import { formatShortCount } from "../../utils/format/units"
import type { ScriptBuildView } from "../../types/agentHousekeeping"

// What a running build is doing, so that minutes of work do not look like nothing: one strip above the picture with its step, how long it has run, how much the model has written
// and how fast. The log (the steps, the code itself, the rate drawn) is not there at all until it is opened. The numbers are outside the status line, which a screen reader says
// aloud whenever it changes. There is no bar to fill: how much a model will write is not known. It goes above the picture by its order alone (LabExperiment.vue).
const props = defineProps<{ experiment: string; build?: ScriptBuildView; busy: boolean }>()
defineEmits<{ stop: [] }>()

/** Fewer than this would be a few wide blocks, not a line. */
const MIN_DRAWN = 5

const { steps, speeds, speed, quiet } = useBuildProgress(() => props.build)
const { text } = useBuildWritten(() => props.experiment, () => props.build)
const logOpen = ref(false)
const stage = computed(() => (props.build ? LAB_STAGES[props.build.stage ?? "waiting"] ?? LAB_BUILDING : LAB_BUILDING))
const attempt = computed(() => props.build?.try ?? 1)
const elapsed = computed(() => formatElapsedSeconds(props.build?.elapsed_seconds ?? 0))
const written = computed(() => {
  const tokens = props.build?.tokens
  return [
    props.build?.model,
    tokens && labWritten(formatShortCount(tokens)),
    tokens && speed.value !== null && labRate(formatShortCount(speed.value)),
  ].filter(Boolean).join(" · ")
})
</script>

<template>
  <div class="order-first flex min-w-0 flex-col gap-2" data-test="lab-building">
    <div class="flex items-center gap-2">
      <Icon name="spinner" size="sm" class="shrink-0 text-state-running" />
      <div class="min-w-0 flex-1 leading-tight">
        <div class="flex flex-wrap items-baseline gap-x-2">
          <p class="m-0 text-primary" role="status">{{ stage }}<template v-if="attempt > 1"> · {{ labAttempt(attempt) }}</template></p>
          <span class="font-mono text-[length:var(--text-small)] tabular-nums text-muted">{{ elapsed }}</span>
        </div>
        <p v-if="written" class="m-0 break-words text-[length:var(--text-small)] tabular-nums text-muted" data-test="lab-written">{{ written }}</p>
      </div>
      <div class="flex flex-none">
        <BaseButton variant="ghost" size="sm" icon-only icon="terminal" :label="logOpen ? LAB_LOG_HIDE : LAB_LOG_SHOW" :aria-expanded="logOpen" :class-name="logOpen ? 'text-primary' : ''" data-test="lab-log-toggle" @click="logOpen = !logOpen" />
        <BaseButton variant="ghost" size="sm" icon-only icon="stop" :label="LAB_STOP" :disabled="busy" data-test="lab-stop" @click="$emit('stop')" />
      </div>
    </div>
    <p v-if="quiet" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="lab-quiet">{{ labQuiet(formatElapsedSeconds(build?.idle_seconds ?? 0)) }}</p>
    <LabTerminal v-if="logOpen" :steps="steps" :code="text">
      <Sparkline v-if="speeds.length >= MIN_DRAWN" class="!mt-0 w-24" :values="speeds" :label="LAB_SPEED" :unit="LAB_SPEED_UNIT" state="info" data-test="lab-speed" />
    </LabTerminal>
    <p v-if="logOpen" class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_BUILD_LENGTH }}</p>
  </div>
</template>
