<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SourceReadEditor from "./SourceReadEditor.vue"
import SourceDiscover from "./SourceDiscover.vue"
import { addCandidates, blankRead } from "../../domain/sources"
import {
  SOURCE_AUTH_LABEL, SOURCE_AUTH_LABELS, SOURCE_CANCEL, SOURCE_FIELD_ABOUT, SOURCE_FIELD_ABOUT_HINT, SOURCE_FIELD_HEADER, SOURCE_FIELD_NAME,
  SOURCE_FIELD_NAME_HINT, SOURCE_FIELD_SECRET, SOURCE_FIELD_URL, SOURCE_FIELD_URL_HINT, SOURCE_READ_ADD, SOURCE_READS_HINT, SOURCE_READS_LABEL, SOURCE_SAVE_ADD,
  SOURCE_SAVE_EDIT, SOURCE_SECRET_HOST_CHANGED, SOURCE_SECRET_KEEP, SOURCE_SECRET_NEW,
} from "../../constants/panels"
import type { HttpSource, SourceAuthKind, SourceCandidate, SourceForm, SourceReadForm, SourceTestAnswer } from "../../types/panels"
import type { ChoiceOption } from "../../types/ui"

// The add and edit form of one HTTP source: the service's address and sign-in, then its reads (ADR-0098). The key is typed here and sent once:
// the server seals it and never sends it back, so on an edit an empty box keeps the stored one, unless the address's host or the sign-in
// changed (a stored key goes only where it was given for). `test` is the answer of the read named in `testedRead`.
const props = defineProps<{ modelValue: SourceForm; current?: HttpSource; saving: boolean; testing: boolean; test: SourceTestAnswer | null; testedRead: string; error: string }>()
const emit = defineEmits<{ (e: "update:modelValue", form: SourceForm): void; (e: "save"): void; (e: "cancel"): void; (e: "test", read: string): void }>()

const MAX_READS = 16
const editing = computed(() => !!props.current)
const set = <K extends keyof SourceForm>(key: K, value: SourceForm[K]) => emit("update:modelValue", { ...props.modelValue, [key]: value })
const text = (key: "name" | "about" | "url" | "auth_header" | "secret") => computed({ get: () => props.modelValue[key], set: (v: string) => set(key, v) })
const name = text("name"), about = text("about"), url = text("url"), header = text("auth_header"), secret = text("secret")

const AUTH_OPTIONS: ChoiceOption[] = (["none", "bearer", "header"] as const).map((value) => ({ value, label: SOURCE_AUTH_LABELS[value] }))
const needsSecret = computed(() => props.modelValue.auth_kind !== "none")
const hostOf = (address: string): string => { try { return new URL(address).host.toLowerCase() } catch { return "" } }
const changedSignIn = computed(() => editing.value && (hostOf(props.modelValue.url) !== hostOf(props.current?.url ?? "")
  || props.modelValue.auth_kind !== props.current?.auth_kind || (props.modelValue.auth_kind === "header" && props.modelValue.auth_header.trim() !== (props.current?.auth_header ?? ""))))
const secretRequired = computed(() => needsSecret.value && (!editing.value || !props.current?.has_secret || changedSignIn.value))
const secretHint = computed(() => (changedSignIn.value && needsSecret.value && props.current?.has_secret ? SOURCE_SECRET_HOST_CHANGED : secretRequired.value ? SOURCE_SECRET_NEW : SOURCE_SECRET_KEEP))
const readsFilled = computed(() => props.modelValue.reads.length > 0 && props.modelValue.reads.every((r) => r.name.trim() !== "" && r.path.trim() !== ""))
const canSave = computed(() => {
  const f = props.modelValue
  return f.name.trim() !== "" && f.url.trim() !== "" && readsFilled.value && (f.auth_kind !== "header" || f.auth_header.trim() !== "") && (!secretRequired.value || f.secret !== "") && !props.saving
})
// A test needs the key typed, unless an edit keeps the stored one (the server uses it under the same rule as a save).
const canTest = computed(() => props.modelValue.url.trim() !== "" && (!secretRequired.value || props.modelValue.secret !== ""))

const setRead = (i: number, read: SourceReadForm) => set("reads", props.modelValue.reads.map((r, j) => (j === i ? read : r)))
// A read can follow another one that picks values and follows nothing itself (no chains of chains).
const othersOf = (i: number) => props.modelValue.reads.filter((r, j) => j !== i && r.name.trim() !== "" && !r.from && r.fields.some((f) => f.path.trim() !== "")).map((r) => r.name.trim())
const addRead = () => set("reads", [...props.modelValue.reads, blankRead()])
const removeRead = (i: number) => set("reads", props.modelValue.reads.filter((_, j) => j !== i))
const addFound = (picked: SourceCandidate[]) => set("reads", addCandidates(props.modelValue.reads, picked, MAX_READS))
const room = computed(() => MAX_READS - props.modelValue.reads.filter((r) => r.path.trim() !== "").length)
const testOf = (r: SourceReadForm) => (props.test && props.testedRead === r.name.trim() ? props.test : null)
</script>

<template>
  <form class="flex flex-col gap-4" data-test="source-form" @submit.prevent="canSave && emit('save')">
    <div class="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
      <FormField :label="SOURCE_FIELD_NAME" :hint="SOURCE_FIELD_NAME_HINT">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="name" type="text" class="form-control font-mono" placeholder="pihole" autocomplete="off" spellcheck="false" :disabled="editing" :aria-describedby="describedBy" data-test="source-name" />
        </template>
      </FormField>
      <FormField :label="SOURCE_FIELD_URL" :hint="SOURCE_FIELD_URL_HINT">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="url" type="url" class="form-control font-mono" placeholder="http://192.168.50.10:8096" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" data-test="source-url" />
        </template>
      </FormField>
    </div>
    <FormField :label="SOURCE_FIELD_ABOUT" :hint="SOURCE_FIELD_ABOUT_HINT">
      <template #default="{ id, describedBy }">
        <input :id="id" v-model="about" type="text" class="form-control" maxlength="200" placeholder="The home media server" autocomplete="off" :aria-describedby="describedBy" data-test="source-about" />
      </template>
    </FormField>

    <div class="flex flex-col gap-3">
      <div class="flex flex-col gap-1.5">
        <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_AUTH_LABEL }}</span>
        <SegmentedControl :model-value="modelValue.auth_kind" :options="AUTH_OPTIONS" :label="SOURCE_AUTH_LABEL" variant="compact" @update:model-value="set('auth_kind', $event as SourceAuthKind)" />
      </div>
      <div v-if="needsSecret" class="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <FormField v-if="modelValue.auth_kind === 'header'" :label="SOURCE_FIELD_HEADER">
          <template #default="{ id }">
            <input :id="id" v-model="header" type="text" class="form-control font-mono" placeholder="X-Api-Key" autocomplete="off" spellcheck="false" data-test="source-header" />
          </template>
        </FormField>
        <FormField :label="SOURCE_FIELD_SECRET" :hint="secretHint" :class="modelValue.auth_kind === 'header' ? '' : 'md:col-span-2'">
          <template #default="{ id, describedBy }">
            <input :id="id" v-model="secret" type="password" class="form-control font-mono" autocomplete="new-password" spellcheck="false" :aria-describedby="describedBy" data-test="source-secret" />
          </template>
        </FormField>
      </div>
    </div>

    <section class="flex flex-col gap-2" aria-labelledby="source-reads-label">
      <span id="source-reads-label" class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_READS_LABEL }}</span>
      <p class="m-0 text-[length:var(--text-small)] text-faint">{{ SOURCE_READS_HINT }}</p>
      <SourceDiscover :form="modelValue" :can-run="canTest" :room="room" @add="addFound" />
      <SourceReadEditor
        v-for="(r, i) in modelValue.reads" :key="i" :model-value="r" :index="i" :removable="modelValue.reads.length > 1" :others="othersOf(i)"
        :can-test="canTest" :testing="testing && testedRead === r.name.trim()" :test="testOf(r)"
        @update:model-value="setRead(i, $event)" @test="emit('test', r.name.trim())" @remove="removeRead(i)"
      />
      <div><BaseButton variant="ghost" size="sm" icon="plus" :disabled="modelValue.reads.length >= MAX_READS" data-test="source-read-add" @click="addRead">{{ SOURCE_READ_ADD }}</BaseButton></div>
    </section>

    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="source-form-error">{{ error }}</p>

    <div class="flex flex-wrap items-center gap-2">
      <BaseButton type="submit" variant="primary" class-name="max-sm:!h-11" :loading="saving" :disabled="!canSave" data-test="source-save">{{ editing ? SOURCE_SAVE_EDIT : SOURCE_SAVE_ADD }}</BaseButton>
      <BaseButton variant="ghost" class-name="max-sm:!h-11" data-test="source-cancel" @click="emit('cancel')">{{ SOURCE_CANCEL }}</BaseButton>
    </div>
  </form>
</template>
