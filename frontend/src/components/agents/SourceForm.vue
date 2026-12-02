<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SourceTestResult from "./SourceTestResult.vue"
import {
  SOURCE_AUTH_LABEL, SOURCE_AUTH_LABELS, SOURCE_CANCEL, SOURCE_FIELD_ABOUT, SOURCE_FIELD_ABOUT_HINT, SOURCE_FIELD_ADD, SOURCE_FIELD_HEADER, SOURCE_FIELD_NAME,
  SOURCE_FIELD_NAME_HINT, SOURCE_FIELD_SECRET, SOURCE_FIELD_URL, SOURCE_FIELD_URL_HINT, SOURCE_FIELDS_HINT, SOURCE_FIELDS_LABEL, SOURCE_SAVE_ADD, SOURCE_SAVE_EDIT,
  SOURCE_SECRET_HOST_CHANGED, SOURCE_SECRET_KEEP, SOURCE_SECRET_NEW, SOURCE_TEST,
} from "../../constants/panels"
import type { HttpSource, SourceAuthKind, SourceForm, SourceTestAnswer } from "../../types/panels"
import type { ChoiceOption } from "../../types/ui"

// The add and edit form of one HTTP source. The key is typed here and sent once: the server seals it and never sends it back, so on an edit an
// empty box keeps the stored one, unless the address's host or the sign-in changed (a stored key goes only where it was given for).
const props = defineProps<{ modelValue: SourceForm; current?: HttpSource; saving: boolean; testing: boolean; test: SourceTestAnswer | null; error: string }>()
const emit = defineEmits<{ (e: "update:modelValue", form: SourceForm): void; (e: "save"): void; (e: "cancel"): void; (e: "test"): void }>()

const MAX_FIELDS = 16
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
const canSave = computed(() => {
  const f = props.modelValue
  return f.name.trim() !== "" && f.url.trim() !== "" && (f.auth_kind !== "header" || f.auth_header.trim() !== "") && (!secretRequired.value || f.secret !== "") && !props.saving
})
const canTest = computed(() => !props.testing && props.modelValue.url.trim() !== "" && (!needsSecret.value || props.modelValue.secret !== ""))

function setField(i: number, key: "label" | "path" | "unit", value: string) {
  set("fields", props.modelValue.fields.map((f, j) => (j === i ? { ...f, [key]: value } : f)))
}
const addField = () => set("fields", [...props.modelValue.fields, { label: "", path: "", unit: "" }])
const removeField = (i: number) => set("fields", props.modelValue.fields.filter((_, j) => j !== i))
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
          <input :id="id" v-model="url" type="url" class="form-control font-mono" placeholder="http://pi.hole/api/stats/summary" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" data-test="source-url" />
        </template>
      </FormField>
    </div>
    <FormField :label="SOURCE_FIELD_ABOUT" :hint="SOURCE_FIELD_ABOUT_HINT">
      <template #default="{ id, describedBy }">
        <input :id="id" v-model="about" type="text" class="form-control" maxlength="200" placeholder="Ad blocker totals for today" autocomplete="off" :aria-describedby="describedBy" data-test="source-about" />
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

    <fieldset class="m-0 flex flex-col gap-2 border-0 p-0">
      <legend class="mb-1 p-0 text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_FIELDS_LABEL }}</legend>
      <p class="m-0 text-[length:var(--text-small)] text-faint">{{ SOURCE_FIELDS_HINT }}</p>
      <div v-for="(f, i) in modelValue.fields" :key="i" class="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)_minmax(0,0.7fr)_auto] items-center gap-2" data-test="source-field-row">
        <input :value="f.label" type="text" class="form-control" placeholder="Label" :aria-label="`Label of value ${i + 1}`" autocomplete="off" @input="setField(i, 'label', ($event.target as HTMLInputElement).value)" />
        <input :value="f.path" type="text" class="form-control font-mono" placeholder="data.temp" :aria-label="`Path of value ${i + 1}`" autocomplete="off" spellcheck="false" @input="setField(i, 'path', ($event.target as HTMLInputElement).value)" />
        <input :value="f.unit ?? ''" type="text" class="form-control" placeholder="Unit" :aria-label="`Unit of value ${i + 1}`" autocomplete="off" @input="setField(i, 'unit', ($event.target as HTMLInputElement).value)" />
        <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="`Remove value ${i + 1}`" @click="removeField(i)" />
      </div>
      <div><BaseButton variant="ghost" size="sm" icon="plus" :disabled="modelValue.fields.length >= MAX_FIELDS" data-test="source-field-add" @click="addField">{{ SOURCE_FIELD_ADD }}</BaseButton></div>
    </fieldset>

    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="source-form-error">{{ error }}</p>
    <SourceTestResult v-if="test" :test="test" />

    <div class="flex flex-wrap items-center gap-2">
      <BaseButton type="submit" variant="primary" class-name="max-sm:!h-11" :loading="saving" :disabled="!canSave" data-test="source-save">{{ editing ? SOURCE_SAVE_EDIT : SOURCE_SAVE_ADD }}</BaseButton>
      <BaseButton variant="secondary" class-name="max-sm:!h-11" :loading="testing" :disabled="!canTest" data-test="source-test-form" @click="emit('test')">{{ SOURCE_TEST }}</BaseButton>
      <BaseButton variant="ghost" class-name="max-sm:!h-11" data-test="source-cancel" @click="emit('cancel')">{{ SOURCE_CANCEL }}</BaseButton>
    </div>
  </form>
</template>
