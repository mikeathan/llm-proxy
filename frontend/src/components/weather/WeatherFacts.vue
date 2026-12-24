<script setup lang="ts">
import { computed } from "vue"
import { WEATHER_DAYS_LABEL, weatherWord } from "../../constants/weatherOutlook"
import { degrees, weatherFacts, weekdayShort } from "../../utils/weather/outlook"
import type { OutlookDay, OutlookHour } from "../../types/weather"

// What a day is planned by, under the drawing: the wind, the sun, the best dry hours, then the days after today.
const props = defineProps<{ hours: OutlookHour[]; days: OutlookDay[] }>()
const DAYS_SHOWN = 4
const facts = computed(() => weatherFacts(props.hours, props.days))
const after = computed(() => props.days.slice(1, 1 + DAYS_SHOWN))
</script>

<template>
  <div v-if="facts.length || after.length" class="flex min-w-0 flex-col gap-3 px-4 py-3 text-[length:var(--text-small)]" data-test="weather-facts">
    <dl v-if="facts.length" class="m-0 flex flex-wrap gap-x-8 gap-y-2">
      <div v-for="f in facts" :key="f.key" class="flex flex-col" :data-fact="f.key">
        <dt class="text-faint">{{ f.label }}</dt>
        <dd class="m-0 tabular-nums text-primary">{{ f.value }}<span v-if="f.note" class="ml-1 text-muted">{{ f.note }}</span></dd>
      </div>
    </dl>
    <ul v-if="after.length" class="m-0 grid list-none grid-cols-2 gap-x-8 gap-y-1 border-t border-hairline p-0 pt-3 lg:grid-cols-4" :aria-label="WEATHER_DAYS_LABEL" data-test="weather-days">
      <li v-for="d in after" :key="d.date" class="flex min-w-0 items-baseline gap-2">
        <span class="w-9 flex-none text-muted">{{ weekdayShort(d.date) }}</span>
        <span class="flex-none tabular-nums text-primary">{{ degrees(d.high) }}<span class="ml-1 text-faint">{{ degrees(d.low) }}</span></span>
        <span class="min-w-0 truncate text-secondary">{{ weatherWord(d.condition) }}</span>
      </li>
    </ul>
  </div>
</template>
