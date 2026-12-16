<script setup lang="ts" generic="T extends object">
import BaseButton from "../common/buttons/BaseButton.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import { SIGN_IN_ADD_ROW, signInAddRowLabel, signInRemoveRowLabel } from "../../constants/signIn"
import type { SignInColumn } from "../../types/signIn"

// A short list of rows a sign-in step edits: its fields, headers, results or answers. Each row is a line of boxes on a wide screen and a small
// stacked card on a phone, with its own Remove; Add stops at `max`. Every box carries its column's name for a screen reader.
const props = defineProps<{ title: string; hint?: string; rows: readonly T[]; columns: readonly SignInColumn[]; blank: () => T; max: number; testId: string }>()
const emit = defineEmits<{ (e: "update:rows", rows: T[]): void }>()

const setCell = (i: number, key: string, value: unknown) => emit("update:rows", props.rows.map((r, j) => (j === i ? { ...r, [key]: value } : r)))
const remove = (i: number) => emit("update:rows", props.rows.filter((_, j) => j !== i))
const add = () => emit("update:rows", [...props.rows, props.blank()])
const cell = (row: T, key: string): unknown => (row as Record<string, unknown>)[key]
const text = (row: T, key: string): string => { const v = cell(row, key); return typeof v === "string" ? v : "" }
</script>

<template>
  <fieldset class="m-0 flex min-w-0 flex-col gap-2 border-0 p-0" :data-test="testId">
    <legend class="mb-1 p-0 text-[length:var(--text-small)] font-medium text-secondary">{{ title }}</legend>
    <p v-if="hint" class="m-0 -mt-1 text-[length:var(--text-micro)] text-faint">{{ hint }}</p>
    <ul v-if="rows.length" class="m-0 flex list-none flex-col gap-3 p-0 sm:gap-2">
      <li v-for="(row, i) in rows" :key="i" class="flex min-w-0 items-start gap-1 sm:items-center" :data-test="`${testId}-row`">
        <div class="grid min-w-0 flex-1 gap-1.5 border-l-2 border-hairline pl-2 sm:grid-cols-[var(--sign-in-cols)] sm:items-center sm:gap-2 sm:border-0 sm:pl-0" :style="{ '--sign-in-cols': columns.map((c) => c.width ?? 'minmax(0,1fr)').join(' ') }">
          <template v-for="c in columns" :key="c.key">
            <label v-if="c.kind === 'check'" class="flex min-h-11 items-center gap-2 text-[length:var(--text-small)] text-secondary sm:min-h-9">
              <input type="checkbox" class="h-4 w-4" :checked="cell(row, c.key) === true" @change="setCell(i, c.key, ($event.target as HTMLInputElement).checked)" />
              {{ c.label }}
            </label>
            <SelectInput v-else-if="c.kind === 'select'" :model-value="text(row, c.key)" :options="c.options ?? []" :label="`${c.label}, row ${i + 1}`" class="!h-11 w-full sm:!h-9" @update:model-value="setCell(i, c.key, $event)" />
            <input
              v-else
              :value="text(row, c.key)"
              type="text"
              :class="['form-control !h-11 w-full sm:!h-9', c.mono === false ? '' : 'font-mono']"
              :placeholder="c.placeholder ?? c.label"
              :aria-label="`${c.label}, row ${i + 1}`"
              autocomplete="off"
              spellcheck="false"
              @input="setCell(i, c.key, ($event.target as HTMLInputElement).value)"
            />
          </template>
        </div>
        <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="signInRemoveRowLabel(title, i)" class-name="flex-none max-sm:!h-11 max-sm:!w-11" @click="remove(i)" />
      </li>
    </ul>
    <BaseButton v-if="rows.length < max" variant="ghost" size="sm" icon="plus" :label="signInAddRowLabel(title)" class-name="self-start max-sm:!h-11" :data-test="`${testId}-add`" @click="add">{{ SIGN_IN_ADD_ROW }}</BaseButton>
  </fieldset>
</template>
