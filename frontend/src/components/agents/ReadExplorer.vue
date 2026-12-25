<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import SearchInput from "../common/forms/SearchInput.vue"
import AnswerTree from "./AnswerTree.vue"
import { searchAnswer } from "../../domain/answerExplorer"
import { EXPLORER_NO_HITS, EXPLORER_PICK, EXPLORER_SEARCH, explorerHitCount } from "../../constants/panels"
import type { AnswerColumnPick, AnswerHit } from "../../types/panels"

// The read explorer (plan panels-redesign-and-read-explorer, F1), shared by a source's test and the panel builder: a search over the answer's
// keys and values, and the answer as a tree whose lists of objects can be tables. Picking and unpicking are the caller's: `picked` are the paths
// already chosen, `base` is the root of every path ('' on a source, 'answer' in the builder). The answer is the service's own text.
const props = withDefaults(defineProps<{ answer: unknown; base?: string; picked?: readonly string[]; charts?: boolean }>(), { base: "", picked: () => [], charts: false })
const emit = defineEmits<{ pick: [path: string, value: unknown]; unpick: [path: string]; column: [pick: AnswerColumnPick] }>()

const SEARCH_DELAY_MS = 150
const typed = ref("")
const question = ref("")
let timer: ReturnType<typeof setTimeout> | undefined
watch(typed, (next) => {
  clearTimeout(timer)
  timer = setTimeout(() => (question.value = next), SEARCH_DELAY_MS)
})
onBeforeUnmount(() => clearTimeout(timer))

const hits = computed<AnswerHit[]>(() => searchAnswer(props.answer, question.value, props.base))
// A hit's value, read again from the answer only when it is picked: the hit list keeps the short text.
function valueAt(path: string): unknown {
  const steps = path.slice(props.base.length).match(/[^.[\]]+/g) ?? []
  return steps.reduce<unknown>((at, step) => (at && typeof at === "object" ? (at as Record<string, unknown>)[step] : undefined), props.answer)
}
const toggle = (h: AnswerHit) => (props.picked.includes(h.path) ? emit("unpick", h.path) : emit("pick", h.path, valueAt(h.path)))
</script>

<template>
  <div class="flex flex-col gap-2" data-test="read-explorer">
    <SearchInput v-model="typed" :label="EXPLORER_SEARCH" />
    <template v-if="question.trim()">
      <p class="m-0 text-[length:var(--text-micro)] text-faint" data-test="explorer-hit-count">{{ hits.length ? explorerHitCount(hits.length) : EXPLORER_NO_HITS }}</p>
      <ul v-if="hits.length" class="m-0 flex max-h-80 list-none flex-col overflow-auto p-0 font-mono text-[length:var(--text-small)]" aria-label="Values found">
        <li v-for="h in hits" :key="h.path">
          <button
            type="button" :aria-pressed="picked.includes(h.path)" :aria-label="picked.includes(h.path) ? `Unpick ${h.path}` : `Pick ${h.path}`"
            :class="['flex w-full min-h-8 max-sm:min-h-11 items-baseline gap-2 rounded-[var(--radius-sm)] px-1 text-left hover:bg-surface-active focus-visible:outline-none focus-visible:ring-2', picked.includes(h.path) ? 'bg-surface-active' : '']"
            data-test="explorer-hit" @click="toggle(h)"
          >
            <span class="min-w-0 truncate text-faint" :title="h.path">{{ h.path }}</span>
            <span class="text-secondary [overflow-wrap:anywhere]">{{ h.text }}</span>
            <span v-if="picked.includes(h.path)" class="ml-auto text-state-success">✓</span>
            <span v-else class="ml-auto shrink-0 text-accent-info-text">{{ EXPLORER_PICK }}</span>
          </button>
        </li>
      </ul>
    </template>
    <div v-else class="max-h-96 overflow-auto">
      <AnswerTree :value="answer" :path="base" :picked="picked" :charts="charts" @pick="(p, v) => emit('pick', p, v)" @unpick="emit('unpick', $event)" @column="emit('column', $event)" />
    </div>
  </div>
</template>
