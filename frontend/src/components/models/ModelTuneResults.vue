<script setup lang="ts">
import { computed } from "vue"
import DataTable from "../common/display/DataTable.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import StatusTag from "../common/display/StatusTag.vue"
import ModelQualityChart from "./ModelQualityChart.vue"
import ModelSpeedChart from "./ModelSpeedChart.vue"
import { isOutdatedTune, speedLines, tuneChoices, tuneRows } from "../../domain/modelTune"
import { formatMegabytes, formatTokenRate } from "../../utils/format/units"
import { TUNE_AS_NOW, TUNE_BY_ANSWERS, TUNE_BY_ARGS, TUNE_BY_LENGTH, TUNE_BY_LENGTH_HINT, TUNE_CARD_FREE, TUNE_MEMORY, TUNE_OUTDATED, TUNE_OUTDATED_HINT, TUNE_READS, TUNE_WRITES } from "../../constants/modelTune"
import type { DataTableColumn } from "../../types/ui"
import type { ModelTuneView, TuneRow } from "../../types/modelTune"

// What a tune measured: how many answers were right at which speed, how fast each set of arguments reads and writes and the memory it takes, and how both speeds fall as a chat gets
// longer. Every bar has its number beside it. What the model has now, what is suggested and what is out of date are named, not only coloured.
const props = defineProps<{ view: ModelTuneView }>()

const rows = computed(() => tuneRows(props.view))
const choices = computed(() => (isOutdatedTune(props.view) ? [] : tuneChoices(props.view)))
const reading = computed(() => speedLines(rows.value, "read_per_second"))
const writing = computed(() => speedLines(rows.value, "write_per_second"))
const fastest = computed(() => ({ read: Math.max(...rows.value.map((r) => r.read)), write: Math.max(...rows.value.map((r) => r.write)) }))
const memory = (r: TuneRow) => (r.memoryMb ? formatMegabytes(r.memoryMb) : "")
const cardFree = (r: TuneRow) => (r.cardFreeMb === null ? "" : formatMegabytes(r.cardFreeMb))
const columns = computed<DataTableColumn<TuneRow>[]>(() => [
  { key: "label", label: "Arguments", value: (r) => r.label },
  { key: "read", label: TUNE_READS, value: (r) => formatTokenRate(r.read) },
  { key: "write", label: TUNE_WRITES, value: (r) => formatTokenRate(r.write) },
  { key: "memory", label: TUNE_MEMORY, value: memory },
  ...(rows.value.some((r) => r.cardFreeMb !== null) ? [{ key: "card", label: TUNE_CARD_FREE, value: cardFree }] : []),
])
const share = (r: TuneRow, by: "read" | "write") => `${(r[by] / fastest.value[by]) * 100 || 0}%`
const barInk = (r: TuneRow) => (r.outdated ? "text-muted opacity-50" : "text-accent-info-text")
</script>

<template>
  <div v-if="rows.length" class="flex flex-col gap-4" data-test="tune-results">
    <section v-if="choices.length" class="flex flex-col gap-2" :aria-label="TUNE_BY_ANSWERS">
      <MicroLabel>{{ TUNE_BY_ANSWERS }}</MicroLabel>
      <ModelQualityChart :choices="choices" />
    </section>
    <section class="flex flex-col gap-2" :aria-label="TUNE_BY_ARGS">
      <MicroLabel>{{ TUNE_BY_ARGS }}</MicroLabel>
      <DataTable :columns="columns" :rows="rows" :row-key="(r: TuneRow) => r.key" :caption="TUNE_BY_ARGS">
        <template #cell-label="{ row }">
          <span class="flex min-w-0 flex-col items-start gap-1">
            <span :class="['break-words', row.label === TUNE_AS_NOW ? '' : 'font-mono']">{{ row.label }}</span>
            <StatusTag v-if="row.suggested" state="info" :label="row.tag" />
            <StatusTag v-if="row.outdated" state="neutral" :label="TUNE_OUTDATED" :title="TUNE_OUTDATED_HINT" />
            <span v-if="row.failure" class="break-words text-[length:var(--text-small)] text-muted">{{ row.failure }}</span>
          </span>
        </template>
        <template v-for="by in (['read', 'write'] as const)" :key="by" #[`cell-${by}`]="{ row }">
          <span v-if="!row.failure" class="flex min-w-24 flex-col gap-1 tabular-nums">
            {{ formatTokenRate(row[by]) }}
            <span aria-hidden="true" :class="['block h-2 rounded-r bg-current', barInk(row)]" :style="{ width: share(row, by) }" data-test="tune-bar" />
          </span>
          <span v-else class="text-muted">—</span>
        </template>
        <template #cell-memory="{ row }"><span class="whitespace-nowrap">{{ memory(row) || "—" }}</span></template>
        <template #cell-card="{ row }"><span class="whitespace-nowrap">{{ cardFree(row) || "—" }}</span></template>
      </DataTable>
    </section>
    <section v-if="reading.lengths.length > 1" class="flex flex-col gap-2" :aria-label="TUNE_BY_LENGTH">
      <MicroLabel>{{ TUNE_BY_LENGTH }}</MicroLabel>
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ TUNE_BY_LENGTH_HINT }}</p>
      <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,240px),1fr))] gap-5">
        <ModelSpeedChart :title="TUNE_READS" :lengths="reading.lengths" :lines="reading.lines" />
        <ModelSpeedChart :title="TUNE_WRITES" :lengths="writing.lengths" :lines="writing.lines" />
      </div>
    </section>
  </div>
</template>
