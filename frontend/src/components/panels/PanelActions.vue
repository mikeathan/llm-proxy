<script setup lang="ts">
import { ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { PanelsService } from "../../services/agents/panelsService"
import { isPassphraseRefused } from "../../services/httpClient"
import { useConfirm } from "../../composables/ui/useConfirm"
import { argsText } from "../../domain/panels"
import { errorMessage } from "../../utils/errors"
import { PANEL_ACTION_DONE, PANEL_ACTION_FAILED, PANEL_ACTION_RUN, PANEL_ACTIONS_LABEL, panelActionMessage, panelActionTitle } from "../../constants/panels"
import type { PanelAction } from "../../types/panels"

// A panel's buttons (ADR-0099). A press first shows the exact call (the label was drafted by the assistant, so the tool and its arguments are
// what the owner approves), then the server asks for the passphrase and runs the call once. What the tool answered is shown as plain text.
const props = defineProps<{ panelId: string; actions: PanelAction[] }>()
const emit = defineEmits<{ pressed: [] }>()
const { confirm } = useConfirm()

const pressing = ref(-1)
const answer = ref<{ ok: boolean; text: string; label: string } | null>(null)

async function press(i: number) {
  const a = props.actions[i]
  if (!a || pressing.value >= 0) return
  const ok = await confirm({ title: panelActionTitle(a.label), message: panelActionMessage(a.tool, argsText(a.args)), type: "warning", confirmText: PANEL_ACTION_RUN })
  if (!ok) return
  pressing.value = i
  answer.value = null
  try {
    const got = await PanelsService.press(props.panelId, i)
    answer.value = { ...got, label: a.label }
    emit("pressed")
  } catch (err) {
    if (!isPassphraseRefused(err)) answer.value = { ok: false, text: errorMessage(err, PANEL_ACTION_FAILED), label: a.label }
  } finally {
    pressing.value = -1
  }
}
</script>

<template>
  <div v-if="actions.length" class="flex flex-col gap-1.5" data-test="panel-actions">
    <div class="flex flex-wrap items-center gap-2" role="group" :aria-label="PANEL_ACTIONS_LABEL">
      <BaseButton
        v-for="(a, i) in actions"
        :key="i"
        variant="secondary"
        size="sm"
        class-name="min-h-11"
        :loading="pressing === i"
        :disabled="pressing >= 0"
        :title="a.tool"
        data-test="panel-action"
        @click="press(i)"
      >{{ a.label }}</BaseButton>
    </div>
    <p
      v-if="answer"
      class="m-0 break-words text-[length:var(--text-small)]"
      :class="answer.ok ? 'text-secondary' : 'text-state-error'"
      role="status"
      data-test="panel-action-answer"
    >{{ answer.label }}: {{ answer.ok ? PANEL_ACTION_DONE : PANEL_ACTION_FAILED }}<template v-if="answer.text"> · {{ answer.text }}</template></p>
  </div>
</template>
