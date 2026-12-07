<script setup lang="ts">
import { computed } from "vue"

// Bundled line art for one forecast condition: drawn with the theme's colours, so it follows light and dark and works offline, and no remote image is loaded.
// The drawing is chosen by the core's condition word; a word this screen has no scene for gets the horizon alone, never a sun.
const props = defineProps<{ condition: string; night?: boolean }>()
const SUN = ["clear", "partly_cloudy", "showers"]
const CLOUD = ["partly_cloudy", "cloudy", "fog", "drizzle", "rain", "showers", "snow", "thunderstorm"]
const sky = computed(() => SUN.includes(props.condition))
const sun = computed(() => sky.value && !props.night)
const moon = computed(() => sky.value && props.night === true)
const cloud = computed(() => CLOUD.includes(props.condition))
// A clear sun stands alone and large; behind a cloud it sits higher and to the right.
const sunAt = computed(() => (props.condition === "clear" ? "translate(120 52) scale(1.5)" : "translate(172 40)"))
const cloudAt = computed(() => (props.condition === "partly_cloudy" ? "translate(110 68)" : "translate(120 52)"))
</script>

<template>
  <svg :data-scene="condition" viewBox="0 0 240 120" class="text-secondary" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path v-if="moon" data-test="moon" :transform="sunAt" class="stroke-accent-brand" d="M5 -13.1A14 14 0 1 0 12.9 5.4A11 11 0 0 1 5 -13.1z" />
    <g v-if="sun" :transform="sunAt" class="stroke-accent-brand"><circle r="14" /><path d="M20 0L28 0M14.1 14.1L19.8 19.8M0 20L0 28M-14.1 14.1L-19.8 19.8M-20 0L-28 0M-14.1 -14.1L-19.8 -19.8M0 -20L0 -28M14.1 -14.1L19.8 -19.8" /></g>
    <path v-if="cloud" :transform="cloudAt" d="M-46 18h88a15 15 0 0 0 2-30 22 22 0 0 0-42-8 17 17 0 0 0-48 12 13 13 0 0 0 0 26z" />
    <g v-if="condition === 'rain' || condition === 'showers'" class="stroke-accent-brand"><path d="M88 86l-6 14M104 92l-6 14M120 86l-6 14M136 92l-6 14M152 86l-6 14" /></g>
    <g v-else-if="condition === 'drizzle'" class="stroke-accent-brand"><path d="M90 88l-2 5M106 94l-2 5M122 88l-2 5M138 94l-2 5M154 88l-2 5" /></g>
    <g v-else-if="condition === 'snow'" class="stroke-accent-brand"><path d="M90 88h8M94 84v8M118 94h8M122 90v8M146 88h8M150 84v8" stroke-width="1.2" /></g>
    <path v-else-if="condition === 'thunderstorm'" class="stroke-accent-brand" d="M128 76l-10 18h12l-8 18" />
    <g v-else-if="condition === 'fog'" class="stroke-accent-brand"><path d="M76 88h88M92 96h70M70 104h94" /></g>
    <path d="M0 112c30-12 56-12 84-3s58 8 90-3 46-6 66 1" opacity=".6" />
  </svg>
</template>
