<script setup lang="ts">
import { computed } from "vue"
import { ART_CLOUD, ART_GROUND, ART_MOON, ART_STARS, ART_SUN_RAYS, ART_VIEW } from "../../constants/weatherArt"
import { artParts } from "../../utils/weather/art"
import type { ArtPlace } from "../../types/weather"

// Bundled line art for one forecast condition, drawn in the theme's colours so it follows every theme and works offline: no remote image is loaded. `scene`
// adds the ground and, after dark, the stars; without it the drawing is cut close, for one hour of the strip. It is decoration: words beside it say the same.
const props = defineProps<{ condition: string; night: boolean; rain?: number; scene?: boolean }>()
const parts = computed(() => artParts(props.condition, props.night, props.rain))
const place = (p: ArtPlace): string => `translate(${p.x} ${p.y}) scale(${p.scale})`
</script>

<template>
  <svg :viewBox="scene ? ART_VIEW.scene : ART_VIEW.hour" :data-scene="condition" class="weather-art block h-auto" aria-hidden="true">
    <path v-if="scene && parts.stars" class="accent star" :d="ART_STARS" />
    <path v-if="parts.moon" class="accent" data-test="moon" :transform="place(parts.moon)" :d="ART_MOON" />
    <g v-if="parts.sun" class="accent" data-test="sun" :transform="place(parts.sun)"><circle r="14" /><path :d="ART_SUN_RAYS" /></g>
    <path v-if="parts.behind" class="behind" :transform="place(parts.behind)" :d="ART_CLOUD" />
    <path v-if="parts.cloud" class="cloud" data-test="cloud" :transform="place(parts.cloud)" :d="ART_CLOUD" />
    <path v-if="parts.rain" class="accent" data-test="rain" :d="parts.rain" />
    <path v-if="parts.snow" class="accent" :d="parts.snow" />
    <path v-if="parts.bolt" class="accent" :d="parts.bolt" />
    <path v-if="parts.fog" class="accent" :d="parts.fog" />
    <path v-if="scene" class="ground" :d="ART_GROUND" />
  </svg>
</template>

<style scoped>
.weather-art { fill: none; stroke: rgb(var(--text-secondary)); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
.weather-art * { vector-effect: non-scaling-stroke; }
.accent { stroke: rgb(var(--accent-brand)); }
.star { opacity: .7; }
.behind { opacity: .45; }
.cloud { fill: rgb(var(--surface-raised)); } /* hides the cloud behind it */
.ground { opacity: .55; }
</style>
