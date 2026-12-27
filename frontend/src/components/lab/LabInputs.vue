<script setup lang="ts">
import { computed, ref, useId } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import { inputsMoved } from "../../domain/labMessages"
import { LAB_INPUTS, LAB_INPUTS_HIDE, LAB_INPUTS_RESET, LAB_INPUTS_SHOW } from "../../constants/lab"
import { formatFigure } from "../../utils/format/units"
import type { LabInput } from "../../types/labFrame"

// The inputs an experiment says it has (ADR-0200), laid out by this page, so that they are in view with the whole picture and look the same in every experiment.
// On the full screen they lie over the picture and can be folded away. The words are the experiment's own and shown as text.
const props = defineProps<{ inputs: LabInput[]; full?: boolean }>()
const emit = defineEmits<{ set: [id: string, value: number | string | boolean]; press: [id: string]; reset: [] }>()

const open = ref(true)
const base = useId()
const moved = computed(() => inputsMoved(props.inputs))
const said = (i: LabInput) => [formatFigure(i.value as number, i.step), i.unit].filter(Boolean).join(" ")
const optionsOf = (i: LabInput) => (i.options ?? []).map((value) => ({ value, label: value }))
</script>

<template>
  <section
    :aria-label="LAB_INPUTS" data-test="lab-inputs"
    :class="['flex min-w-0 flex-col gap-3', full ? 'absolute left-2 top-2 max-h-[calc(100%-1rem)] w-[min(260px,calc(100%-1rem))] overflow-y-auto rounded-[var(--radius-md)] border border-default bg-surface/90 p-3' : 'max-[1399px]:px-1 min-[1400px]:w-[220px] min-[1400px]:flex-none']"
  >
    <BaseButton v-if="full" variant="ghost" size="sm" :aria-expanded="open" class-name="self-start" data-test="lab-inputs-fold" @click="open = !open">{{ open ? LAB_INPUTS_HIDE : LAB_INPUTS_SHOW }}</BaseButton>
    <template v-if="open || !full">
      <div :class="['grid gap-x-4 gap-y-3', full ? '' : 'sm:max-[1399px]:grid-cols-2']">
        <template v-for="i in inputs" :key="i.id">
          <!-- The name is tied by id: an output is a control of its own, so a label round both would name the output and leave the slider without a name. -->
          <div v-if="i.kind === 'slider'" class="flex min-w-0 flex-col gap-1 text-[length:var(--text-small)] text-secondary">
            <span class="flex min-w-0 items-baseline justify-between gap-2"><label :for="`${base}-${i.id}`" class="min-w-0 break-words">{{ i.label }}</label><output :for="`${base}-${i.id}`" class="flex-none font-mono tabular-nums text-primary">{{ said(i) }}</output></span>
            <input
              :id="`${base}-${i.id}`" type="range" class="h-5 w-full cursor-pointer accent-[rgb(var(--accent-brand))] max-sm:h-11" :min="i.min" :max="i.max" :step="i.step" :value="i.value" :aria-valuetext="said(i)"
              @input="emit('set', i.id, Number(($event.target as HTMLInputElement).value))"
            />
          </div>
          <div v-else-if="i.kind === 'choice'" class="flex min-w-0 flex-col gap-1 text-[length:var(--text-small)] text-secondary">
            <span class="break-words" aria-hidden="true">{{ i.label }}</span>
            <SelectInput :model-value="String(i.value)" :options="optionsOf(i)" :label="i.label" @update:model-value="emit('set', i.id, $event)" />
          </div>
          <BaseToggle v-else-if="i.kind === 'switch'" class="max-sm:min-h-11" :model-value="i.value === true" :label="i.label" @update:model-value="emit('set', i.id, $event)" />
          <BaseButton v-else variant="secondary" size="sm" class-name="w-full" @click="emit('press', i.id)">{{ i.label }}</BaseButton>
        </template>
      </div>
      <BaseButton v-if="moved" variant="ghost" size="sm" icon="refresh" class-name="self-start" data-test="lab-inputs-reset" @click="emit('reset')">{{ LAB_INPUTS_RESET }}</BaseButton>
    </template>
  </section>
</template>
