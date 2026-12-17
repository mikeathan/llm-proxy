<script setup lang="ts">
import { computed, nextTick, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import Callout from "../common/feedback/Callout.vue"
import SourcePresets from "./SourcePresets.vue"
import SourceConnection from "./SourceConnection.vue"
import SourceReads from "./SourceReads.vue"
import SourceWatches from "./SourceWatches.vue"
import IdleNote from "./IdleNote.vue"
import TrustFindings from "./TrustFindings.vue"
import { sourceProblems, stillNeeded } from "../../domain/sourceChecks"
import { blankForm, formOfPreset } from "../../domain/sources"
import { secretsMoved } from "../../domain/signInSteps"
import { SIGN_IN_KEEP, SIGN_IN_RETYPE } from "../../constants/signIn"
import { formOfFound } from "../../domain/foundServices"
import {
  SOURCE_CANCEL, SOURCE_CONNECTION, SOURCE_DISCARD, SOURCE_REMOVE, SOURCE_SAVE_ADD, SOURCE_SAVE_EDIT, SOURCE_SECRET_HOST_CHANGED, SOURCE_SECRET_KEEP, SOURCE_SECRET_NEW,
  SOURCE_CHOOSE_AGAIN, SOURCE_KEY_ENDS_SOON_BODY, SOURCE_KEY_ENDS_SOON_TITLE, SOURCE_MAKE_PANEL, SOURCE_MAKE_PANEL_SAVE_FIRST, SOURCE_TURN_OFF, sourcePresetKeyLink, SOURCE_PRESET_KEY_LINK, SOURCE_TURN_ON, SOURCE_UNSAVED, connectionSummary,
} from "../../constants/panels"
import { toPanelBuilder } from "../../router/routes"
import type { FoundService, HttpSource, SourceCertificate, SourceForm, SourcePreset, SourceTestAnswer } from "../../types/panels"

// One source, open: a header (its name, where it is, on or off, Remove), then Connection (name, address, sign-in) and Reads, then a save row that
// appears once something changed. A saved source opens with Connection folded to one line; a new one opens it, because that is where it starts.
// The key is typed here and sent once: the server seals it and never sends it back, so on an edit an empty box keeps the stored one, unless the
// address's host or the sign-in changed (a stored key goes only where it was given for). `results` are the last tests by read name, `testedRead`
// the read tested last. A saved source with nothing unsaved links to the panel builder (ADR-0147); otherwise the same place says to save first.
// `sources` are the saved ones (the network group marks a service already added); `findOnOpen` looks for the endpoints at once, for a form opened
// on an address from the Network page.
const props = defineProps<{ modelValue: SourceForm; current?: HttpSource; dirty: boolean; saving: boolean; testing: boolean; testingRead: string; results: Record<string, SourceTestAnswer>; testedRead: string; error: string; presets?: SourcePreset[]; sources?: readonly HttpSource[]; findOnOpen?: boolean }>()
const emit = defineEmits<{
  (e: "update:modelValue", form: SourceForm): void
  (e: "save"): void
  (e: "discard"): void
  (e: "cancel"): void
  (e: "test", read: string): void
  (e: "test-all"): void
  (e: "remove"): void
  (e: "toggle"): void
}>()

const editing = computed(() => !!props.current)
const connectionOpen = ref(!props.current)
const needsSecret = computed(() => props.modelValue.auth_kind !== "none")
const hostOf = (address: string): string => { try { return new URL(address).host.toLowerCase() } catch { return "" } }
const changedSignIn = computed(() => editing.value && (hostOf(props.modelValue.url) !== hostOf(props.current?.url ?? "")
  || props.modelValue.auth_kind !== props.current?.auth_kind || ((props.modelValue.auth_kind === "header" || props.modelValue.auth_kind === "query") && props.modelValue.auth_header.trim() !== (props.current?.auth_header ?? ""))
  || (props.modelValue.auth_kind === "exchange" && (props.modelValue.token_path.trim() !== (props.current?.token_path ?? "") || props.modelValue.token_scheme.trim() !== (props.current?.token_scheme ?? "")))
  || (props.modelValue.auth_kind === "steps" && secretsMoved(props.current?.sign_in, props.modelValue.sign_in))))
const secretRequired = computed(() => needsSecret.value && (!editing.value || !props.current?.has_secret || changedSignIn.value))
const steps = computed(() => props.modelValue.auth_kind === "steps")
const secretHint = computed(() => (changedSignIn.value && needsSecret.value && props.current?.has_secret ? (steps.value ? SIGN_IN_RETYPE : SOURCE_SECRET_HOST_CHANGED) : secretRequired.value ? (steps.value ? "" : SOURCE_SECRET_NEW) : steps.value ? SIGN_IN_KEEP : SOURCE_SECRET_KEEP))
// What is still missing is never a silent disabled button: it is said in a line beside Save, and Save (pressed too early) marks each field.
const problems = computed(() => sourceProblems(props.modelValue, secretRequired.value))
const attempted = ref(false)
const nudge = ref(0)
const CONNECTION_FIELDS = ["name", "url", "header", "token", "secret", "cert", "steps"]
const connectionErrors = computed(() => {
  if (!attempted.value) return undefined
  const text = (field: string) => problems.value.find((p) => p.field === field)?.text
  return { name: text("name"), url: text("url"), header: text("header"), token: text("token"), secret: text("secret"), cert: text("cert"), steps: text("steps") }
})
// A new, blank form starts with a choice: a service found on the network, a known service, or any service by hand (`manual`). The form shows only
// after it; while it is still blank, Known services goes back. Once a known service is picked its help line (where to make the key, what reaches
// where) stays above. A found service fills the address and looks for its endpoints at once (`findNow`).
const manual = ref(false)
const findNow = ref(!!props.findOnOpen)
const blankNew = computed(() => !editing.value && blankForm(props.modelValue))
const choosing = computed(() => blankNew.value && !manual.value)
const preset = computed(() => props.presets?.find((p) => p.id === props.modelValue.preset))
const pick = (p: SourcePreset) => {
  emit("update:modelValue", formOfPreset(p))
  connectionOpen.value = true
}
const pickFound = (s: FoundService) => {
  emit("update:modelValue", formOfFound(s))
  connectionOpen.value = true
  findNow.value = true
}
const needed = computed(() => stillNeeded(problems.value))
function trySave() {
  if (props.saving) return
  if (!problems.value.length) return emit("save")
  attempted.value = true
  nudge.value += 1
  if (problems.value.some((p) => CONNECTION_FIELDS.includes(p.field))) connectionOpen.value = true
}
// A test needs the key typed, unless an edit keeps the stored one (the server uses it under the same rule as a save).
const typedAll = computed(() => (steps.value ? (props.modelValue.sign_in?.secrets ?? []).every((n) => (props.modelValue.secrets[n] ?? "") !== "") : props.modelValue.secret !== ""))
const canTest = computed(() => props.modelValue.url.trim() !== "" && (!secretRequired.value || typedAll.value))
const title = computed(() => props.current?.name || props.modelValue.name.trim() || "New source")
const summary = computed(() => connectionSummary(props.modelValue, !!props.current?.has_secret))
// "Trust this certificate" on a failed read puts the certificate in the form and tries that read again (a search for reads has no read to retry:
// it runs itself). Nothing is saved: the form is dirty until Save.
async function trust(certificate: SourceCertificate, read = "") {
  emit("update:modelValue", { ...props.modelValue, cert_pem: certificate.pem, cert_info: certificate })
  if (!read) return
  await nextTick()
  emit("test", read)
}
const showSave = computed(() => (props.dirty || !editing.value) && !choosing.value)
</script>

<template>
  <form class="flex min-w-0 flex-col gap-4" data-test="source-form" @submit.prevent="trySave">
    <header class="flex flex-wrap items-start justify-between gap-2">
      <div class="flex min-w-0 flex-col gap-0.5">
        <h3 class="m-0 truncate font-mono text-[length:var(--text-heading)] font-semibold text-primary">{{ title }}</h3>
        <p v-if="current" class="m-0 flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-muted">
          <span>{{ current.host }}</span>
          <span v-if="!current.enabled" class="text-state-running">off</span>
          <span v-if="dirty" class="text-state-running" data-test="source-unsaved">{{ SOURCE_UNSAVED }}</span>
        </p>
      </div>
      <div v-if="current" class="flex flex-wrap gap-1">
        <BaseButton variant="ghost" size="sm" :disabled="saving" data-test="source-toggle" @click="emit('toggle')">{{ current.enabled ? SOURCE_TURN_OFF : SOURCE_TURN_ON }}</BaseButton>
        <BaseButton variant="ghost" size="sm" :disabled="saving" data-test="source-remove" @click="emit('remove')">{{ SOURCE_REMOVE }}</BaseButton>
      </div>
    </header>

    <SourcePresets v-if="choosing" :presets="presets ?? []" :sources="sources" @pick="pick" @found="pickFound" @any="manual = true" @cancel="emit('cancel')" />
    <template v-else>
      <BaseButton v-if="blankNew" variant="ghost" size="sm" class-name="self-start -mt-2 max-sm:!h-11" data-test="source-choose-again" @click="manual = false">‹ {{ SOURCE_CHOOSE_AGAIN }}</BaseButton>
      <Callout v-if="preset && !editing" :title="preset.title" data-test="source-preset-help">
        <p class="m-0">{{ preset.key_help }} <a v-if="preset.key_url" :href="preset.key_url" target="_blank" rel="noopener noreferrer" class="text-accent underline" :aria-label="sourcePresetKeyLink(preset.title)" data-test="source-preset-key">{{ SOURCE_PRESET_KEY_LINK }} ↗</a></p>
        <p v-if="preset.note" class="m-0 mt-1 text-muted">{{ preset.note }}</p>
      </Callout>
      <Callout v-if="current?.key_ends_soon" tone="warning" :title="SOURCE_KEY_ENDS_SOON_TITLE" data-test="source-key-ends-soon">{{ SOURCE_KEY_ENDS_SOON_BODY }}</Callout>
      <TrustFindings v-if="current" :findings="current.findings" />
      <IdleNote v-if="current" kind="source" :name="current.name" />
      <SourceWatches v-if="current" :source="current" />
      <p v-if="current" class="m-0 text-[length:var(--text-small)]" data-test="source-make-panel">
        <RouterLink v-if="!dirty" :to="toPanelBuilder('new', { source: current.name })" class="text-accent-info-text underline">{{ SOURCE_MAKE_PANEL }} →</RouterLink>
        <span v-else class="text-muted">{{ SOURCE_MAKE_PANEL_SAVE_FIRST }}</span>
      </p>

      <Disclosure v-model:open="connectionOpen" quiet :title="SOURCE_CONNECTION" :summary="summary">
        <SourceConnection :model-value="modelValue" :editing="editing" :secret-hint="secretHint" :errors="connectionErrors" @update:model-value="emit('update:modelValue', $event)" />
      </Disclosure>

      <SourceReads :model-value="modelValue" :can-test="canTest" :testing="testing" :testing-read="testingRead" :results="results" :problems="problems" :shown="attempted" :nudge="nudge" :moved="current?.moved" :auto-find="findNow && !editing" @update:model-value="emit('update:modelValue', $event)" @test="emit('test', $event)" @test-all="emit('test-all')" @trust="(c, retest) => trust(c, retest ? testedRead : '')" />

    </template>

    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="source-form-error">{{ error }}</p>

    <div v-if="showSave" class="sticky bottom-0 -mx-1 flex flex-wrap items-center gap-2 border-t border-hairline bg-surface-raised px-1 py-3" data-test="source-save-row">
      <BaseButton type="submit" variant="primary" class-name="max-sm:!h-11" :loading="saving" :disabled="saving || (editing && !dirty)" data-test="source-save">{{ editing ? SOURCE_SAVE_EDIT : SOURCE_SAVE_ADD }}</BaseButton>
      <BaseButton v-if="editing" variant="ghost" class-name="max-sm:!h-11" data-test="source-discard" @click="emit('discard')">{{ SOURCE_DISCARD }}</BaseButton>
      <BaseButton v-else variant="ghost" class-name="max-sm:!h-11" data-test="source-cancel" @click="emit('cancel')">{{ SOURCE_CANCEL }}</BaseButton>
      <p v-if="needed" :class="['m-0 text-[length:var(--text-small)]', attempted ? 'text-state-error' : 'text-muted']" :role="attempted ? 'alert' : undefined" data-test="source-needed">{{ needed }}</p>
    </div>
  </form>
</template>
