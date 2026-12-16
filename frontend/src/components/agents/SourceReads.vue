<script setup lang="ts">
import { computed, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SourceReadEditor from "./SourceReadEditor.vue"
import SourceDiscover from "./SourceDiscover.vue"
import { addCandidates, blankRead } from "../../domain/sources"
import { SOURCE_DATE_PLACES_HINT, SOURCE_READ_ADD, SOURCE_READ_FAILED, SOURCE_READ_NOT_TESTED, SOURCE_READS_EMPTY, SOURCE_READS_HINT, SOURCE_READS_LABEL, SOURCE_TEST_ALL } from "../../constants/panels"
import { formatBytes } from "../../utils/format/formatters"
import type { SourceCandidate, SourceCertificate, SourceForm, SourceProblem, SourceReadForm, SourceTestAnswer } from "../../types/panels"

// The Reads section of a source: its reads as a list, each with how its last test went (worked, failed, not tested) and how large its answer
// was, and the one that is chosen open below it. A source with many reads shows every read at once and only one editor, so nothing scrolls
// past; Test all tests each read in turn. `results` are the last tests by read name; `testingRead` is the read being tested now.
// `problems` are shown once Save was pressed (`shown`): the reads that need something are marked and the first of them opens.
// `autoFind` (a service just picked from the network) has Find reads look at once.
const props = defineProps<{ modelValue: SourceForm; canTest: boolean; testing: boolean; testingRead: string; results: Record<string, SourceTestAnswer>; problems: readonly SourceProblem[]; shown: boolean; nudge: number; moved?: string[]; autoFind?: boolean }>()
const emit = defineEmits<{ (e: "update:modelValue", form: SourceForm): void; (e: "test", read: string): void; (e: "test-all"): void; (e: "trust", certificate: SourceCertificate, retest: boolean): void }>()

const MAX_READS = 16
const selected = ref(0)
const reads = computed(() => props.modelValue.reads)
const current = computed(() => reads.value[Math.min(selected.value, reads.value.length - 1)])
const at = computed(() => Math.min(selected.value, reads.value.length - 1))
// A source opened afresh gets a new instance (the page keys it), so it starts on its first read.

// The date places are explained where they are in use (a known service's reads, or one the owner typed), not on every source.
const usesDates = computed(() => reads.value.some((r) => r.path.includes("{date:")))

const readProblems = (i: number) => props.problems.filter((p) => p.read === i)
const errorsOf = (i: number) => (props.shown ? { name: readProblems(i).find((p) => p.field === "read-name")?.text, path: readProblems(i).find((p) => p.field === "read-path")?.text, body: readProblems(i).find((p) => p.field === "read-body")?.text } : undefined)
// Pressing Save with something missing opens the first read that needs it.
watch(() => props.nudge, () => {
  const first = props.problems.find((p) => p.read !== undefined)
  if (first?.read !== undefined) selected.value = first.read
})

const setReads = (next: SourceReadForm[]) => emit("update:modelValue", { ...props.modelValue, reads: next })
const setRead = (read: SourceReadForm) => setReads(reads.value.map((r, j) => (j === at.value ? read : r)))
// A read can follow another one that picks values and follows nothing itself (no chains of chains).
const others = computed(() => reads.value.filter((r, j) => j !== at.value && r.name.trim() !== "" && !r.from && r.fields.some((f) => f.path.trim() !== "")).map((r) => r.name.trim()))
function add() {
  setReads([...reads.value, blankRead()])
  selected.value = reads.value.length
}
function remove() {
  setReads(reads.value.filter((_, j) => j !== at.value))
  selected.value = Math.max(0, at.value - 1)
}
function addFound(picked: SourceCandidate[]) {
  const before = reads.value.filter((r) => r.path.trim() !== "").length
  setReads(addCandidates(reads.value, picked, MAX_READS))
  selected.value = before
}
const room = computed(() => MAX_READS - reads.value.filter((r) => r.path.trim() !== "").length)
const testOf = (r: SourceReadForm): SourceTestAnswer | null => props.results[r.name.trim()] ?? null
type ReadState = "ok" | "failed" | "untested"
const stateOf = (r: SourceReadForm): ReadState => { const t = testOf(r); return !t ? "untested" : t.ok ? "ok" : "failed" }
const DOT: Record<ReadState, string> = { ok: "bg-state-success", failed: "bg-state-error", untested: "bg-surface-hover" }
/** How a read's last test went, in a word or a size. */
function outcomeOf(r: SourceReadForm): string {
  const t = testOf(r)
  if (!t) return SOURCE_READ_NOT_TESTED
  if (!t.ok) return SOURCE_READ_FAILED
  return t.size ? formatBytes(t.size) : ""
}
const testable = computed(() => props.canTest && !props.testing && reads.value.some((r) => r.name.trim() !== "" && r.path.trim() !== ""))
const label = (r: SourceReadForm, i: number) => r.name.trim() || `Read ${i + 1}`
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="source-reads-label" data-test="source-reads">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-col">
        <span id="source-reads-label" class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_READS_LABEL }}</span>
        <span class="text-[length:var(--text-small)] text-faint">{{ SOURCE_READS_HINT }}</span>
        <span v-if="usesDates" class="text-[length:var(--text-micro)] text-faint" data-test="source-date-hint">{{ SOURCE_DATE_PLACES_HINT }}</span>
      </div>
      <div class="flex flex-wrap gap-1">
        <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" :loading="testing && !!testingRead" :disabled="!testable" data-test="source-test-all" @click="emit('test-all')">{{ SOURCE_TEST_ALL }}</BaseButton>
        <BaseButton variant="ghost" size="sm" icon="plus" :disabled="reads.length >= MAX_READS" data-test="source-read-add" @click="add">{{ SOURCE_READ_ADD }}</BaseButton>
      </div>
    </div>
    <SourceDiscover :form="modelValue" :can-run="canTest" :room="room" :moved="moved" :auto-run="autoFind" @add="addFound" @trust="emit('trust', $event, false)" />
    <p v-if="!reads.length" :class="['m-0 text-[length:var(--text-small)]', shown ? 'text-state-error' : 'text-muted']" data-test="source-reads-empty">{{ SOURCE_READS_EMPTY }}</p>
    <div v-else role="tablist" aria-label="Reads" class="flex flex-col gap-1" data-test="source-read-tabs">
      <button
        v-for="(r, i) in reads" :key="i" type="button" role="tab" :aria-selected="i === at"
        class="grid min-h-9 grid-cols-[minmax(0,10rem)_minmax(0,1fr)_auto] items-center gap-3 rounded-[var(--radius-sm)] border px-2.5 py-1 text-left text-[length:var(--text-small)] focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 max-sm:grid-cols-[minmax(0,1fr)_auto]"
        :class="[i === at ? 'border-accent-brand bg-surface-active text-primary' : 'border-hairline text-muted hover:bg-surface-hover hover:text-primary', shown && readProblems(i).length ? '!border-state-error' : '']"
        :data-state="stateOf(r)" data-test="source-read-tab" @click="selected = i"
      >
        <span class="flex min-w-0 items-center gap-2 font-mono"><span :class="['size-2 shrink-0 rounded-full', DOT[stateOf(r)], testingRead === r.name.trim() ? 'animate-pulse' : '']" aria-hidden="true" /><span class="truncate" data-test="source-read-tab-name">{{ label(r, i) }}</span></span>
        <span class="min-w-0 truncate font-mono text-[length:var(--text-micro)] text-faint max-sm:hidden" :title="testOf(r)?.asked ?? r.path">{{ stateOf(r) === "failed" ? testOf(r)?.problem : testOf(r)?.asked ?? r.path }}</span>
        <span class="whitespace-nowrap text-[length:var(--text-micro)] text-faint">
          <template v-if="r.fields.length">{{ r.fields.length }} picked · </template>{{ outcomeOf(r) }}
        </span>
      </button>
    </div>
    <div v-if="current" class="rounded-[var(--radius-md)] border border-hairline p-3">
      <SourceReadEditor
        :model-value="current" :index="at" :removable="reads.length > 1" :others="others" :can-test="canTest" :testing="testing && testingRead === current.name.trim()" :test="testOf(current)" :errors="errorsOf(at)"
        @update:model-value="setRead" @test="emit('test', current.name.trim())" @remove="remove" @trust="emit('trust', $event, true)"
      />
    </div>
  </section>
</template>
