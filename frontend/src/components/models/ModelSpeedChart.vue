<script setup lang="ts">
import { computed } from "vue"
import { formatTokenCount, formatTokenRate } from "../../utils/format/units"
import type { SpeedLine } from "../../types/modelTune"

// Tokens a second by the length of the chat, for the arguments a model has (grey) and the suggested ones (dashed, in the accent colour). The
// lengths are steps, evenly spaced; each has its column in the table under the chart, which holds every number the lines are drawn from.
const props = defineProps<{ title: string; lengths: number[]; lines: SpeedLine[] }>()

const HEADROOM = 1.1
const top = computed(() => Math.max(...props.lines.flatMap((l) => l.values)) * HEADROOM || 1)
const x = (i: number) => ((i + 0.5) / props.lengths.length) * 100
const y = (value: number) => (1 - value / top.value) * 100
const pathOf = (line: SpeedLine) => line.values.map((v, i) => `${x(i)},${y(v)}`).join(" ")
const ink = (line: SpeedLine) => (line.suggested ? "text-accent-info-text" : "text-muted")
</script>

<template>
  <figure class="m-0 flex min-w-0 flex-col gap-1.5" data-test="speed-chart">
    <figcaption class="text-[length:var(--text-small)] text-secondary">{{ title }}</figcaption>
    <div class="ml-28 border-0 border-b border-solid border-hairline">
      <div class="relative h-24" aria-hidden="true">
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" class="absolute inset-0 size-full">
          <polyline v-for="l in lines" :key="l.label" :class="ink(l)" :points="pathOf(l)" fill="none" stroke="currentColor" stroke-width="2" :stroke-dasharray="l.suggested ? '6 4' : undefined" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
        </svg>
        <template v-for="l in lines" :key="l.label">
          <span v-for="(v, i) in l.values" :key="i" :class="['absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-current', ink(l)]" :style="{ left: `${x(i)}%`, top: `${y(v)}%` }" />
        </template>
      </div>
    </div>
    <table class="w-full table-fixed border-collapse text-[length:var(--text-small)] tabular-nums">
      <caption class="sr-only">{{ title }}, by the length of the chat in tokens</caption>
      <thead>
        <tr class="text-muted">
          <th scope="col" class="w-28 p-0 text-left font-normal">Chat</th>
          <th v-for="n in lengths" :key="n" scope="col" class="p-0 text-center font-normal">{{ formatTokenCount(n) }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="l in lines" :key="l.label">
          <th scope="row" class="p-0 py-0.5 text-left font-normal text-secondary"><span aria-hidden="true" :class="['mr-1.5 inline-block w-3 border-0 border-t-2 border-current align-middle', l.suggested ? 'border-dashed' : 'border-solid', ink(l)]" />{{ l.label }}</th>
          <td v-for="(v, i) in l.values" :key="i" class="p-0 py-0.5 text-center text-primary">{{ formatTokenRate(v) }}</td>
        </tr>
      </tbody>
    </table>
  </figure>
</template>
