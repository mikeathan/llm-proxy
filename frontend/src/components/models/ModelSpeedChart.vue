<script setup lang="ts">
import { computed } from "vue"
import { formatTokenCount, formatTokenRate } from "../../utils/format/units"
import type { SpeedLine } from "../../types/modelTune"

// Tokens a second for each length of chat: a bar for the arguments a model has (grey) and one for the suggested ones (in the accent colour), with its
// number at its end. The bars of one chart share a scale that begins at 0, so a small difference looks small.
const props = defineProps<{ title: string; lengths: number[]; lines: SpeedLine[] }>()

const top = computed(() => Math.max(...props.lines.flatMap((l) => l.values)) || 1)
const width = (value: number) => `${(value / top.value) * 100}%`
const ink = (line: SpeedLine) => (line.suggested ? "text-accent-info-text" : "text-muted")
</script>

<template>
  <figure class="m-0 flex min-w-0 flex-col gap-2.5 text-[length:var(--text-small)]" data-test="speed-chart">
    <figcaption class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
      <span class="font-medium text-primary">{{ title }}</span>
      <span v-if="lines.length > 1" class="flex flex-wrap gap-x-3 text-secondary" aria-hidden="true">
        <span v-for="l in lines" :key="l.label" class="flex items-center gap-1.5"><span :class="['size-2 rounded-[2px] bg-current', ink(l)]" />{{ l.label }}</span>
      </span>
    </figcaption>
    <ul class="m-0 flex list-none flex-col gap-2.5 p-0">
      <li v-for="(n, i) in lengths" :key="n" class="grid grid-cols-[5.5rem_minmax(0,1fr)] items-center gap-2">
        <span class="text-secondary">{{ formatTokenCount(n) }} tokens</span>
        <span class="flex min-w-0 flex-col gap-0.5">
          <span v-for="l in lines" :key="l.label" class="grid grid-cols-[minmax(0,1fr)_3rem] items-center gap-2">
            <span class="sr-only">{{ l.label }}:</span>
            <span aria-hidden="true" :class="['block h-2.5 rounded-r bg-current', ink(l)]" :style="{ width: width(l.values[i]!) }" data-test="speed-bar" />
            <span class="text-right tabular-nums text-primary">{{ formatTokenRate(l.values[i]!) }}</span>
          </span>
        </span>
      </li>
    </ul>
  </figure>
</template>
