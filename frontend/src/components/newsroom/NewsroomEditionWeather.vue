<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import { toSettings } from "../../router/routes"
import { WEATHER_BLOCK_LABEL, WEATHER_CONDITIONS, WEATHER_CONDITION_UNKNOWN, WEATHER_NOT_SET_UP, WEATHER_SET_UP_LINK, WEATHER_UNAVAILABLE, weatherOld } from "../../constants/newsroom"
import type { BriefWeather, BriefWeatherHour } from "../../types/newsroom"

// The next hours at the owner's place, as the core's weather service gave them when the brief was made. Not set up and could not be read are said in words and
// are never drawn as fine weather; a value the service did not give is left out, not shown as zero. Everything is text.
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
    <p v-if="weather.not_set_up" class="m-0 flex flex-wrap items-baseline gap-x-2 border-t border-hairline p-3 text-[length:var(--text-small)] text-muted" data-test="weather-not-set-up">
      {{ WEATHER_NOT_SET_UP }}
      <RouterLink :to="toSettings('weather')" class="text-accent-info-text hover:underline">{{ WEATHER_SET_UP_LINK }} →</RouterLink>
    </p>
    <p v-else-if="!view" class="m-0 border-t border-hairline p-3 text-[length:var(--text-small)] text-state-running" data-test="weather-unavailable">{{ WEATHER_UNAVAILABLE }}</p>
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
