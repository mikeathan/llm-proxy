<script setup lang="ts">
import { computed, nextTick, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import { storedModel, useModelChoice } from "../../composables/assistant/useAssistantModel"
import { LAB_CAN, LAB_CANNOT, LAB_EXAMPLES, LAB_EXAMPLES_EACH, LAB_EXAMPLE_LIST, LAB_MAKE, LAB_MODEL, LAB_PURPOSE, LAB_PURPOSES, LAB_PURPOSE_HELP, LAB_REQUEST_HINT, LAB_REQUEST_LABEL, LAB_REQUEST_MAX, LAB_STARTING, LAB_TITLE, labPurposeName } from "../../constants/lab"
import type { LabExample, LabPurpose } from "../../types/lab"

// Where an experiment starts: what the Lab can and cannot do, a box for the request, what it is for, the model that writes it, and examples of the chosen category, whose words go in the box to be
// changed before anything is built.
defineProps<{ busy: boolean; problem: string }>()
const emit = defineEmits<{ create: [request: string, model: string, purpose: LabPurpose] }>()

const words = ref("")
const box = ref<HTMLTextAreaElement | null>(null)
const purpose = ref<LabPurpose>("")
// With none chosen, a few of each.
const examples = computed(() => {
  const count: Partial<Record<LabPurpose, number>> = {}
  return LAB_EXAMPLE_LIST.filter((e) => (purpose.value ? e.purpose === purpose.value : (count[e.purpose] = (count[e.purpose] ?? 0) + 1) <= LAB_EXAMPLES_EACH))
})
const { model, options } = useModelChoice(storedModel("lab-model"))

async function use(example: LabExample) {
  words.value = example.request
  purpose.value = example.purpose
  await nextTick()
  box.value?.focus()
  box.value?.scrollIntoView({ block: "center" })
}
function make() {
  if (words.value.trim()) emit("create", words.value.trim(), model.value, purpose.value)
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-[860px] flex-col gap-4 p-4" data-test="lab-start">
    <div class="flex flex-col gap-1">
      <h2 class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ LAB_TITLE }}</h2>
      <p class="m-0 text-secondary">{{ LAB_CAN }}</p>
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_CANNOT }}</p>
    </div>
    <form class="flex flex-col gap-2" @submit.prevent="make">
      <div class="flex flex-col items-start gap-1">
        <SegmentedControl :model-value="purpose" :options="LAB_PURPOSES" :label="LAB_PURPOSE" data-test="lab-purpose" @update:model-value="purpose = $event as LabPurpose" />
        <p class="m-0 text-[length:var(--text-small)] text-muted" aria-live="polite" data-test="lab-purpose-help">{{ LAB_PURPOSE_HELP[purpose] }}</p>
      </div>
      <label class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">{{ LAB_REQUEST_LABEL }}
        <textarea ref="box" v-model="words" rows="5" :maxlength="LAB_REQUEST_MAX" :placeholder="LAB_REQUEST_HINT" class="rounded-[var(--radius-md)] border border-control bg-canvas px-3 py-2 text-[length:var(--text-body)] text-primary" data-test="lab-request" />
      </label>
      <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="lab-start-problem">{{ problem }}</p>
      <div class="flex flex-wrap items-center gap-2">
        <SelectInput v-model="model" :options="options" :label="LAB_MODEL" class="max-w-full" data-test="lab-model" />
        <BaseButton type="submit" variant="primary" class-name="ml-auto" :disabled="busy || !words.trim()" data-test="lab-make">{{ busy ? LAB_STARTING : LAB_MAKE }}</BaseButton>
      </div>
    </form>
    <section class="flex flex-col gap-2" :aria-label="LAB_EXAMPLES">
      <h3 class="m-0 text-[length:var(--text-small)] font-medium text-muted">{{ LAB_EXAMPLES }}</h3>
      <ul class="m-0 grid list-none grid-cols-1 gap-2 p-0 sm:grid-cols-2">
        <li v-for="e in examples" :key="e.title">
          <button type="button" class="flex h-full w-full flex-col gap-1 rounded-[var(--radius-md)] border border-default bg-surface p-3 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2" data-test="lab-example" @click="use(e)">
            <span class="flex w-full items-baseline justify-between gap-2"><span class="font-medium text-primary">{{ e.title }}</span><span class="text-[length:var(--text-small)] text-muted">{{ labPurposeName(e.purpose) }}</span></span>
            <span class="line-clamp-2 text-[length:var(--text-small)] text-secondary">{{ e.request }}</span>
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>
