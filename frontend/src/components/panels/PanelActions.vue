<script setup lang="ts">
import { nextTick, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { PanelsService } from "../../services/agents/panelsService"
import { isPassphraseRefused } from "../../services/httpClient"
import { useConfirm } from "../../composables/ui/useConfirm"
import { argsText } from "../../domain/panels"
import { errorMessage } from "../../utils/errors"
import {
  PANEL_ACTION_CANCEL,
  PANEL_ACTION_DONE,
  PANEL_ACTION_FAILED,
  PANEL_ACTION_NEXT,
  PANEL_ACTION_RUN,
  PANEL_ACTIONS_LABEL,
  PANEL_INPUT_MAX,
  panelActionFormLabel,
  panelActionMessage,
  panelActionMissing,
  panelActionNotNumber,
  panelActionTitle,
} from "../../constants/panels"
import type { PanelAction } from "../../types/panels"

// A panel's buttons (ADR-0099). A press first shows the exact call (the label was drafted by the assistant, so the tool and its arguments are
// what the owner approves), then the server asks for the passphrase and runs the call once. What the tool answered is shown as plain text.
// A button that asks for values opens a small form first: the owner types them, and the confirmation shows the call with them filled in.
const props = defineProps<{ panelId: string; actions: PanelAction[] }>()
const emit = defineEmits<{ pressed: [] }>()
const { confirm } = useConfirm()

const pressing = ref(-1)
// True while a confirmation is open: the press is not "running" yet, but a second click must not open a second confirmation.
const confirming = ref(false)
const answer = ref<{ ok: boolean; text: string; label: string } | null>(null)
// The button whose values are being typed, its values as typed, and what is wrong with them.
const asking = ref(-1)
const typed = ref<Record<string, string | number>>({})
const problem = ref("")
const form = ref<HTMLFormElement | null>(null)

async function press(i: number) {
  const a = props.actions[i]
  if (!a || pressing.value >= 0 || confirming.value) return
  if (a.inputs?.length) {
    asking.value = i
    typed.value = Object.fromEntries(a.inputs.map((x) => [x.name, ""]))
    problem.value = ""
    await nextTick()
    form.value?.querySelector<HTMLInputElement>("input")?.focus()
    return
  }
  await run(i)
}

// valuesOf turns what was typed into the values sent: text trimmed, a number as a number. It says what is wrong instead when a value is
// missing or is not a number; the server checks them again.
function valuesOf(a: PanelAction): Record<string, string | number> | string {
  const out: Record<string, string | number> = {}
  for (const x of a.inputs ?? []) {
    // A number field gives a number (or "" when empty), so the value is read as text first.
    const raw = String(typed.value[x.name] ?? "").trim()
    if (!raw) return panelActionMissing(x.label)
    if (x.kind === "number") {
      const n = Number(raw)
      if (!Number.isFinite(n)) return panelActionNotNumber(x.label)
      out[x.name] = n
    } else {
      out[x.name] = raw
    }
  }
  return out
}

async function submit() {
  const i = asking.value
  const a = props.actions[i]
  if (!a) return
  const values = valuesOf(a)
  if (typeof values === "string") {
    problem.value = values
    return
  }
  asking.value = -1
  await run(i, values)
}

async function run(i: number, values?: Record<string, string | number>) {
  const a = props.actions[i]
  if (!a) return
  const call = values ? { ...(a.args ?? {}), ...values } : a.args
  confirming.value = true
  let ok: boolean
  try {
    ok = await confirm({ title: panelActionTitle(a.label), message: panelActionMessage(a.tool, argsText(call)), type: "warning", confirmText: PANEL_ACTION_RUN })
  } finally {
    confirming.value = false
  }
  if (!ok) return
  pressing.value = i
  answer.value = null
  try {
    const got = values ? await PanelsService.press(props.panelId, i, values) : await PanelsService.press(props.panelId, i)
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
        :disabled="pressing >= 0 || confirming"
        :aria-expanded="a.inputs?.length ? asking === i : undefined"
        :title="a.tool"
        data-test="panel-action"
        @click="press(i)"
      >{{ a.label }}</BaseButton>
    </div>
    <form
      v-if="asking >= 0 && actions[asking]"
      ref="form"
      class="flex flex-wrap items-end gap-2"
      :aria-label="panelActionFormLabel(actions[asking]!.label)"
      novalidate
      data-test="panel-action-form"
      @submit.prevent="submit"
      @keydown.escape.stop="asking = -1"
    >
      <label v-for="x in actions[asking]!.inputs" :key="x.name" class="flex min-w-[8rem] flex-1 flex-col gap-1 text-[length:var(--text-small)] text-secondary">
        {{ x.label }}
        <input
          v-model="typed[x.name]"
          :type="x.kind === 'number' ? 'number' : 'text'"
          :inputmode="x.kind === 'number' ? 'decimal' : 'text'"
          :maxlength="x.kind === 'number' ? undefined : PANEL_INPUT_MAX"
          class="form-control"
          autocomplete="off"
          data-test="panel-action-input"
        />
      </label>
      <BaseButton type="submit" variant="primary" size="sm" class-name="min-h-11" data-test="panel-action-next">{{ PANEL_ACTION_NEXT }}</BaseButton>
      <BaseButton variant="ghost" size="sm" class-name="min-h-11" data-test="panel-action-cancel" @click="asking = -1">{{ PANEL_ACTION_CANCEL }}</BaseButton>
      <p v-if="problem" role="alert" class="m-0 w-full text-[length:var(--text-small)] text-state-error" data-test="panel-action-form-problem">{{ problem }}</p>
    </form>
    <p
      v-if="answer"
      class="m-0 break-words text-[length:var(--text-small)]"
      :class="answer.ok ? 'text-secondary' : 'text-state-error'"
      role="status"
      data-test="panel-action-answer"
    >{{ answer.label }}: {{ answer.ok ? PANEL_ACTION_DONE : PANEL_ACTION_FAILED }}<template v-if="answer.text"> · {{ answer.text }}</template></p>
  </div>
</template>
