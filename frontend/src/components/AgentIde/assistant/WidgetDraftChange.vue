<script setup lang="ts">
import { nextTick, ref } from "vue"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { WIDGET_CHANGE_BUILD, WIDGET_CHANGE_FAILED, WIDGET_CHANGE_HINT, WIDGET_CHANGE_IT, WIDGET_CHANGE_LABEL, WIDGET_CHANGE_MAX, WIDGET_FIX, WIDGET_FIXING, WIDGET_FIXING_LOOK, WIDGET_FIX_LOOK, widgetLooks } from "../../../constants/widgets"
import { WidgetsService } from "../../../services/agents/widgetsService"
import type { PanelPiece } from "../../../types/panels"
import type { WidgetFault, WidgetLookFault } from "../../../types/widgets"
import { errorMessage } from "../../../utils/errors"

// Has a widget that is not saved yet written again: with the owner's words, where it failed while they tried it, or what the frame saw is wrong with its look (after an error: a widget that stopped is not all drawn). Only the id of the build and those are
// sent; the server has the code, and the error's own words stay here, since a widget with readings could put one in them (ADR-0160).
const props = defineProps<{ build: string; readings: PanelPiece[]; fault: WidgetFault | null; looks?: WidgetLookFault[]; disabled?: boolean }>()
const emit = defineEmits<{ started: [build: string, change: string] }>()

const open = ref(false)
const words = ref("")
const starting = ref(false)
const problem = ref("")
const box = ref<HTMLTextAreaElement | null>(null)

async function toggle() {
  open.value = !open.value
  await nextTick()
  box.value?.focus()
}

async function start(asked: { change: string } | { error: WidgetFault } | { look: WidgetLookFault[] }, said: string) {
  starting.value = true
  problem.value = ""
  try {
    const next = await WidgetsService.change({ build: props.build, ...asked, ...(props.readings.length ? { readings: props.readings } : {}) })
    emit("started", next.build, said)
  } catch (e) {
    problem.value = errorMessage(e, WIDGET_CHANGE_FAILED)
  } finally {
    starting.value = false
  }
}
const change = () => start({ change: words.value.trim() }, words.value.trim())
const fix = () => props.fault && start({ error: props.fault }, WIDGET_FIXING)
const fixLook = () => props.looks?.length && start({ look: props.looks }, WIDGET_FIXING_LOOK)
</script>

<template>
  <div class="flex flex-col gap-2" data-test="widget-draft-change">
    <p v-if="looks?.length && !fault" class="m-0 text-[length:var(--text-small)] text-state-running" role="status" data-test="widget-draft-looks">{{ widgetLooks(looks) }}</p>
    <div class="flex flex-wrap gap-2">
      <BaseButton v-if="fault" variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="starting || disabled" data-test="widget-draft-fix" @click="fix">{{ WIDGET_FIX }}</BaseButton>
      <BaseButton v-else-if="looks?.length" variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="starting || disabled" data-test="widget-draft-fix-look" @click="fixLook">{{ WIDGET_FIX_LOOK }}</BaseButton>
      <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="starting || disabled" :aria-expanded="open" data-test="widget-draft-change-toggle" @click="toggle">{{ WIDGET_CHANGE_IT }}</BaseButton>
    </div>
    <form v-if="open" class="flex flex-col gap-2" @submit.prevent="change">
      <label class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">{{ WIDGET_CHANGE_LABEL }}
        <textarea ref="box" v-model="words" rows="2" :maxlength="WIDGET_CHANGE_MAX" class="rounded-[var(--radius-sm)] border border-strong bg-surface px-2 py-1 text-primary" data-test="widget-draft-change-words" />
      </label>
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ WIDGET_CHANGE_HINT }}</p>
      <BaseButton type="submit" variant="secondary" size="sm" class-name="min-h-11 self-start sm:min-h-0" :disabled="starting || disabled || !words.trim()" data-test="widget-draft-change-build">{{ WIDGET_CHANGE_BUILD }}</BaseButton>
    </form>
    <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="widget-draft-change-error">{{ problem }}</p>
  </div>
</template>
