<script setup lang="ts">
import { computed } from "vue"
import { highLow, outlookSentence } from "../../utils/weather/outlook"
import type { OutlookDay, OutlookHour } from "../../types/weather"

// The weather ahead in one line for a card that has no room for the drawing: the day's high and low, then the sentence. Nothing when neither is known.
const props = defineProps<{ hours: OutlookHour[]; days: OutlookDay[] }>()
const range = computed(() => highLow(props.hours, props.days))
const sentence = computed(() => outlookSentence(props.hours))
</script>

<template>
  <p v-if="range || sentence" class="m-0 flex min-w-0 flex-wrap items-baseline gap-x-2 text-[length:var(--text-small)] text-secondary" data-test="weather-line">
    <span v-if="range" class="flex-none font-mono font-medium tabular-nums text-primary">{{ range }}</span><span class="min-w-0 break-words">{{ sentence }}</span>
  </p>
</template>
