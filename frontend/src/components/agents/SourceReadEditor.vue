<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"
import SourceTestResult from "./SourceTestResult.vue"
import { labelOf } from "../../domain/sources"
import { unitOf } from "../../domain/answerExplorer"
import { SOURCE_FROM_HINT, SOURCE_FROM_LABEL, SOURCE_FROM_NONE } from "../../constants/agentHousekeeping"
import { SOURCE_FIELDS_LABEL, SOURCE_METHOD_LABELS, SOURCE_PATH_ADD, SOURCE_PATH_ADVANCED, SOURCE_READ_BODY, SOURCE_READ_BODY_HINT, SOURCE_READ_METHOD, SOURCE_READ_NAME, SOURCE_READ_PATH, SOURCE_READ_TEST, SOURCE_UNIT_HINT, SOURCE_VALUES_NONE } from "../../constants/panels"
import type { SourceCertificate, SourceMethod, SourceReadForm, SourceTestAnswer } from "../../types/panels"

// The one read that is open in a source: its name, its path under the address, a test, and the values it picks out of the answer. Values are
// picked by clicking them in the answer a test shows; a path can also be typed (under Advanced). Each picked value has a label and a unit.
const props = defineProps<{ modelValue: SourceReadForm; index: number; removable: boolean; canTest: boolean; testing: boolean; test: SourceTestAnswer | null; others?: string[]; errors?: { name?: string; path?: string; body?: string } }>()
const emit = defineEmits<{ (e: "update:modelValue", read: SourceReadForm): void; (e: "test"): void; (e: "remove"): void; (e: "trust", certificate: SourceCertificate): void }>()

const MAX_FIELDS = 16
const set = <K extends keyof SourceReadForm>(key: K, value: SourceReadForm[K]) => emit("update:modelValue", { ...props.modelValue, [key]: value })
const name = computed({ get: () => props.modelValue.name, set: (v: string) => set("name", v) })
const path = computed({ get: () => props.modelValue.path, set: (v: string) => set("path", v) })
const from = computed({ get: () => props.modelValue.from, set: (v: string) => set("from", v) })
const method = computed({ get: () => props.modelValue.method, set: (v: SourceMethod) => set("method", v) })
const body = computed({ get: () => props.modelValue.body, set: (v: string) => set("body", v) })
// A read that follows another stays a GET: only its path takes the first read's values, a body is fixed.
const canPost = computed(() => !props.modelValue.from)
const n = computed(() => props.index + 1)
const typed = ref("")

function setField(i: number, key: "label" | "unit", value: string) {
  set("fields", props.modelValue.fields.map((f, j) => (j === i ? { ...f, [key]: value } : f)))
}
const removeField = (i: number) => set("fields", props.modelValue.fields.filter((_, j) => j !== i))
function pick(p: string) {
  if (props.modelValue.fields.some((f) => f.path === p) || props.modelValue.fields.length >= MAX_FIELDS) return
  set("fields", [...props.modelValue.fields, { label: labelOf(p), path: p, unit: unitOf(p) }])
}
// Clicking a picked value again in the answer unpicks it.
const unpick = (p: string) => set("fields", props.modelValue.fields.filter((f) => f.path !== p))
const picked = computed(() => props.modelValue.fields.map((f) => f.path))
function addTyped() {
  pick(typed.value.trim())
  typed.value = ""
}
const testable = computed(() => props.canTest && !props.testing && props.modelValue.name.trim() !== "" && props.modelValue.path.trim() !== "")
</script>

<template>
  <div class="flex flex-col gap-3" data-test="source-read">
    <div class="grid gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto] md:items-end">
      <FormField :label="SOURCE_READ_NAME" :error="errors?.name">
        <template #default="{ id, describedBy }"><input :id="id" v-model="name" type="text" class="form-control font-mono" placeholder="counts" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" :aria-invalid="errors?.name ? 'true' : undefined" data-test="source-read-name" /></template>
      </FormField>
      <FormField :label="SOURCE_READ_PATH" :error="errors?.path">
        <template #default="{ id, describedBy }"><input :id="id" v-model="path" type="text" class="form-control font-mono" placeholder="/Items/Counts" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" :aria-invalid="errors?.path ? 'true' : undefined" data-test="source-read-path" /></template>
      </FormField>
      <div class="flex gap-1">
        <BaseButton variant="secondary" size="sm" :loading="testing" :disabled="!testable" data-test="source-read-test" @click="emit('test')">{{ SOURCE_READ_TEST }}</BaseButton>
        <BaseButton v-if="removable" variant="ghost" size="sm" icon="close" icon-only :label="`Remove read ${n}`" data-test="source-read-remove" @click="emit('remove')" />
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2" data-test="source-read-method">
      <label class="text-[length:var(--text-small)] font-medium text-secondary" :for="`read-method-${n}`">{{ SOURCE_READ_METHOD }}</label>
      <select :id="`read-method-${n}`" v-model="method" class="form-control w-auto font-mono" :disabled="!canPost && method === 'GET'" data-test="source-read-method-select">
        <option v-for="m in (['GET', 'POST'] as const)" :key="m" :value="m">{{ SOURCE_METHOD_LABELS[m] }}</option>
      </select>
    </div>
    <div v-if="method === 'POST'" class="flex flex-col gap-1" data-test="source-read-body">
      <FormField :label="SOURCE_READ_BODY" :hint="SOURCE_READ_BODY_HINT" :error="errors?.body">
        <template #default="{ id, describedBy }">
          <textarea :id="id" v-model="body" rows="4" class="form-control font-mono text-[length:var(--text-small)]" placeholder='{"query":"{ series { title } }"}' spellcheck="false" autocomplete="off" :aria-describedby="describedBy" :aria-invalid="errors?.body ? 'true' : undefined" data-test="source-read-body-text"></textarea>
        </template>
      </FormField>
    </div>

    <div v-if="others?.length" class="flex flex-wrap items-center gap-2" data-test="source-read-from">
      <label class="text-[length:var(--text-small)] font-medium text-secondary" :for="`read-from-${n}`">{{ SOURCE_FROM_LABEL }}</label>
      <select :id="`read-from-${n}`" v-model="from" class="form-control w-auto font-mono">
        <option value="">{{ SOURCE_FROM_NONE }}</option>
        <option v-for="o in others" :key="o" :value="o">{{ o }}</option>
      </select>
      <span v-if="from" class="text-[length:var(--text-micro)] text-faint">{{ SOURCE_FROM_HINT }}</span>
    </div>

    <SourceTestResult v-if="test" :test="test" pickable :picked="picked" @pick="pick" @unpick="unpick" @trust="emit('trust', $event)" />

    <div class="flex flex-col gap-2">
      <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_FIELDS_LABEL }}</span>
      <p v-if="!modelValue.fields.length" class="m-0 text-[length:var(--text-small)] text-faint" data-test="source-values-none">{{ SOURCE_VALUES_NONE }}</p>
      <p v-if="modelValue.fields.length" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="source-unit-hint">{{ SOURCE_UNIT_HINT }}</p>
      <div v-for="(f, i) in modelValue.fields" :key="f.path" class="grid grid-cols-[minmax(0,1fr)_6rem_auto] items-center gap-2" data-test="source-field-row">
        <div class="flex min-w-0 flex-col gap-0.5">
          <input :value="f.label" type="text" class="form-control" placeholder="Label" :aria-label="`Label of ${f.path}`" autocomplete="off" @input="setField(i, 'label', ($event.target as HTMLInputElement).value)" />
          <span class="truncate font-mono text-[length:var(--text-micro)] text-faint" :title="f.path">{{ f.path }}</span>
        </div>
        <input :value="f.unit ?? ''" type="text" class="form-control" placeholder="Unit" :aria-label="`Unit of ${f.path}`" autocomplete="off" spellcheck="false" data-test="source-field-unit" @input="setField(i, 'unit', ($event.target as HTMLInputElement).value)" />
        <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="`Remove ${f.label || f.path}`" @click="removeField(i)" />
      </div>
      <details class="text-[length:var(--text-small)]">
        <summary class="cursor-pointer text-muted">{{ SOURCE_PATH_ADVANCED }}</summary>
        <div class="mt-2 flex gap-2">
          <input v-model="typed" type="text" class="form-control font-mono" placeholder="MovieCount" aria-label="Path of a value" autocomplete="off" spellcheck="false" data-test="source-field-path" @keydown.enter.prevent="addTyped" />
          <BaseButton variant="secondary" size="sm" :disabled="typed.trim() === '' || modelValue.fields.length >= MAX_FIELDS" data-test="source-field-add" @click="addTyped">{{ SOURCE_PATH_ADD }}</BaseButton>
        </div>
      </details>
    </div>
  </div>
</template>
