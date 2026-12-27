<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import WeatherArt from "../weather/WeatherArt.vue"
import WeatherSky from "../weather/WeatherSky.vue"
import WeatherFacts from "../weather/WeatherFacts.vue"
import { toFollowing, toSettings } from "../../router/routes"
import { WEATHER_BLOCK_LABEL, WEATHER_BRIEF_LINK, WEATHER_CHECK_LINK, WEATHER_UNAVAILABLE, weatherOld } from "../../constants/newsroom"
import { WEATHER_WARNING_LABEL, weatherWord } from "../../constants/weatherOutlook"
import { degrees, highLow, outlookOfBrief, outlookSentence } from "../../utils/weather/outlook"
import { safeWebLink } from "../../utils/newsroom/safeLink"
import type { BriefStory, BriefWeather } from "../../types/newsroom"

// The weather when the brief was made: the temperature and one sentence, the hours ahead over one drawn horizon, and the few facts a day is planned by. A forecast
// that could not be read is said gently, in words, with a way to check the service or the brief's settings, and is never drawn as fine weather; a value the
// service did not give is left out, not shown as zero. Weather that is not set up makes no block. `warning` is the newest story of the brief's own
// weather-warnings section, when the owner follows one.
const props = defineProps<{ weather: BriefWeather; warning?: BriefStory }>()
const view = computed(() => props.weather.view)
const outlook = computed(() => (view.value ? outlookOfBrief(view.value) : { hours: [], days: [] }))
const first = computed(() => outlook.value.hours[0])
const range = computed(() => highLow(outlook.value.hours, outlook.value.days))
</script>

<template>
  <section id="brief-weather" class="flex min-w-0 scroll-mt-24 flex-col overflow-hidden rounded-[var(--radius-md)] border border-hairline bg-surface-raised" :aria-label="WEATHER_BLOCK_LABEL" data-test="weather-block">
    <p v-if="warning" class="m-0 break-words border-b border-hairline px-4 py-2 text-[length:var(--text-small)] text-primary" data-test="weather-warning">
      <span class="mr-2 font-semibold text-state-running">{{ WEATHER_WARNING_LABEL }}</span>
      <a v-if="safeWebLink(warning.link)" :href="safeWebLink(warning.link) ?? undefined" target="_blank" rel="noopener noreferrer" class="text-primary hover:underline">{{ warning.headline }}</a><template v-else>{{ warning.headline }}</template>
    </p>
    <div v-if="!view" class="flex flex-col gap-2 p-4 text-[length:var(--text-small)] text-muted" data-test="weather-unavailable">
      <p class="m-0">{{ WEATHER_UNAVAILABLE }}</p>
      <p class="m-0 flex flex-wrap gap-x-4 gap-y-1">
        <RouterLink :to="toSettings('weather')" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline sm:min-h-0" data-test="weather-check">{{ WEATHER_CHECK_LINK }} →</RouterLink>
        <RouterLink :to="toFollowing('brief')" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline sm:min-h-0" data-test="weather-brief">{{ WEATHER_BRIEF_LINK }} →</RouterLink>
      </p>
    </div>
    <template v-else>
      <div v-if="first" class="flex min-w-0 items-center gap-4 border-b border-hairline px-4 py-3" data-test="weather-now">
        <WeatherArt :condition="first.condition" :night="first.night" :rain="first.rain" scene class="w-36 flex-none max-sm:w-20" />
        <span v-if="first.temperature !== undefined" class="flex-none text-[length:var(--text-display,2.5rem)] font-bold leading-none tabular-nums text-primary">{{ degrees(first.temperature) }}</span>
        <div class="flex min-w-0 flex-col">
          <p class="m-0 break-words font-semibold text-primary" data-test="weather-sentence">{{ outlookSentence(outlook.hours) || weatherWord(first.condition) }}</p>
          <p class="m-0 break-words text-[length:var(--text-small)] text-muted"><span data-test="weather-place">{{ view.place }}</span> · {{ weatherWord(first.condition) }}<template v-if="range"> · {{ range }}</template></p>
        </div>
      </div>
      <div class="min-w-0 px-2"><WeatherSky :hours="outlook.hours" /></div>
      <WeatherFacts :hours="outlook.hours" :days="outlook.days" />
      <p v-if="view.stale" class="m-0 border-t border-hairline px-4 py-2 text-[length:var(--text-small)] text-state-running" data-test="weather-old">{{ weatherOld(view.age_minutes ?? 0) }}</p>
      <p v-if="view.attribution" class="m-0 px-4 pb-2 text-[length:var(--text-small)] text-faint" data-test="weather-attribution">{{ view.attribution }}</p>
    </template>
  </section>
</template>
