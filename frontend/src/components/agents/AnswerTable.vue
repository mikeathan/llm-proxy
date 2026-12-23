<script setup lang="ts">
import { computed, ref } from "vue"
import { childPath, itemPath } from "../../domain/sources"
import { plainText } from "../../domain/answerExplorer"
import { EXPLORER_AS_CHART, EXPLORER_AS_LIST, EXPLORER_MORE, explorerMoreLeft, explorerColumnActions } from "../../constants/panels"
import type { AnswerColumnPick, AnswerTableShape } from "../../types/panels"

// A list of objects from a test's answer, as a table: one row per item, a page at a time, one column per plain key. A click on a cell picks that
// value (that row's), a click on a picked one unpicks it. With `charts` (the panel builder) a column can become a chart, by the first column of
// text (a date, a name), or a list.
const props = withDefaults(defineProps<{ list: readonly unknown[]; path: string; shape: AnswerTableShape; picked?: readonly string[]; charts?: boolean }>(), { picked: () => [], charts: false })
const emit = defineEmits<{ pick: [path: string, value: unknown]; unpick: [path: string]; column: [pick: AnswerColumnPick] }>()

const PAGE = 20
const MAX_CELL = 32
const shown = ref(PAGE)
const rows = computed(() => props.list.slice(0, shown.value).map((item) => item as Record<string, unknown>))
const hidden = computed(() => Math.max(props.list.length - shown.value, 0))
const cellPath = (i: number, col: string) => childPath(itemPath(props.path, props.list, i), col)
const isPicked = (i: number, col: string) => props.picked.includes(cellPath(i, col))
function toggle(i: number, col: string) {
  const p = cellPath(i, col)
  if (props.picked.includes(p)) emit("unpick", p)
  else emit("pick", p, rows.value[i]?.[col])
}
// The column a chart runs along: the first one whose values are text (a date, a name), when it is not the charted column itself.
const along = computed(() => props.shape.columns.find((c) => typeof (props.list[0] as Record<string, unknown>)[c] === "string"))
const numeric = (col: string) => typeof (props.list[0] as Record<string, unknown>)[col] === "number"
const chart = (col: string) => emit("column", { list: props.path, column: col, as: "chart", ...(along.value && along.value !== col ? { x: along.value } : {}) })
const asList = (col: string) => emit("column", { list: props.path, column: col, as: "list", ...(along.value && along.value !== col ? { x: along.value } : {}) })
</script>

<template>
  <div class="flex flex-col gap-1" data-test="answer-table">
    <div class="overflow-x-auto">
      <table class="w-full border-collapse font-mono text-[length:var(--text-small)]">
        <thead>
          <tr>
            <th v-for="c in shape.columns" :key="c" scope="col" class="whitespace-nowrap border-b border-hairline px-1.5 py-1 text-left font-medium text-muted">
              <span class="text-secondary">{{ c }}</span>
              <span v-if="charts" class="ml-1 inline-flex gap-1" role="group" :aria-label="explorerColumnActions(c)">
                <button v-if="numeric(c)" type="button" class="rounded-[var(--radius-sm)] px-1 text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2" data-test="answer-column-chart" @click="chart(c)">{{ EXPLORER_AS_CHART }}</button>
                <button type="button" class="rounded-[var(--radius-sm)] px-1 text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2" data-test="answer-column-list" @click="asList(c)">{{ EXPLORER_AS_LIST }}</button>
              </span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in rows" :key="i" class="border-t border-hairline">
            <td v-for="c in shape.columns" :key="c" class="p-0">
              <button
                type="button" :aria-pressed="isPicked(i, c)" :aria-label="isPicked(i, c) ? `Unpick ${cellPath(i, c)}` : `Pick ${cellPath(i, c)}`"
                :class="['block w-full min-h-8 max-sm:min-h-11 whitespace-nowrap px-1.5 text-left hover:bg-surface-active focus-visible:outline-none focus-visible:ring-2', isPicked(i, c) ? 'bg-surface-active text-state-success' : 'text-secondary']"
                data-test="answer-cell" @click="toggle(i, c)"
              >{{ r[c] === undefined ? "" : plainText(r[c], MAX_CELL) }}<template v-if="isPicked(i, c)"> ✓</template></button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <button
      v-if="hidden" type="button" class="self-start min-h-8 max-sm:min-h-11 rounded-[var(--radius-sm)] px-1 font-mono text-[length:var(--text-small)] text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2"
      data-test="answer-table-more" @click="shown += PAGE"
    >{{ EXPLORER_MORE }} <span class="text-faint">({{ explorerMoreLeft(hidden) }})</span></button>
  </div>
</template>
