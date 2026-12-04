<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SourceTestResult from "./SourceTestResult.vue"
import { labelOf } from "../../domain/sources"
import { SOURCE_FROM_HINT, SOURCE_FROM_LABEL, SOURCE_FROM_NONE } from "../../constants/agentHousekeeping"
import { SOURCE_UNIT_HINT, SOURCE_FIELD_ADD, SOURCE_FIELDS_HINT, SOURCE_FIELDS_LABEL, SOURCE_READ_NAME, SOURCE_READ_PATH, SOURCE_READ_TEST } from "../../constants/panels"
import type { SourceReadForm, SourceTestAnswer } from "../../types/panels"

// One read of the source form: its name, its path under the address, and the values to pick out — typed, or clicked in the answer of a test.
const props = defineProps<{ modelValue: SourceReadForm; index: number; removable: boolean; canTest: boolean; testing: boolean; test: SourceTestAnswer | null; others?: string[] }>()
const emit = defineEmits<{ (e: "update:modelValue", read: SourceReadForm): void; (e: "test"): void; (e: "remove"): void }>()

const MAX_FIELDS = 16
const set = <K extends keyof SourceReadForm>(key: K, value: SourceReadForm[K]) => emit("update:modelValue", { ...props.modelValue, [key]: value })
const name = computed({ get: () => props.modelValue.name, set: (v: string) => set("name", v) })
const path = computed({ get: () => props.modelValue.path, set: (v: string) => set("path", v) })
const from = computed({ get: () => props.modelValue.from, set: (v: string) => set("from", v) })
const n = computed(() => props.index + 1)

function setField(i: number, key: "label" | "path" | "unit", value: string) {
  set("fields", props.modelValue.fields.map((f, j) => (j === i ? { ...f, [key]: value } : f)))
}
const addField = () => set("fields", [...props.modelValue.fields, { label: "", path: "", unit: "" }])
const removeField = (i: number) => set("fields", props.modelValue.fields.filter((_, j) => j !== i))
function pick(p: string) {
  if (props.modelValue.fields.some((f) => f.path === p) || props.modelValue.fields.length >= MAX_FIELDS) return
  set("fields", [...props.modelValue.fields, { label: labelOf(p), path: p, unit: "" }])
}
const testable = computed(() => props.canTest && !props.testing && props.modelValue.name.trim() !== "" && props.modelValue.path.trim() !== "")
</script>

<template>
  <fieldset class="m-0 flex flex-col gap-2 rounded-[var(--radius-md)] border border-hairline p-3" data-test="source-read">
    <legend class="px-1 text-[length:var(--text-small)] font-medium text-secondary">Read {{ n }}</legend>
    <div class="grid gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto] md:items-center">
      <input v-model="name" type="text" class="form-control font-mono" placeholder="counts" :aria-label="`${SOURCE_READ_NAME} ${n}`" autocomplete="off" spellcheck="false" data-test="source-read-name" />
      <input v-model="path" type="text" class="form-control font-mono" placeholder="/Items/Counts" :aria-label="`${SOURCE_READ_PATH} of read ${n}`" autocomplete="off" spellcheck="false" data-test="source-read-path" />
      <div class="flex gap-1">
        <BaseButton variant="secondary" size="sm" :loading="testing" :disabled="!testable" data-test="source-read-test" @click="emit('test')">{{ SOURCE_READ_TEST }}</BaseButton>
        <BaseButton v-if="removable" variant="ghost" size="sm" icon="close" icon-only :label="`Remove read ${n}`" @click="emit('remove')" />
      </div>
    </div>
    <div v-if="others?.length" class="flex flex-wrap items-center gap-2" data-test="source-read-from">
      <label class="text-[length:var(--text-small)] font-medium text-secondary" :for="`read-from-${n}`">{{ SOURCE_FROM_LABEL }}</label>
      <select :id="`read-from-${n}`" v-model="from" class="form-control w-auto font-mono">
        <option value="">{{ SOURCE_FROM_NONE }}</option>
        <option v-for="o in others" :key="o" :value="o">{{ o }}</option>
      </select>
      <span v-if="from" class="text-[length:var(--text-micro)] text-faint">{{ SOURCE_FROM_HINT }}</span>
    </div>
    <SourceTestResult v-if="test" :test="test" pickable @pick="pick" />
    <div class="flex flex-col gap-2">
      <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_FIELDS_LABEL }}</span>
      <p class="m-0 text-[length:var(--text-small)] text-faint">{{ SOURCE_FIELDS_HINT }}</p>
      <p v-if="modelValue.fields.length" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="source-unit-hint">{{ SOURCE_UNIT_HINT }}</p>
      <div v-for="(f, i) in modelValue.fields" :key="i" class="grid grid-cols-2 items-center gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_minmax(0,0.7fr)_auto]" data-test="source-field-row">
        <input :value="f.label" type="text" class="form-control col-span-2 md:col-span-1" placeholder="Label" :aria-label="`Label of value ${i + 1}, read ${n}`" autocomplete="off" @input="setField(i, 'label', ($event.target as HTMLInputElement).value)" />
        <input :value="f.path" type="text" class="form-control col-span-2 font-mono md:col-span-1" placeholder="MovieCount" :aria-label="`Path of value ${i + 1}, read ${n}`" autocomplete="off" spellcheck="false" @input="setField(i, 'path', ($event.target as HTMLInputElement).value)" />
        <input :value="f.unit ?? ''" type="text" class="form-control" placeholder="Unit" :aria-label="`Unit of value ${i + 1}, read ${n}`" autocomplete="off" spellcheck="false" data-test="source-field-unit" @input="setField(i, 'unit', ($event.target as HTMLInputElement).value)" />
        <BaseButton variant="ghost" size="sm" icon="close" icon-only class-name="col-span-2 justify-self-end md:col-span-1" :label="`Remove value ${i + 1}, read ${n}`" @click="removeField(i)" />
      </div>
      <div><BaseButton variant="ghost" size="sm" icon="plus" :disabled="modelValue.fields.length >= MAX_FIELDS" data-test="source-field-add" @click="addField">{{ SOURCE_FIELD_ADD }}</BaseButton></div>
    </div>
  </fieldset>
</template>
