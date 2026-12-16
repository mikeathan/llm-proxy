<script setup lang="ts">
import { computed, ref } from "vue"
import AnswerTable from "./AnswerTable.vue"
import { childPath, nameableKey } from "../../domain/sources"
import { shortText, tableShape } from "../../domain/answerExplorer"
import { EXPLORER_MORE, EXPLORER_PICK, EXPLORER_TABLE, EXPLORER_TREE, explorerMoreLeft } from "../../constants/panels"
import type { AnswerColumnPick } from "../../types/panels"

// The answer of a source test, drawn as a tree the owner picks values from: a click on a value picks it with its path, a click on a picked one
// unpicks it. Every key and value is the address's own text, shown as text. A key the path grammar cannot name is shown but not offered. A long
// list shows its items a page at a time, and a list of objects can be drawn as a table (AnswerTable), whose columns can become a chart when
// `charts` is set (the panel builder).
const props = withDefaults(defineProps<{ value: unknown; path?: string; name?: string | number; depth?: number; picked?: readonly string[]; charts?: boolean }>(), {
  path: "", name: undefined, depth: 0, picked: () => [], charts: false,
})
const emit = defineEmits<{ pick: [path: string, value: unknown]; unpick: [path: string]; column: [pick: AnswerColumnPick] }>()

const MAX_DEPTH = 8
const PAGE = 20
const MAX_TEXT = 80

const isList = computed(() => Array.isArray(props.value))
const isObject = computed(() => typeof props.value === "object" && props.value !== null && !isList.value)
const shown = ref(PAGE)
const children = computed<{ key: string | number; value: unknown; path: string; nameable: boolean }[]>(() => {
  if (isList.value) return (props.value as unknown[]).slice(0, shown.value).map((v, i) => ({ key: i, value: v, path: childPath(props.path, i), nameable: true }))
  if (!isObject.value) return []
  return Object.entries(props.value as Record<string, unknown>).map(([k, v]) => ({ key: k, value: v, path: childPath(props.path, k), nameable: nameableKey(k) }))
})
const hidden = computed(() => (isList.value ? Math.max((props.value as unknown[]).length - shown.value, 0) : 0))
const shape = computed(() => tableShape(props.value))
const asTable = ref(false)
const leafText = computed(() => shortText(props.value, MAX_TEXT))
const label = computed(() => (typeof props.name === "number" ? `[${props.name}]` : props.name))
const isPicked = computed(() => props.picked.includes(props.path))
const toggle = () => (isPicked.value ? emit("unpick", props.path) : emit("pick", props.path, props.value))
</script>

<template>
  <div class="answer-tree font-mono text-[length:var(--text-small)]" data-test="answer-tree">
    <template v-if="isObject || isList">
      <details :open="depth < 2">
        <summary class="cursor-pointer text-secondary">
          <span v-if="label !== undefined" class="text-primary">{{ label }}</span>
          <span class="text-faint"> {{ isList ? `list of ${(value as unknown[]).length}` : "{…}" }}</span>
          <button
            v-if="shape" type="button" class="ml-2 rounded-[var(--radius-sm)] px-1 text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2"
            :aria-pressed="asTable" data-test="answer-table-toggle" @click.prevent="asTable = !asTable"
          >{{ asTable ? EXPLORER_TREE : EXPLORER_TABLE }}</button>
        </summary>
        <AnswerTable
          v-if="shape && asTable" :list="value as unknown[]" :path="path" :shape="shape" :picked="picked" :charts="charts" class="ml-3 mt-1"
          @pick="(p, v) => emit('pick', p, v)" @unpick="emit('unpick', $event)" @column="emit('column', $event)"
        />
        <div v-else-if="depth < MAX_DEPTH" class="ml-3 border-l border-hairline pl-2">
          <template v-for="c in children" :key="c.key">
            <AnswerTree
              v-if="c.nameable" :value="c.value" :path="c.path" :name="c.key" :depth="depth + 1" :picked="picked" :charts="charts"
              @pick="(p, v) => emit('pick', p, v)" @unpick="emit('unpick', $event)" @column="emit('column', $event)"
            />
            <p v-else class="m-0 text-faint">{{ c.key }} (cannot be picked)</p>
          </template>
          <button
            v-if="hidden" type="button" class="min-h-8 rounded-[var(--radius-sm)] px-1 text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2"
            data-test="answer-more" @click="shown += PAGE"
          >{{ EXPLORER_MORE }} <span class="text-faint">({{ explorerMoreLeft(hidden) }})</span></button>
        </div>
      </details>
    </template>
    <button
      v-else type="button"
      :class="['flex w-full min-h-8 items-baseline gap-2 rounded-[var(--radius-sm)] px-1 text-left hover:bg-surface-active focus-visible:outline-none focus-visible:ring-2', isPicked ? 'bg-surface-active' : '']"
      :aria-label="isPicked ? `Unpick ${path}` : `Pick ${path}`" :aria-pressed="isPicked" data-test="answer-leaf" @click="toggle"
    >
      <span v-if="label !== undefined" class="text-primary">{{ label }}</span>
      <span class="text-secondary break-all">{{ leafText }}</span>
      <span v-if="isPicked" class="ml-auto text-state-success" data-test="answer-picked">✓</span>
      <span v-else class="ml-auto text-accent-info-text">{{ EXPLORER_PICK }}</span>
    </button>
  </div>
</template>
