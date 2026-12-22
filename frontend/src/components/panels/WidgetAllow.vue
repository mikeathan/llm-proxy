<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import PieceCalls from "./PieceCalls.vue"
import { WIDGET_ALLOW, WIDGET_ALLOW_CONFIRM, WIDGET_ALLOW_FAILED, WIDGET_ALLOW_RISK, WIDGET_ALLOW_SCOPE, WIDGET_ALLOW_STOP, WIDGET_ALLOWED } from "../../constants/widgets"
import { useWidgetAllowance } from "../../composables/panels/useWidgetAllowance"
import { WidgetsService } from "../../services/agents/widgetsService"
import { errorMessage } from "../../utils/errors"
import type { PanelDef } from "../../types/panels"

// The owner's own choice for a saved widget in a browser that cannot keep its frame closed (ADR-0160): off until they have read the risk and the exact
// calls and given the passphrase; stopping it needs nothing. Shown only in such a browser.
const props = defineProps<{ panel: PanelDef }>()
const { isAllowed, remember, forget } = useWidgetAllowance()
const on = computed(() => isAllowed(props.panel))
const open = ref(false)
const busy = ref(false)
const problem = ref("")
async function allow() {
  const seen = props.panel
  busy.value = true
  problem.value = ""
  try {
    await WidgetsService.allow(seen)
    remember(seen)
    open.value = false
  } catch (e) {
    problem.value = errorMessage(e, WIDGET_ALLOW_FAILED)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-col items-start gap-2 text-[length:var(--text-small)]" data-test="widget-allow">
    <div v-if="on" class="flex flex-wrap items-center gap-2 text-muted">
      <span data-test="widget-allowed">{{ WIDGET_ALLOWED }}</span>
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="widget-allow-stop" @click="forget(panel.id)">{{ WIDGET_ALLOW_STOP }}</BaseButton>
    </div>
    <BaseButton v-else-if="!open" variant="secondary" size="sm" class-name="max-sm:!h-11" data-test="widget-allow-open" @click="open = true">{{ WIDGET_ALLOW }}</BaseButton>
    <div v-else class="flex w-full min-w-0 flex-col gap-2 rounded-[var(--radius-md)] bg-canvas p-3">
      <p class="m-0 text-secondary">{{ WIDGET_ALLOW_RISK }}</p>
      <PieceCalls :pieces="panel.pieces" data-test="widget-allow-readings" />
      <p class="m-0 text-muted">{{ WIDGET_ALLOW_SCOPE }}</p>
      <p v-if="problem" class="m-0 break-words text-state-error" role="alert">{{ problem }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="max-sm:!h-11" :loading="busy" data-test="widget-allow-confirm" @click="allow">{{ WIDGET_ALLOW_CONFIRM }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="busy" data-test="widget-allow-cancel" @click="open = false; problem = ''">Not now</BaseButton>
      </div>
    </div>
  </div>
</template>
