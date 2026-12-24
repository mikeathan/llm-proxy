<script setup lang="ts">
import { computed } from "vue"
import DataTable from "../common/display/DataTable.vue"
import StatusTag from "../common/display/StatusTag.vue"
import { choicesByPlace } from "../../domain/modelTune"
import { TUNE_BY_ANSWERS, TUNE_GOALS, TUNE_RIGHT, TUNE_SPEED, TUNE_SPEED_HINT } from "../../constants/modelTune"
import type { DataTableColumn } from "../../types/ui"
import type { TuneChoice } from "../../types/modelTune"

// Right answers against speed, one numbered dot for each set of arguments whose answers were checked: up is better, right is faster. The table
// under it holds every number, so nothing is said by place or colour alone.
const props = defineProps<{ choices: TuneChoice[] }>()

const STEP = 10
const FULL = 100
/** Both axes begin a step below the lowest value, so close choices are told apart; the axis says where it begins. */
const from = (values: number[]) => Math.max(0, Math.floor(Math.min(...values) / STEP) * STEP - STEP)
const lowSpeed = computed(() => from(props.choices.map((c) => c.speed)))
const lowRight = computed(() => from(props.choices.map((c) => c.right)))
const share = (value: number, low: number) => `${((value - low) / (FULL - low)) * FULL}%`
const places = computed(() => choicesByPlace(props.choices))
const percent = (value: number) => `${Math.round(value)}%`

const COLUMNS: DataTableColumn<TuneChoice>[] = [
  { key: "label", label: "Arguments", value: (c) => `${c.number} ${c.label}` },
  { key: "right", label: TUNE_RIGHT, value: (c) => `${c.option.passed} of ${c.option.asked}` },
  { key: "speed", label: TUNE_SPEED, value: (c) => percent(c.speed) },
]
</script>

<template>
  <div class="flex flex-col gap-3" data-test="quality-chart">
    <div class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 text-[length:var(--text-small)] text-muted" aria-hidden="true">
      <div class="flex flex-col justify-between py-2 text-right tabular-nums"><span>100%</span><span>{{ percent(lowRight) }}</span></div>
      <div class="border-0 border-b border-l border-solid border-hairline p-4">
        <div class="relative h-40">
          <span
            v-for="place in places" :key="place[0]!.number" data-test="quality-dot"
            :class="['absolute grid h-6 min-w-6 -translate-x-1/2 translate-y-1/2 place-items-center rounded-full border border-solid px-1.5 font-medium tabular-nums',
              place.some((c) => c.option.goals?.length) ? 'border-accent-info bg-surface text-accent-info-text' : 'border-strong bg-surface text-secondary']"
            :style="{ left: share(place[0]!.speed, lowSpeed), bottom: share(place[0]!.right, lowRight) }"
          >{{ place.map((c) => c.number).join(", ") }}</span>
        </div>
      </div>
      <span />
      <div class="flex justify-between pt-1 tabular-nums"><span>{{ percent(lowSpeed) }}</span><span>{{ TUNE_SPEED }} →</span><span>100%</span></div>
    </div>
    <DataTable :columns="COLUMNS" :rows="choices" :row-key="(c: TuneChoice) => String(c.number)" :caption="TUNE_BY_ANSWERS">
      <template #cell-label="{ row }">
        <span class="flex min-w-0 gap-2">
          <span class="flex-none tabular-nums text-muted">{{ row.number }}</span>
          <span class="flex min-w-0 flex-col items-start gap-1">
            <span :class="['break-words', row.current ? '' : 'font-mono']">{{ row.label }}</span>
            <span v-if="row.option.goals?.length" class="flex flex-wrap gap-1"><StatusTag v-for="g in row.option.goals" :key="g" state="info" :label="TUNE_GOALS[g]" /></span>
          </span>
        </span>
      </template>
    </DataTable>
    <p class="m-0 text-[length:var(--text-small)] text-muted">{{ TUNE_SPEED_HINT }}</p>
  </div>
</template>
