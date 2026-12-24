<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import LoadingState from "../../common/feedback/LoadingState.vue"
import WeatherFacts from "../../weather/WeatherFacts.vue"
import WeatherSky from "../../weather/WeatherSky.vue"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useWeatherCard } from "../../../composables/dashboard/useWeatherCard"
import { weatherWord } from "../../../constants/weatherOutlook"
import { WEATHER_CARD_CHECK, WEATHER_CARD_OFFLINE, WEATHER_CARD_READING, WEATHER_CARD_RETRY, WEATHER_CARD_SET_UP, weatherCardFeels, weatherCardOld } from "../../../constants/weatherCard"
import { toSettings } from "../../../router/routes"
import { degrees, highLow, outlookOfReading, outlookSentence } from "../../../utils/weather/outlook"

// Dashboard card · Weather: the next hour large with the outlook in a sentence, then the hours as one drawn sky, then what a day is planned by and the days
// after (on a large card), from the service's own cache (ADR-0092; the card never forces a fetch). The sky and the facts are the brief's own, so the weather
// looks the same in both. Not set up, a missing or refused key and an unreachable service are told apart in words with the one place to fix each, and a
// forecast that cannot be had is never drawn as fine weather. A value the service did not give is left out, not shown as zero.
const size = useCardSize()
const { reading, error, load } = useWeatherCard()
const ok = computed(() => (reading.value?.state === "ok" ? reading.value : null))
const outlook = computed(() => (ok.value ? outlookOfReading(ok.value) : { hours: [], days: [] }))
const first = computed(() => outlook.value.hours[0])
const feels = computed(() => { const h = first.value; return h?.feelsLike !== undefined && degrees(h.feelsLike) !== degrees(h.temperature) ? degrees(h.feelsLike) : "" })
const range = computed(() => highLow(outlook.value.hours, outlook.value.days))
const sentence = computed(() => outlookSentence(outlook.value.hours))
const notSetUp = computed(() => reading.value?.state === "not_set_up")
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3" data-test="weather-card">
    <p v-if="error && !reading" class="m-0 flex flex-wrap items-center gap-3 text-muted" data-test="weather-card-offline">
      {{ WEATHER_CARD_OFFLINE }}
      <button type="button" class="inline-flex min-h-11 items-center text-accent-brand hover:underline sm:min-h-0" @click="load">{{ WEATHER_CARD_RETRY }}</button>
    </p>
    <LoadingState v-else-if="!reading" :label="WEATHER_CARD_READING" :rows="2" />
    <p v-else-if="!ok" class="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 text-muted" data-test="weather-card-problem">
      {{ reading.problem }}
      <RouterLink :to="toSettings('weather')" class="inline-flex min-h-11 items-center text-accent-brand hover:underline sm:min-h-0" data-test="weather-card-fix">{{ notSetUp ? WEATHER_CARD_SET_UP : WEATHER_CARD_CHECK }} →</RouterLink>
    </p>
    <template v-else>
      <div v-if="first" class="flex min-w-0 flex-col gap-1" data-test="weather-card-now">
        <p v-if="ok.place" class="m-0 truncate font-mono text-[length:var(--text-small)] text-muted" :title="ok.place" data-test="weather-card-place">{{ ok.place }}</p>
        <p class="m-0 flex flex-wrap items-baseline gap-x-3">
          <span v-if="first.temperature !== undefined" class="text-[length:var(--text-title)] font-bold leading-none tabular-nums text-primary">{{ degrees(first.temperature) }}</span>
          <span class="text-secondary">{{ weatherWord(first.condition) }}</span>
          <span v-if="feels" class="text-[length:var(--text-small)] text-muted" data-test="weather-card-feels">{{ weatherCardFeels(feels) }}</span>
          <span v-if="range" class="text-[length:var(--text-small)] tabular-nums text-muted">{{ range }}</span>
        </p>
        <p v-if="sentence" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="weather-card-outlook">{{ sentence }}</p>
      </div>
      <p v-else class="m-0 text-muted" data-test="weather-card-none">No forecast hours are left; the next read will bring more.</p>
      <WeatherSky v-if="first && size !== 'xs'" :hours="outlook.hours" :days="outlook.days" />
      <WeatherFacts v-if="size === 'lg'" class="!px-0 !py-0" :hours="outlook.hours" :days="outlook.days" />
      <p v-if="ok.stale" class="m-0 text-[length:var(--text-small)] text-state-running" data-test="weather-card-old">{{ weatherCardOld(ok.age_minutes ?? 0) }}</p>
      <p v-if="ok.attribution && size !== 'xs'" class="m-0 text-[length:var(--text-small)] text-faint" data-test="weather-card-attribution">{{ ok.attribution }}</p>
    </template>
  </div>
</template>
