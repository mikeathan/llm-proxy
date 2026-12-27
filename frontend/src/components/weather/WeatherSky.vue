<script setup lang="ts">
import { computed, ref } from "vue"
import WeatherArt from "./WeatherArt.vue"
import { useElementWidth } from "../../composables/ui/useElementWidth"
import { HORIZON } from "../../constants/weatherArt"
import { WEATHER_HOURS_TABLE, skyLabel, weatherWord } from "../../constants/weatherOutlook"
import { horizonPath, hourColumns } from "../../utils/weather/art"
import { clockOf, degrees, outlookSentence } from "../../utils/weather/outlook"
import type { OutlookHour } from "../../types/weather"

// The hours ahead over one horizon: each hour's line art above it, its temperature, clock, weather word (where it changes) and chance of rain below. A narrow
// box shows every second hour, so nothing scrolls. The picture has a one-sentence name; a table for screen readers carries every hour.
const props = defineProps<{ hours: OutlookHour[] }>()
const box = ref<HTMLElement | null>(null)
const width = useElementWidth(box, 720)
const columns = computed(() => hourColumns(props.hours, width.value))
const grid = computed(() => ({ gridTemplateColumns: `repeat(${columns.value.length}, minmax(0, 1fr))` }))
const label = computed(() => skyLabel(clockOf(props.hours[0]!.time), clockOf(props.hours[props.hours.length - 1]!.time), outlookSentence(props.hours)))
</script>

<template>
  <div v-if="hours.length" ref="box" class="min-w-0 overflow-hidden" data-test="weather-sky">
    <div role="img" :aria-label="label" class="py-2 text-center font-mono text-[length:var(--text-small)]">
      <div class="grid items-end" :style="grid">
        <WeatherArt v-for="c in columns" :key="c.time" :condition="c.condition" :night="c.night" :rain="c.rain" class="mx-auto w-full max-w-16" />
      </div>
      <svg :viewBox="`0 0 ${width} ${HORIZON.height}`" :height="HORIZON.height" preserveAspectRatio="none" class="block w-full fill-none stroke-[rgb(var(--text-secondary))] opacity-50" data-test="horizon">
        <path :d="horizonPath(width)" />
      </svg>
      <div class="grid items-start" :style="grid">
        <div v-for="c in columns" :key="c.time" class="flex min-w-0 flex-col" data-test="weather-column">
          <span class="text-[length:var(--text-body)] font-semibold tabular-nums text-primary">{{ c.temperature }}</span>
          <span class="tabular-nums text-muted">{{ c.clock }}</span>
          <span class="min-h-[1.5em] break-words text-secondary">{{ c.word }}</span>
          <span class="min-h-[1.5em] tabular-nums text-accent-brand">{{ c.chance }}</span>
        </div>
      </div>
    </div>
    <table class="sr-only" data-test="weather-hours">
      <caption>{{ WEATHER_HOURS_TABLE }}</caption>
      <tbody>
        <tr v-for="h in hours" :key="h.time" data-test="weather-hour">
          <th scope="row">{{ clockOf(h.time) }}</th><td>{{ weatherWord(h.condition) }}</td><td>{{ degrees(h.temperature) }}</td><td>{{ h.rain === undefined ? "" : `${Math.round(h.rain)}% rain` }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
