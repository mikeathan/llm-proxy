<script setup lang="ts">
import { computed, ref } from "vue"
import AnswerTable from "./AnswerTable.vue"
import { childPath, itemPath, nameableKey } from "../../domain/sources"
import { plainText, previewOf, tableShape } from "../../domain/answerExplorer"
import { EXPLORER_MORE, EXPLORER_PICK, EXPLORER_TABLE, EXPLORER_TREE, explorerMoreLeft } from "../../constants/panels"
import type { AnswerColumnPick } from "../../types/panels"

// The answer of a source test, drawn as a tree the owner picks values from: a click on a value picks it with its path, a click on a picked one
// unpicks it. Every key and value is the address's own text, shown as text. A key the path grammar cannot name is shown but not offered. A long
// list shows its items a page at a time, and a list of objects opens as a table (AnswerTable), whose columns can become a chart when `charts`
// is set (the panel builder); the tree is one click away. The answer itself has no row of its own: its keys are the first thing seen. A folded
// item says what it holds in one line (its first text and numbers), so the items of a list can be told apart without opening each. A value is
// written the way it reads (text without quotes), as a row of key and value; "+ pick" shows on the row under the pointer, and always on a touch screen.
const props = withDefaults(defineProps<{ value: unknown; path?: string; name?: string | number; depth?: number; picked?: readonly string[]; charts?: boolean }>(), {
  path: "", name: undefined, depth: 0, picked: () => [], charts: false,
})
const emit = defineEmits<{ pick: [path: string, value: unknown]; unpick: [path: string]; column: [pick: AnswerColumnPick] }>()

const MAX_DEPTH = 8
const PAGE = 20
const MAX_TEXT = 80

const isList = computed(() => Array.isArray(props.value))
const isObject = computed(() => typeof props.value === "object" && props.value !== null && !isList.value)
// The answer itself (no name) draws its keys straight away, without a folded row of its own.
const isRoot = computed(() => props.name === undefined && (isObject.value || isList.value))
const shown = ref(PAGE)
const children = computed<{ key: string | number; value: unknown; path: string; nameable: boolean }[]>(() => {
  if (isList.value) return (props.value as unknown[]).slice(0, shown.value).map((v, i, all) => ({ key: i, value: v, path: itemPath(props.path, all, i), nameable: true }))
  if (!isObject.value) return []
  return Object.entries(props.value as Record<string, unknown>).map(([k, v]) => ({ key: k, value: v, path: childPath(props.path, k), nameable: nameableKey(k) }))
})
const hidden = computed(() => (isList.value ? Math.max((props.value as unknown[]).length - shown.value, 0) : 0))
const shape = computed(() => tableShape(props.value))
const asTable = ref(shape.value !== null)
const open = ref(props.depth < 2)
const preview = computed(() => previewOf(props.value))
const leafText = computed(() => plainText(props.value, MAX_TEXT))
const isNumber = computed(() => typeof props.value === "number")
const isNothing = computed(() => props.value === null || props.value === undefined)
const label = computed(() => (typeof props.name === "number" ? `[${props.name}]` : props.name))
const isPicked = computed(() => props.picked.includes(props.path))
const toggle = () => (isPicked.value ? emit("unpick", props.path) : emit("pick", props.path, props.value))
const onToggle = (e: Event) => (open.value = (e.target as HTMLDetailsElement).open)
</script>

<template>
  <div class="answer-tree font-mono text-[length:var(--text-small)]" data-test="answer-tree">
    <template v-if="isObject || isList">
      <!-- The body of a branch: a table for a list of objects (when chosen), else its children a page at a time. -->
      <template v-if="isRoot && !isList">
        <template v-for="c in children" :key="c.key">
          <AnswerTree
            v-if="c.nameable" :value="c.value" :path="c.path" :name="c.key" :depth="depth + 1" :picked="picked" :charts="charts"
            @pick="(p, v) => emit('pick', p, v)" @unpick="emit('unpick', $event)" @column="emit('column', $event)"
          />
          <p v-else class="m-0 px-1 text-faint">{{ c.key }} (cannot be picked)</p>
        </template>
      </template>
      <details v-else :open="open" @toggle="onToggle">
        <summary class="answer-row cursor-pointer rounded-[var(--radius-sm)] px-1 hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2">
          <span v-if="label !== undefined" class="answer-key text-primary">{{ label }}</span>
          <span class="answer-value min-w-0 truncate text-faint" data-test="answer-preview">{{ preview }}</span>
          <button
            v-if="shape" type="button" class="ml-auto flex-none rounded-[var(--radius-sm)] px-1 text-accent-info-text hover:bg-surface-active focus-visible:outline-none focus-visible:ring-2"
            :aria-pressed="asTable" :aria-label="asTable ? `Show ${label ?? 'the list'} as a tree` : `Show ${label ?? 'the list'} as a table`" data-test="answer-table-toggle" @click.prevent="asTable = !asTable"
          >{{ asTable ? EXPLORER_TREE : EXPLORER_TABLE }}</button>
        </summary>
        <AnswerTable
          v-if="shape && asTable" :list="value as unknown[]" :path="path" :shape="shape" :picked="picked" :charts="charts" class="ml-3 mt-1"
          @pick="(p, v) => emit('pick', p, v)" @unpick="emit('unpick', $event)" @column="emit('column', $event)"
        />
        <div v-else-if="depth < MAX_DEPTH" class="ml-2 border-l border-hairline pl-2">
          <template v-for="c in children" :key="c.key">
            <AnswerTree
              v-if="c.nameable" :value="c.value" :path="c.path" :name="c.key" :depth="depth + 1" :picked="picked" :charts="charts"
              @pick="(p, v) => emit('pick', p, v)" @unpick="emit('unpick', $event)" @column="emit('column', $event)"
            />
            <p v-else class="m-0 px-1 text-faint">{{ c.key }} (cannot be picked)</p>
          </template>
          <button
            v-if="hidden" type="button" class="min-h-8 max-sm:min-h-11 rounded-[var(--radius-sm)] px-1 text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2"
            data-test="answer-more" @click="shown += PAGE"
          >{{ EXPLORER_MORE }} <span class="text-faint">({{ explorerMoreLeft(hidden) }})</span></button>
        </div>
      </details>
    </template>
    <button
      v-else type="button"
      :class="['answer-row answer-leaf w-full rounded-[var(--radius-sm)] px-1 text-left hover:bg-surface-active focus-visible:outline-none focus-visible:ring-2', isPicked ? 'bg-surface-active' : '']"
      :aria-label="isPicked ? `Unpick ${path}` : `Pick ${path}`" :aria-pressed="isPicked" data-test="answer-leaf" @click="toggle"
    >
      <span v-if="label !== undefined" class="answer-key text-secondary">{{ label }}</span>
      <span :class="['answer-value [overflow-wrap:anywhere]', isNumber ? 'tabular-nums text-primary' : isNothing ? 'text-faint' : 'text-primary']">{{ leafText }}</span>
      <span v-if="isPicked" class="ml-auto flex-none text-state-success" data-test="answer-picked">✓</span>
      <span v-else class="answer-pick ml-auto flex-none text-accent-info-text">{{ EXPLORER_PICK }}</span>
    </button>
  </div>
</template>

<style scoped>
/* A row is a key and its value, the keys of one level lined up; a long key or value wraps instead of pushing the pick off the row. */
.answer-row {
  display: flex;
  align-items: baseline;
  gap: 0.75rem;
  min-height: 2rem;
}
.answer-key {
  flex: 0 0 auto;
  min-width: 9rem;
  max-width: 45%;
  overflow-wrap: anywhere;
}
.answer-value {
  flex: 1 1 auto;
}
summary.answer-row {
  list-style: none;
}
summary.answer-row::-webkit-details-marker {
  display: none;
}
/* A folded branch says it opens: a small arrow that turns when it is open. */
summary.answer-row::before {
  content: "▸";
  flex: none;
  width: 0.75rem;
  margin-right: -0.5rem;
  color: rgb(var(--text-faint));
  transition: transform 120ms;
}
details[open] > summary.answer-row::before {
  transform: rotate(90deg);
}
.answer-leaf {
  padding-left: calc(0.25rem + 0.75rem - 0.5rem + 0.75rem);
}
@media (max-width: 639px) {
  .answer-key {
    min-width: 6rem;
  }
}
/* With a pointer that hovers, "+ pick" shows only on the row under it (or in focus), so a long answer reads as data, not as a column of buttons. */
@media (hover: hover) {
  .answer-pick {
    opacity: 0;
  }
  .answer-leaf:hover .answer-pick,
  .answer-leaf:focus-visible .answer-pick {
    opacity: 1;
  }
}
</style>
