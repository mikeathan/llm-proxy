<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import NewsroomWeatherArt from "./NewsroomWeatherArt.vue"
import { toFollowing, toSettings } from "../../router/routes"
import { WEATHER_BLOCK_LABEL, WEATHER_BRIEF_LINK, WEATHER_CHECK_LINK, WEATHER_CONDITIONS, WEATHER_CONDITION_UNKNOWN, WEATHER_UNAVAILABLE, weatherOld } from "../../constants/newsroom"
import type { BriefWeather, BriefWeatherHour } from "../../types/newsroom"

// A band under the nameplate (the agreed paper layout, day-log-and-edition-art.md): the first hour large with its scene, then every hour as a small slot. The next hours at the owner's place, as the core's weather service gave them when the brief was made. A forecast that could not be read is said gently, in
// words, with a way to check the service or the brief's settings, and is never drawn as fine weather; a value the service did not give is left out, not shown
// as zero. Weather that is not set up makes no block, so there is no band for it. The art is decoration; the words and numbers carry the forecast.
const props = defineProps<{ weather: BriefWeather }>()
const view = computed(() => props.weather.view)
const first = computed(() => view.value?.hours[0])
const clock = (iso: string): string => new Date(iso).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
const words = (h: BriefWeatherHour): string => WEATHER_CONDITIONS[h.condition] ?? WEATHER_CONDITION_UNKNOWN
const temp = (h: BriefWeatherHour): string => (h.has_temperature ? `${Math.round(h.temperature ?? 0)}°` : "")
const rain = (h: BriefWeatherHour): string => (h.has_rain_chance ? `${Math.round(h.rain_chance ?? 0)}% rain` : "")
</script>

<template>
  <section class="flex min-w-0 flex-col rounded-[var(--radius-md)] border border-hairline bg-surface-raised" :aria-label="WEATHER_BLOCK_LABEL" data-test="weather-block">
    <div v-if="!view" class="flex flex-col gap-2 p-3 text-[length:var(--text-small)] text-muted" data-test="weather-unavailable">
      <p class="m-0">{{ WEATHER_UNAVAILABLE }}</p>
      <p class="m-0 flex flex-wrap gap-x-4 gap-y-1">
        <RouterLink :to="toSettings('weather')" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline sm:min-h-0" data-test="weather-check">{{ WEATHER_CHECK_LINK }} →</RouterLink>
        <RouterLink :to="toFollowing('brief')" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline sm:min-h-0" data-test="weather-brief">{{ WEATHER_BRIEF_LINK }} →</RouterLink>
      </p>
    </div>
    <template v-else>
      <div class="flex flex-col gap-3 p-3 max-md:gap-2 md:flex-row md:items-center md:gap-6">
        <div v-if="first" class="flex min-w-0 flex-none items-center gap-4 max-md:gap-3" data-test="weather-now">
          <NewsroomWeatherArt :condition="first.condition" :night="first.night" class="h-[72px] w-[144px] flex-none max-md:h-10 max-md:w-20" />
          <div class="min-w-0 max-md:flex-1">
            <!-- On a phone the label line is cut to one line (the full place stays in the title and in the page text); the temperature and the words share the next line. -->
            <p class="m-0 font-mono text-[length:var(--text-small)] uppercase tracking-wider text-muted max-md:truncate"><span data-test="weather-title">{{ WEATHER_BLOCK_LABEL }}</span> · <span class="normal-case" data-test="weather-place" :title="view.place">{{ view.place }}</span></p>
            <div class="max-md:flex max-md:flex-wrap max-md:items-baseline max-md:gap-x-2">
            <p v-if="first.has_temperature" class="m-0 text-[length:var(--text-display,2.5rem)] font-bold leading-none text-primary max-sm:text-[length:var(--text-title)]">{{ temp(first) }}</p>
            <p class="m-0 text-[length:var(--text-small)] text-secondary">{{ words(first) }}<template v-if="first.has_rain_chance"> · {{ rain(first) }}</template></p>
            </div>
          </div>
        </div>
        <ul class="m-0 flex min-w-0 flex-1 list-none gap-2 overflow-x-auto p-0 max-md:snap-x max-md:snap-mandatory md:justify-end md:gap-4">
          <li v-for="h in view.hours" :key="h.time" class="flex min-w-0 flex-col items-center gap-0.5 w-16 flex-none text-center font-mono md:w-20 text-[length:var(--text-small)] max-md:snap-start" data-test="weather-hour">
            <span class="text-muted">{{ clock(h.time) }}</span>
            <NewsroomWeatherArt :condition="h.condition" :night="h.night" class="h-8 w-16" />
            <span class="tabular-nums text-primary">{{ temp(h) }}</span>
            <span class="text-faint">{{ words(h) }}</span>
            <span class="tabular-nums text-faint">{{ rain(h) }}</span>
          </li>
        </ul>
      </div>
      <p v-if="view.stale" class="m-0 border-t border-hairline px-3 py-2 text-[length:var(--text-small)] text-state-running" data-test="weather-old">{{ weatherOld(view.age_minutes ?? 0) }}</p>
      <p v-if="view.attribution" class="m-0 border-t border-hairline px-3 py-2 text-[length:var(--text-small)] text-faint max-md:py-1.5" data-test="weather-attribution">{{ view.attribution }}</p>
    </template>
  </section>
</template>
