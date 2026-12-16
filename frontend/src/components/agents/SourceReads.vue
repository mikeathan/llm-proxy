<script setup lang="ts">
import { computed, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SourceReadEditor from "./SourceReadEditor.vue"
import SourceDiscover from "./SourceDiscover.vue"
import { addCandidates, blankRead } from "../../domain/sources"
import { SOURCE_DATE_PLACES_HINT, SOURCE_READ_ADD, SOURCE_READS_EMPTY, SOURCE_READS_HINT, SOURCE_READS_LABEL } from "../../constants/panels"
import type { SourceCandidate, SourceCertificate, SourceForm, SourceProblem, SourceReadForm, SourceTestAnswer } from "../../types/panels"

// The Reads section of a source: its reads as a row of names, and the one that is chosen open below it. A source with many reads shows every name
// at once and only one editor, so nothing scrolls past. `test` is the answer of the read named in `testedRead`.
// `problems` are shown once Save was pressed (`shown`): the read tabs that need something are marked and the first of them opens.
const props = defineProps<{ modelValue: SourceForm; canTest: boolean; testing: boolean; test: SourceTestAnswer | null; testedRead: string; problems: readonly SourceProblem[]; shown: boolean; nudge: number; moved?: string[] }>()
const emit = defineEmits<{ (e: "update:modelValue", form: SourceForm): void; (e: "test", read: string): void; (e: "trust", certificate: SourceCertificate, retest: boolean): void }>()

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
const testOf = (r: SourceReadForm) => (props.test && props.testedRead === r.name.trim() ? props.test : null)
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
      <BaseButton variant="ghost" size="sm" icon="plus" :disabled="reads.length >= MAX_READS" data-test="source-read-add" @click="add">{{ SOURCE_READ_ADD }}</BaseButton>
    </div>
    <SourceDiscover :form="modelValue" :can-run="canTest" :room="room" :moved="moved" @add="addFound" @trust="emit('trust', $event, false)" />
    <p v-if="!reads.length" :class="['m-0 text-[length:var(--text-small)]', shown ? 'text-state-error' : 'text-muted']" data-test="source-reads-empty">{{ SOURCE_READS_EMPTY }}</p>
    <div v-else role="tablist" aria-label="Reads" class="flex flex-wrap gap-1" data-test="source-read-tabs">
      <button
        v-for="(r, i) in reads" :key="i" type="button" role="tab" :aria-selected="i === at"
        class="inline-flex min-h-8 items-center gap-2 rounded-[var(--radius-sm)] border px-2.5 font-mono text-[length:var(--text-small)] focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
        :class="[i === at ? 'border-accent-brand bg-surface-active text-primary' : 'border-hairline text-muted hover:bg-surface-hover hover:text-primary', shown && readProblems(i).length ? '!border-state-error' : '']"
        data-test="source-read-tab" @click="selected = i"
      >{{ label(r, i) }}<span v-if="r.fields.length" class="text-[length:var(--text-micro)] text-faint">{{ r.fields.length }}</span></button>
    </div>
    <div v-if="current" class="rounded-[var(--radius-md)] border border-hairline p-3">
      <SourceReadEditor
        :model-value="current" :index="at" :removable="reads.length > 1" :others="others" :can-test="canTest" :testing="testing && testedRead === current.name.trim()" :test="testOf(current)" :errors="errorsOf(at)"
        @update:model-value="setRead" @test="emit('test', current.name.trim())" @remove="remove" @trust="emit('trust', $event, true)"
      />
    </div>
  </section>
</template>
