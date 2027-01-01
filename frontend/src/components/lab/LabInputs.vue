<script setup lang="ts">
import { computed, useId } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import { inputsMoved } from "../../domain/labMessages"
import { LAB_CONTROLS, LAB_INPUTS, LAB_INPUTS_HIDE, LAB_PHONE_BELOW, LAB_INPUTS_RESET, LAB_INPUTS_SHOW, LAB_CAMERA_FOLLOWS, LAB_MARKS_SHOWN } from "../../constants/lab"
import { formatFigure } from "../../utils/format/units"
import type { LabInput } from "../../types/lab/frame"

// The inputs an experiment says it has (ADR-0200), laid out by this page, so that they look the same in every experiment. Over the picture (a wide screen and the
// full screen) and on a phone they are put away until the button in the player's row is pressed (`shown`), so that nothing of the page's covers what is seen; an
// experiment with no player has a small button of their own. Between the two widths they stand under the picture. On a phone the sliders and switches stand two
// to a row under the actions, and pressing an action folds them away again, so that what it does is seen. Put away, they are hidden by a class and not by
// v-show, which hides only after the page has measured them (usePictureMost). The words are the experiment's own and shown as text.
// `camera` is left out for an experiment that would not move it, and `marks` for one that draws none over its scene: a yes-or-no that is left out would else be
// taken for no.
const props = withDefaults(defineProps<{ inputs: LabInput[]; full?: boolean; shown?: boolean; inPlayer?: boolean; camera?: boolean; marks?: boolean }>(), { camera: undefined, marks: undefined })
const emit = defineEmits<{ set: [id: string, value: number | string | boolean]; press: [id: string]; reset: []; fold: [open: boolean]; camera: [follow: boolean]; marks: [show: boolean] }>()

const base = useId()
const { isMobile } = useResponsiveLayout()
const over = computed(() => props.full || !isMobile.value)
/** Words over a picture are seen through to it, so they are the stronger ones. */
const ink = computed(() => (over.value ? "text-primary" : "text-secondary"))
const moved = computed(() => inputsMoved(props.inputs))
const said = (i: LabInput) => [formatFigure(i.value as number, i.step), i.unit].filter(Boolean).join(" ")
const optionsOf = (i: LabInput) => (i.options ?? []).map((value) => ({ value, label: value }))
function press(id: string) {
  emit("press", id)
  if (window.innerWidth < LAB_PHONE_BELOW) emit("fold", false)
}
</script>

<template>
  <section
    :aria-label="LAB_INPUTS" data-test="lab-inputs"
    :class="[over && inPlayer && !shown ? 'hidden' : 'flex', 'min-w-0 flex-col gap-3', over ? ['absolute left-2 top-2 z-10 max-h-[calc(100%-1rem)] overflow-y-auto rounded-[var(--radius-md)] bg-surface/70', shown ? 'w-[min(260px,calc(100%-1rem))] border border-default p-3' : ''] : ['px-1 max-sm:gap-1 max-sm:px-3', inPlayer && !shown ? 'max-sm:hidden' : '']]"
  >
    <template v-if="over">
      <BaseButton v-if="shown" variant="ghost" size="sm" aria-expanded="true" class-name="self-start text-primary" data-test="lab-inputs-fold" @click="emit('fold', false)">{{ LAB_INPUTS_HIDE }}</BaseButton>
      <BaseButton v-else variant="ghost" size="sm" icon="filter" icon-only :label="LAB_INPUTS_SHOW" aria-expanded="false" data-test="lab-inputs-fold" @click="emit('fold', true)" />
    </template>
    <BaseButton v-else-if="!inPlayer" variant="secondary" size="sm" icon="filter" icon-only :label="LAB_CONTROLS" :aria-expanded="!!shown" class-name="self-end sm:hidden" data-test="lab-inputs-toggle" @click="emit('fold', !shown)" />
    <div v-if="shown || !over" :class="['flex min-w-0 flex-col gap-3', over ? '' : ['max-sm:max-h-[38dvh] max-sm:overflow-y-auto max-sm:px-1 max-sm:pt-2', shown ? '' : 'max-sm:hidden']]">
      <div :class="['grid gap-x-4 gap-y-3', over ? '' : 'max-sm:grid-cols-2 max-sm:items-end max-sm:gap-x-3 max-sm:gap-y-1 sm:grid-cols-2']">
        <template v-for="i in inputs" :key="i.id">
          <!-- The name is tied by id: an output is a control of its own, so a label round both would name the output and leave the slider without a name. -->
          <div v-if="i.kind === 'slider'" :class="['flex min-w-0 flex-col gap-1 text-[length:var(--text-small)]', ink]">
            <span class="flex min-w-0 items-baseline justify-between gap-2"><label :for="`${base}-${i.id}`" class="min-w-0 break-words">{{ i.label }}</label><output :for="`${base}-${i.id}`" class="flex-none font-mono tabular-nums text-primary">{{ said(i) }}</output></span>
            <input
              :id="`${base}-${i.id}`" type="range" class="h-5 w-full cursor-pointer accent-[rgb(var(--accent-brand))] max-sm:h-8" :min="i.min" :max="i.max" :step="i.step" :value="i.value" :aria-valuetext="said(i)"
              @input="emit('set', i.id, Number(($event.target as HTMLInputElement).value))"
            />
          </div>
          <div v-else-if="i.kind === 'choice'" :class="['flex min-w-0 flex-col gap-1 text-[length:var(--text-small)]', ink, over ? '' : 'max-sm:col-span-full']">
            <span class="break-words" aria-hidden="true">{{ i.label }}</span>
            <SelectInput :model-value="String(i.value)" :options="optionsOf(i)" :label="i.label" @update:model-value="emit('set', i.id, $event)" />
          </div>
          <BaseToggle v-else-if="i.kind === 'switch'" class="max-sm:min-h-11" :model-value="i.value === true" :label="i.label" @update:model-value="emit('set', i.id, $event)" />
          <BaseButton v-else variant="secondary" size="sm" :class-name="over ? 'w-full' : 'w-full max-sm:order-first max-sm:col-span-full'" @click="press(i.id)">{{ i.label }}</BaseButton>
        </template>
      </div>
      <BaseToggle v-if="camera !== undefined" class="max-sm:min-h-11" :model-value="camera" :label="LAB_CAMERA_FOLLOWS" data-test="lab-camera-follows" @update:model-value="emit('camera', $event)" />
      <BaseToggle v-if="marks !== undefined" class="max-sm:min-h-11" :model-value="marks" :label="LAB_MARKS_SHOWN" data-test="lab-marks-shown" @update:model-value="emit('marks', $event)" />
      <BaseButton v-if="moved" variant="ghost" size="sm" icon="refresh" class-name="self-start" data-test="lab-inputs-reset" @click="emit('reset')">{{ LAB_INPUTS_RESET }}</BaseButton>
    </div>
  </section>
</template>
