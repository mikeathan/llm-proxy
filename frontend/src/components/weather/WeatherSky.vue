<script setup lang="ts">
import { computed, ref, useId } from "vue"
import { useElementWidth } from "../../composables/ui/useElementWidth"
import { WEATHER_HOURS_TABLE, skyLabel, weatherWord } from "../../constants/weatherOutlook"
import { clockOf, degrees, outlookSentence } from "../../utils/weather/outlook"
import { SKY, skyScene } from "../../utils/weather/skyScene"
import type { OutlookDay, OutlookHour } from "../../types/weather"

// The hours ahead as one drawn sky: night, first light, day and dusk from left to right, the sun on its arc, the moon, clouds, rain, snow and fog over the
// hours they belong to, and under it the temperature line, the chance of rain and the clock. It is drawn at the width it has, in real pixels, so the
// numbers stay readable on a phone and nothing scrolls. The picture is decoration with a one-sentence name; a table for screen readers carries every hour.
// Bundled and drawn with CSS colours: no remote image is loaded. An hour with no known condition gets sky and nothing in it, never a sun.
const props = defineProps<{ hours: OutlookHour[]; days: OutlookDay[] }>()
const box = ref<HTMLElement | null>(null)
const width = useElementWidth(box, 720)
const id = useId()
const scene = computed(() => skyScene(props.hours, props.days, width.value))
const label = computed(() => skyLabel(clockOf(props.hours[0]!.time), clockOf(props.hours[props.hours.length - 1]!.time), outlookSentence(props.hours)))
const hill = computed(() => {
  const w = scene.value.width
  return `M0 ${SKY.height}V${SKY.ground + 4}C${w * 0.12} ${SKY.ground - 12} ${w * 0.22} ${SKY.ground - 6} ${w * 0.34} ${SKY.ground + 2}S${w * 0.55} ${SKY.ground + 12} ${w * 0.7} ${SKY.ground}S${w * 0.92} ${SKY.ground - 8} ${w} ${SKY.ground + 3}V${SKY.height}z`
})
const CLOUD = "M-46 18h88a15 15 0 0 0 2-30 22 22 0 0 0-42-8 17 17 0 0 0-48 12 13 13 0 0 0 0 26z"
</script>

<template>
  <div v-if="hours.length" ref="box" class="weather-sky min-w-0 overflow-hidden" data-test="weather-sky">
    <svg :viewBox="`0 0 ${scene.width} ${SKY.total}`" :height="SKY.total" class="block w-full" role="img" :aria-label="label">
      <defs>
        <linearGradient :id="`sky-${id}`"><stop v-for="(s, i) in scene.stops" :key="i" :offset="s.offset" :class="s.light" /></linearGradient>
        <clipPath :id="`clip-${id}`"><rect :width="scene.width" :height="SKY.height" /></clipPath>
      </defs>
      <g :clip-path="`url(#clip-${id})`">
        <rect :width="scene.width" :height="SKY.height" :fill="`url(#sky-${id})`" />
        <circle v-for="(s, i) in scene.stars" :key="`s${i}`" class="star" :cx="s.x" :cy="s.y" r="1.1" />
        <path v-if="scene.arc" class="arc" :d="scene.arc" />
        <g v-if="scene.sun" class="sun" data-test="sun" :transform="`translate(${scene.sun.x} ${scene.sun.y})`"><circle r="10" /><path d="M15 0h5M-15 0h-5M0 15v5M0-15v-5M10.6 10.6l3.6 3.6M-10.6 10.6l-3.6 3.6M10.6-10.6l3.6-3.6M-10.6-10.6l-3.6-3.6" /></g>
        <path v-if="scene.moon" class="moon" data-test="moon" :transform="`translate(${scene.moon.x} ${scene.moon.y})`" d="M4 -10.5A11 11 0 1 0 10.3 4.3A8.8 8.8 0 0 1 4 -10.5z" />
        <path v-for="(d, i) in scene.drops" :key="`d${i}`" class="drop" :d="`M${d.x} ${d.y}l-4 11`" />
        <circle v-for="(f, i) in scene.flakes" :key="`f${i}`" class="flake" :cx="f.x" :cy="f.y" r="1.8" />
        <path v-for="(b, i) in scene.bolts" :key="`b${i}`" class="bolt" :d="`M${b.x + 4} 56l-9 15h10l-7 15`" />
        <path v-for="(c, i) in scene.clouds" :key="`c${i}`" :class="['cloud', c.heavy ? 'heavy' : '']" data-test="cloud" :transform="`translate(${c.x} ${c.y}) scale(${c.scale})`" :d="CLOUD" />
        <path v-for="(f, i) in scene.fog" :key="`g${i}`" class="fog" :d="`M${f.x + 2} 72h${f.width - 8}M${f.x + 6} 80h${f.width - 8}M${f.x + 1} 88h${f.width - 10}`" />
        <path class="hill" :d="hill" />
        <g class="town" :transform="`translate(${scene.width * 0.13} ${SKY.ground - 7})`"><path d="M0 14V3l8-7 8 7v11M21 14V-9h11v23" /><path class="lit" d="M6 5h4v4H6zM24.5 -4h4v4h-4z" /></g>
        <g class="town" :transform="`translate(${scene.width * 0.63} ${SKY.ground - 4})`"><path d="M0 12V0l9-8 9 8v12" /><path class="lit" d="M7 2h4v4H7z" /></g>
      </g>
      <rect v-for="(b, i) in scene.bars" :key="`r${i}`" class="bar" data-test="rain-bar" :x="b.x" :y="SKY.barBase - b.height" :width="b.width" :height="b.height" />
      <path class="line" :d="scene.line" />
      <circle v-for="(p, i) in scene.points" :key="`p${i}`" class="dot" :cx="p.x" :cy="p.y" r="2" />
      <text v-for="(p, i) in scene.points" :key="`t${i}`" class="temp" :x="p.x" :y="p.y - 7">{{ p.label }}</text>
      <text v-for="(h, i) in scene.hours" :key="`h${i}`" class="hour" :x="h.x" :y="SKY.hours">{{ h.label }}</text>
    </svg>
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

<style scoped>
/* Every colour is mixed from what a theme makes its own: its page, its panels, its text and its brand (so a chosen accent and a custom theme count too).
   `accent-info`, `scrim` and `state-running` are nearly the same in every theme and once made one navy sky for all of them. A night stays dark and a day light
   in both schemes. `.dark` is on <html>; inside `:global()` Vue would drop the rest of the selector. */
.weather-sky {
  --night: color-mix(in srgb, rgb(var(--accent-brand)) 14%, rgb(var(--text-primary)));
  --edge: color-mix(in srgb, rgb(var(--accent-blend)) 42%, rgb(var(--surface-raised)));
  --day: color-mix(in srgb, rgb(var(--accent-brand)) 10%, rgb(var(--surface-raised)));
  --cloud: color-mix(in srgb, rgb(var(--text-primary)) 6%, rgb(var(--surface-raised)));
  --pale: color-mix(in srgb, rgb(var(--accent-brand)) 12%, rgb(var(--canvas)));
  --wet: color-mix(in srgb, rgb(var(--accent-brand)) 40%, rgb(var(--border-control)));
}
.dark .weather-sky {
  --night: color-mix(in srgb, rgb(var(--accent-brand)) 3%, color-mix(in srgb, rgb(var(--canvas)) 55%, rgb(var(--scrim))));
  --edge: color-mix(in srgb, rgb(var(--accent-blend)) 38%, rgb(var(--surface-raised)));
  --day: color-mix(in srgb, rgb(var(--accent-brand)) 7%, rgb(var(--surface-active)));
  --cloud: color-mix(in srgb, rgb(var(--text-primary)) 22%, rgb(var(--surface-raised)));
  --pale: color-mix(in srgb, rgb(var(--accent-brand)) 14%, rgb(var(--text-primary)));
  --wet: color-mix(in srgb, rgb(var(--accent-brand)) 35%, rgb(var(--text-secondary)));
}
.night { stop-color: var(--night); }
.edge { stop-color: var(--edge); }
.day { stop-color: var(--day); }
.star, .flake { fill: var(--pale); }
.moon { fill: var(--pale); }
.arc { fill: none; stroke: rgb(var(--text-muted)); stroke-dasharray: 1 6; stroke-linecap: round; opacity: .7; }
.sun, .drop, .fog, .town, .bolt, .line { fill: none; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
.sun { stroke: rgb(var(--accent-brand)); }
.sun circle { fill: rgb(var(--accent-brand) / .25); }
.cloud { fill: var(--cloud); stroke: rgb(var(--text-secondary)); stroke-width: 1.6; vector-effect: non-scaling-stroke; }
.cloud.heavy { fill: color-mix(in srgb, rgb(var(--text-primary)) 32%, rgb(var(--surface-raised))); }
.drop { stroke: var(--wet); } /* seen on the dark sky and on the light one */
.bolt { stroke: rgb(var(--accent-brand)); stroke-width: 2; }
.flake { stroke: rgb(var(--text-secondary)); stroke-width: .6; }
.fog { stroke: rgb(var(--text-secondary)); opacity: .6; }
.hill { fill: rgb(var(--surface-active)); }
.town { stroke: rgb(var(--text-secondary)); }
.town path:first-child { fill: rgb(var(--surface-active)); }
.lit { fill: rgb(var(--accent-brand)); stroke: none; }
.line { stroke: rgb(var(--accent-brand)); }
.dot { fill: rgb(var(--accent-brand)); }
.bar { fill: rgb(var(--accent-brand) / .26); }
text { text-anchor: middle; font-family: var(--font-mono); font-size: 12px; }
.temp { fill: rgb(var(--text-primary)); font-weight: 600; }
.hour { fill: rgb(var(--text-muted)); }
</style>
