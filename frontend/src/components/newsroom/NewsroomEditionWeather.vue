<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import { toFollowing, toSettings } from "../../router/routes"
import { WEATHER_BLOCK_LABEL, WEATHER_BRIEF_LINK, WEATHER_CHECK_LINK, WEATHER_CONDITIONS, WEATHER_CONDITION_UNKNOWN, WEATHER_UNAVAILABLE, weatherOld } from "../../constants/newsroom"
import type { BriefWeather, BriefWeatherHour } from "../../types/newsroom"

// The next hours at the owner's place, as the core's weather service gave them when the brief was made. A forecast that could not be read is said gently, in
// words, with a way to check the service or the brief's settings, and is never drawn as fine weather; a value the service did not give is left out, not shown
// as zero. Weather that is not set up makes no block, so there is no card for it. Everything is text.
const props = defineProps<{ weather: BriefWeather }>()
const view = computed(() => props.weather.view)
const clock = (iso: string): string => new Date(iso).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
const words = (h: BriefWeatherHour): string => WEATHER_CONDITIONS[h.condition] ?? WEATHER_CONDITION_UNKNOWN
const temp = (h: BriefWeatherHour): string => (h.has_temperature ? `${Math.round(h.temperature ?? 0)}°` : "")
const rain = (h: BriefWeatherHour): string => (h.has_rain_chance ? `${Math.round(h.rain_chance ?? 0)}% rain` : "")
</script>

<template>
  <section class="flex min-w-0 flex-col rounded-[var(--radius-md)] bg-surface-raised" :aria-label="WEATHER_BLOCK_LABEL" data-test="weather-block">
    <header class="flex items-baseline justify-between gap-3 p-3">
      <h2 class="m-0 text-[length:var(--text-body)] font-medium text-primary">{{ WEATHER_BLOCK_LABEL }}</h2>
      <span v-if="view" class="min-w-0 truncate text-[length:var(--text-small)] text-faint" data-test="weather-place">{{ view.place }}</span>
    </header>
    <div v-if="!view" class="flex flex-col gap-2 border-t border-hairline p-3 text-[length:var(--text-small)] text-muted" data-test="weather-unavailable">
      <p class="m-0">{{ WEATHER_UNAVAILABLE }}</p>
      <p class="m-0 flex flex-wrap gap-x-4 gap-y-1">
        <RouterLink :to="toSettings('weather')" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline sm:min-h-0" data-test="weather-check">{{ WEATHER_CHECK_LINK }} →</RouterLink>
        <RouterLink :to="toFollowing('brief')" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline sm:min-h-0" data-test="weather-brief">{{ WEATHER_BRIEF_LINK }} →</RouterLink>
      </p>
    </div>
    <template v-else>
      <ul class="m-0 flex list-none flex-col divide-y divide-hairline border-t border-hairline px-3 p-0">
        <li v-for="h in view.hours" :key="h.time" class="flex min-w-0 items-baseline gap-3 py-2 text-[length:var(--text-small)]" data-test="weather-hour">
          <span class="min-w-12 flex-none text-right font-medium tabular-nums text-primary">{{ clock(h.time) }}</span>
          <span class="min-w-0 flex-1 text-secondary">{{ words(h) }}</span>
          <span class="flex-none tabular-nums text-secondary">{{ temp(h) }}</span>
          <span class="w-16 flex-none text-right tabular-nums text-faint">{{ rain(h) }}</span>
        </li>
      </ul>
      <p v-if="view.stale" class="m-0 border-t border-hairline px-3 py-2 text-[length:var(--text-small)] text-state-running" data-test="weather-old">{{ weatherOld(view.age_minutes ?? 0) }}</p>
      <p v-if="view.attribution" class="m-0 border-t border-hairline px-3 py-2 text-[length:var(--text-small)] text-faint" data-test="weather-attribution">{{ view.attribution }}</p>
    </template>
  </section>
</template>
