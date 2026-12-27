<script setup lang="ts">
import { computed, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import ScriptCodeBlock from "../agents/ScriptCodeBlock.vue"
import LabBuildProgress from "./LabBuildProgress.vue"
import LabFrame from "./LabFrame.vue"
import { LAB_BUILDING, LAB_CHANGE, LAB_CHANGE_LABEL, LAB_FIX, LAB_FIXED, LAB_FIX_NOTE, LAB_HISTORY, LAB_PURPOSE, LAB_PURPOSES, LAB_PURPOSE_NOTE, LAB_REQUEST_MAX, LAB_RETRY, LAB_STARTING, labAbout, labTook } from "../../constants/lab"
import { formatShortCount } from "../../utils/format/units"
import type { LabChange, LabExperiment, LabPurpose, LabVersion } from "../../types/lab"
import type { WidgetFault } from "../../types/widgets"

// An open experiment: the version that is shown, running; what the last build is doing or why it failed; the box that asks for a change of the version shown;
// and every request so far, each of which brings its version back. The words of a change stay in the box until the server has taken them.
const props = defineProps<{ experiment: LabExperiment; shown: LabVersion | null; last: LabVersion; code: string; busy: boolean; problem: string }>()
const emit = defineEmits<{ change: [asked: LabChange]; retry: []; stop: []; pick: [n: number]; purpose: [purpose: LabPurpose] }>()

const words = ref("")
const fault = ref<WidgetFault | null>(null)
const showCode = ref(false)
const building = computed(() => props.last.state === "building")
const saidOf = (v: LabVersion) => v.request || LAB_FIXED
const tookOf = (v: LabVersion) => v.use && labTook(v.use.model, labAbout(formatShortCount(v.use.prompt_tokens + v.use.completion_tokens), v.use.estimated))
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
  <div class="flex min-w-0 flex-col gap-3 p-4 max-sm:px-3 max-sm:pt-0" data-test="lab-experiment">
    <div class="flex min-w-0 items-center">
      <slot name="back" />
      <h2 :class="['m-0 min-w-0 text-[length:var(--text-title)] font-semibold text-primary', $slots.back ? 'line-clamp-1' : 'break-words']">{{ experiment.title }}</h2>
    </div>

    <div v-if="last.state === 'failed'" class="flex flex-col items-start gap-1" data-test="lab-failed">
      <p class="m-0 text-state-error" role="alert">{{ last.sentence }}</p>
      <p v-if="last.reason" class="m-0 break-words text-[length:var(--text-small)]">The model said: {{ last.reason }}</p>
      <p v-if="last.detail" class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ last.detail }}</p>
      <BaseButton variant="secondary" size="sm" :disabled="busy" data-test="lab-retry" @click="emit('retry')">{{ LAB_RETRY }}</BaseButton>
    </div>
    <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="lab-problem">{{ problem }}</p>

    <!-- The frame keeps its place in the page when a build starts or ends: moved, it would start again. On a phone it goes from one edge to the other. -->
    <div class="flex min-w-0 flex-col gap-2 empty:hidden max-sm:-mx-3">
      <LabFrame v-if="shown && code" :key="`${experiment.id}/${shown.n}`" :code="code" :title="experiment.title" @fault="fault = $event" />
      <LabBuildProgress v-if="building" :key="experiment.id" :experiment="experiment.id" :build="experiment.build" :busy="busy" @stop="emit('stop')" />
    </div>
    <template v-if="shown && code">
      <p v-if="shown.detail" class="m-0 break-words text-[length:var(--text-small)] text-state-running">{{ shown.detail }}</p>
      <div v-if="fault" class="flex flex-wrap items-center gap-2" data-test="lab-fault">
        <BaseButton variant="secondary" size="sm" :disabled="blocked" data-test="lab-fix" @click="emit('change', { error: fault })">{{ LAB_FIX }}</BaseButton>
        <span class="text-[length:var(--text-small)] text-muted">{{ LAB_FIX_NOTE }}</span>
      </div>
      <form class="flex flex-col gap-2" @submit.prevent="change">
        <label class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">{{ LAB_CHANGE_LABEL }}
          <textarea v-model="words" rows="2" :maxlength="LAB_REQUEST_MAX" class="rounded-[var(--radius-md)] border border-control bg-canvas px-3 py-2 text-[length:var(--text-body)] text-primary" data-test="lab-change-words" />
        </label>
        <div class="flex flex-wrap items-center gap-2">
          <BaseButton type="submit" variant="primary" :disabled="blocked || !words.trim()" data-test="lab-change">{{ busy ? LAB_STARTING : LAB_CHANGE }}</BaseButton>
          <SelectInput class="ml-auto" :model-value="experiment.purpose ?? ''" :options="LAB_PURPOSES" :label="LAB_PURPOSE" :title="LAB_PURPOSE_NOTE" data-test="lab-purpose-set" @update:model-value="emit('purpose', $event as LabPurpose)" />
        </div>
      </form>
    </template>

    <section class="flex flex-col gap-1" :aria-label="LAB_HISTORY">
      <h3 class="m-0 text-[length:var(--text-small)] font-medium text-muted">{{ LAB_HISTORY }}</h3>
      <ol class="m-0 flex list-none flex-col p-0">
        <li v-for="v in history" :key="v.n" class="flex min-w-0 items-start gap-2 rounded-[var(--radius-md)] px-2 py-1" :class="v.n === shown?.n ? 'bg-surface-active' : ''" data-test="lab-version">
          <span class="flex-none text-[length:var(--text-small)] text-muted">{{ v.n }}</span>
          <span class="min-w-0 flex-1 break-words text-secondary">{{ saidOf(v) }}<span v-if="v.use" class="block text-[length:var(--text-small)] text-muted" data-test="lab-took">{{ tookOf(v) }}</span></span>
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
