<script setup lang="ts">
import { computed, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import ScriptCodeBlock from "../agents/ScriptCodeBlock.vue"
import LabFrame from "./LabFrame.vue"
import { BUILD_STAGES } from "../../constants/drafts"
import { LAB_BUILDING, LAB_CHANGE, LAB_CHANGE_LABEL, LAB_FIX, LAB_FIXED, LAB_FIX_NOTE, LAB_HISTORY, LAB_REQUEST_MAX, LAB_RETRY, LAB_STARTING, LAB_STOP } from "../../constants/lab"
import { formatElapsedSeconds } from "../../utils/format/time"
import type { LabChange, LabExperiment, LabVersion } from "../../types/lab"
import type { WidgetFault } from "../../types/widgets"

// An open experiment: the version that is shown, running; what the last build is doing or why it failed; the box that asks for a change of the version shown;
// and every request so far, each of which brings its version back. The words of a change stay in the box until the server has taken them.
const props = defineProps<{ experiment: LabExperiment; shown: LabVersion | null; last: LabVersion; code: string; busy: boolean; problem: string }>()
const emit = defineEmits<{ change: [asked: LabChange]; retry: []; stop: []; pick: [n: number] }>()

const words = ref("")
const fault = ref<WidgetFault | null>(null)
const showCode = ref(false)
const building = computed(() => props.last.state === "building")
const stage = computed(() => (props.experiment.build ? (BUILD_STAGES[props.experiment.build.stage ?? "waiting"] ?? LAB_BUILDING) : LAB_BUILDING))
const elapsed = computed(() => formatElapsedSeconds(props.experiment.build?.elapsed_seconds ?? 0))
const saidOf = (v: LabVersion) => v.request || LAB_FIXED
const history = computed(() => [...props.experiment.versions].reverse())
const blocked = computed(() => props.busy || building.value)

// A new version means the last request was taken: the box is for the next one.
watch(() => props.last.n, () => { words.value = "" })
watch(() => props.shown?.n, () => { fault.value = null })
function change() {
  if (words.value.trim()) emit("change", { request: words.value.trim() })
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3 p-4" data-test="lab-experiment">
    <h2 class="m-0 break-words text-[length:var(--text-title)] font-semibold text-primary">{{ experiment.title }}</h2>

    <div v-if="building" class="flex flex-wrap items-center gap-2" data-test="lab-building">
      <p class="m-0 flex items-center gap-2 text-secondary" role="status"><Icon name="spinner" size="sm" class="shrink-0 text-state-running" />{{ stage }}</p>
      <span class="text-[length:var(--text-small)] text-muted">{{ elapsed }}</span>
      <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="lab-stop" @click="emit('stop')">{{ LAB_STOP }}</BaseButton>
    </div>
    <div v-else-if="last.state === 'failed'" class="flex flex-col items-start gap-1" data-test="lab-failed">
      <p class="m-0 text-state-error" role="alert">{{ last.sentence }}</p>
      <p v-if="last.reason" class="m-0 break-words text-[length:var(--text-small)]">The model said: {{ last.reason }}</p>
      <p v-if="last.detail" class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ last.detail }}</p>
      <BaseButton variant="secondary" size="sm" :disabled="busy" data-test="lab-retry" @click="emit('retry')">{{ LAB_RETRY }}</BaseButton>
    </div>
    <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="lab-problem">{{ problem }}</p>

    <template v-if="shown && code">
      <LabFrame :key="`${experiment.id}/${shown.n}`" :code="code" :title="experiment.title" @fault="fault = $event" />
      <p v-if="shown.detail" class="m-0 break-words text-[length:var(--text-small)] text-state-running">{{ shown.detail }}</p>
      <div v-if="fault" class="flex flex-wrap items-center gap-2" data-test="lab-fault">
        <BaseButton variant="secondary" size="sm" :disabled="blocked" data-test="lab-fix" @click="emit('change', { error: fault })">{{ LAB_FIX }}</BaseButton>
        <span class="text-[length:var(--text-small)] text-muted">{{ LAB_FIX_NOTE }}</span>
      </div>
      <form class="flex flex-col gap-2" @submit.prevent="change">
        <label class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">{{ LAB_CHANGE_LABEL }}
          <textarea v-model="words" rows="2" :maxlength="LAB_REQUEST_MAX" class="rounded-[var(--radius-md)] border border-control bg-canvas px-3 py-2 text-[length:var(--text-body)] text-primary" data-test="lab-change-words" />
        </label>
        <BaseButton type="submit" variant="primary" class-name="self-start" :disabled="blocked || !words.trim()" data-test="lab-change">{{ busy ? LAB_STARTING : LAB_CHANGE }}</BaseButton>
      </form>
    </template>

    <section class="flex flex-col gap-1" :aria-label="LAB_HISTORY">
      <h3 class="m-0 text-[length:var(--text-small)] font-medium text-muted">{{ LAB_HISTORY }}</h3>
      <ol class="m-0 flex list-none flex-col p-0">
        <li v-for="v in history" :key="v.n" class="flex min-w-0 items-start gap-2 rounded-[var(--radius-md)] px-2 py-1" :class="v.n === shown?.n ? 'bg-surface-active' : ''" data-test="lab-version">
          <span class="flex-none text-[length:var(--text-small)] text-muted">{{ v.n }}</span>
          <span class="min-w-0 flex-1 break-words text-secondary">{{ saidOf(v) }}</span>
          <BaseButton v-if="v.state === 'ready' && v.n !== shown?.n" variant="ghost" size="sm" :label="`Show version ${v.n}`" data-test="lab-show" @click="emit('pick', v.n)">Show</BaseButton>
          <span v-else class="flex-none text-[length:var(--text-small)]" :class="v.state === 'failed' ? 'text-state-error' : 'text-muted'">{{ v.state === "ready" ? "Shown" : v.state === "failed" ? "Failed" : LAB_BUILDING }}</span>
        </li>
      </ol>
    </section>
    <template v-if="shown && code">
      <BaseButton variant="ghost" size="sm" class-name="self-start" :aria-expanded="showCode" data-test="lab-code-toggle" @click="showCode = !showCode">{{ showCode ? "Hide the code" : "Show the code" }}</BaseButton>
      <ScriptCodeBlock v-if="showCode" :code="code" test-id="lab-code" />
    </template>
  </div>
</template>
