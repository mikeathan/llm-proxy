<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import LoadingState from "../../common/feedback/LoadingState.vue"
import NewsroomWeatherArt from "../../newsroom/NewsroomWeatherArt.vue"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useWeatherCard } from "../../../composables/dashboard/useWeatherCard"
import { weatherConditionWord } from "../../../constants/weather"
import { WEATHER_CARD_CHECK, WEATHER_CARD_OFFLINE, WEATHER_CARD_READING, WEATHER_CARD_RETRY, WEATHER_CARD_SET_UP, weatherCardOld } from "../../../constants/weatherCard"
import { toSettings } from "../../../router/routes"
import type { WeatherReadingDay, WeatherReadingHour } from "../../../types/admin"

// Dashboard card · Weather: the next hour large with its scene, then the hours, then the days, from the service's own cache (ADR-0092; the card never forces a
// fetch). Not set up, a missing or refused key and an unreachable service are told apart in words with the one place to fix each, and a forecast that cannot be
// had is never drawn as fine weather. A value the service did not give is left out, not shown as zero. The art decorates; the words and numbers carry it.
const size = useCardSize()
const { reading, error, load } = useWeatherCard()
const ok = computed(() => (reading.value?.state === "ok" ? reading.value : null))
const first = computed(() => ok.value?.hours?.[0])
const rest = computed(() => (size.value === "xs" || size.value === "sm" ? [] : ok.value?.hours?.slice(1) ?? []))
const days = computed(() => (size.value === "lg" ? ok.value?.days ?? [] : []))
const notSetUp = computed(() => reading.value?.state === "not_set_up")
const clock = (iso: string): string => new Date(iso).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
const weekday = (date: string): string => new Date(`${date}T12:00:00`).toLocaleDateString(undefined, { weekday: "short" })
const words = (h: WeatherReadingHour | WeatherReadingDay): string => weatherConditionWord(h.condition)
const deg = (v: number | undefined): string => (v === undefined ? "" : `${Math.round(v)}°`)
const rain = (v: number | undefined): string => (v === undefined ? "" : `${Math.round(v)}% rain`)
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
      <div v-if="first" class="flex min-w-0 items-center gap-3" data-test="weather-card-now">
        <NewsroomWeatherArt :condition="first.condition" :night="first.night" class="h-10 w-20 flex-none" />
        <div class="min-w-0">
          <p v-if="ok.place" class="m-0 truncate font-mono text-[length:var(--text-small)] text-muted" :title="ok.place" data-test="weather-card-place">{{ ok.place }}</p>
          <p class="m-0 flex flex-wrap items-baseline gap-x-2">
            <span v-if="first.temperature !== undefined" class="text-[length:var(--text-title)] font-bold leading-none text-primary">{{ deg(first.temperature) }}</span>
            <span class="text-[length:var(--text-small)] text-secondary">{{ words(first) }}<template v-if="first.rain_chance !== undefined"> · {{ rain(first.rain_chance) }}</template></span>
          </p>
        </div>
      </div>
      <p v-else class="m-0 text-muted" data-test="weather-card-none">No forecast hours are left; the next read will bring more.</p>
      <ul v-if="rest.length" class="m-0 flex list-none gap-3 overflow-x-auto p-0" data-test="weather-card-hours">
        <li v-for="h in rest" :key="h.time" class="flex w-16 flex-none flex-col items-center gap-0.5 text-center font-mono text-[length:var(--text-small)]">
          <span class="text-muted">{{ clock(h.time) }}</span>
          <span class="tabular-nums text-primary">{{ deg(h.temperature) }}</span>
          <span class="text-faint">{{ words(h) }}</span>
        </li>
      </ul>
      <ul v-if="days.length" class="m-0 flex list-none flex-col divide-y divide-hairline border-t border-hairline p-0" data-test="weather-card-days">
        <li v-for="d in days" :key="d.date" class="flex min-w-0 items-baseline gap-3 py-1 text-[length:var(--text-small)]">
          <span class="w-10 flex-none font-mono text-muted">{{ weekday(d.date) }}</span>
          <span class="min-w-0 flex-1 truncate text-secondary">{{ words(d) }}</span>
          <span class="flex-none font-mono tabular-nums text-primary">{{ deg(d.high) }}<span class="text-faint"> {{ deg(d.low) }}</span></span>
        </li>
      </ul>
      <p v-if="ok.stale" class="m-0 text-[length:var(--text-small)] text-state-running" data-test="weather-card-old">{{ weatherCardOld(ok.age_minutes ?? 0) }}</p>
      <p v-if="ok.attribution && size !== 'xs'" class="m-0 text-[length:var(--text-small)] text-faint" data-test="weather-card-attribution">{{ ok.attribution }}</p>
    </template>
  </div>
</template>
