<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import MapViews from "./MapViews.vue"
import { usePlacesMap } from "../../composables/places/usePlacesMap"
import { MAP_COARSE, MAP_GOOGLE, MAP_LABEL, MAP_LOADING, MAP_NO_WEBGL, MAP_SEARCH_AREA, MAP_TROUBLE, mapCredits } from "../../constants/places"
import { googleSatelliteLink } from "../../utils/places/geo"
import type { GeoPoint, MapLook, MapScene, MapSight } from "../../types/places"

// The map: the streets in the theme's own colours, the circle that was searched (everything outside it is shaded), and a dot for each place found. The list
// beside it holds the same places, so a map that cannot be drawn takes nothing away. `cooperative` leaves one-finger scrolling to the page, for a chat.
// `cover` is how many pixels of its top something else floats over: its own buttons and what it is centred on stay below them.
// With `look` it also has the bar of views, and with `offer` the button that searches what is in sight.
const props = defineProps<{ scene: MapScene; cooperative?: boolean; look?: MapLook; offer?: boolean; cover?: number }>()
const emit = defineEmits<{ select: [key: string]; drop: [at: GeoPoint]; saved: [id: number]; sight: [sight: MapSight]; search: []; "update:look": [look: MapLook] }>()

const FLAT: MapLook = { view: "city", threeD: false }
const seen = computed(() => props.look ?? FLAT)
/** A route is drawn, so its maker is credited too. */
const onTheWay = computed(() => !!props.scene.trip?.line.length)

const host = ref<HTMLElement | null>(null)
const { status, trouble, spot, coarse, middle, goTo } = usePlacesMap(host, () => props.scene, {
  select: (key) => emit("select", key), drop: (at) => emit("drop", at), saved: (id) => emit("saved", id), sight: (sight) => emit("sight", sight),
}, { cooperative: props.cooperative, look: () => seen.value, cover: () => props.cover ?? 0 })
defineExpose({ middle, goTo, status })
</script>

<template>
  <div class="places-map relative min-h-0 overflow-hidden bg-surface-raised" :style="{ '--map-cover': `${cover ?? 0}px` }" :data-status="status" :data-trip="onTheWay || undefined" data-test="places-map">
    <!-- MapLibre makes its own element position: relative, so the size comes from a box around it. -->
    <div class="absolute inset-0"><div ref="host" class="h-full w-full" role="region" :aria-label="MAP_LABEL" /></div>
    <MapViews v-if="look && status === 'ready'" class="absolute left-2 top-[calc(var(--map-cover)+0.5rem)] z-[5]" :look="look" @update:look="emit('update:look', $event)" />
    <div v-if="offer && status === 'ready'" class="pointer-events-none absolute inset-x-0 top-[calc(var(--map-cover)+3rem)] z-[5] flex justify-center">
      <BaseButton size="sm" icon="search" class-name="pointer-events-auto" data-test="search-area" @click="emit('search')">{{ MAP_SEARCH_AREA }}</BaseButton>
    </div>
    <div class="pointer-events-none absolute inset-x-3 bottom-8 flex flex-col items-start gap-1.5 text-[length:var(--text-small)] text-secondary max-sm:bottom-11">
      <p v-if="status !== 'ready' || trouble" role="status" class="pointer-events-auto m-0 max-w-[36ch] rounded-[var(--radius-sm)] bg-canvas px-2.5 py-1.5" data-test="map-note">
        {{ status === "loading" ? MAP_LOADING : status === "unsupported" ? MAP_NO_WEBGL : MAP_TROUBLE }}
      </p>
      <p v-if="look && spot" class="pointer-events-auto m-0 flex flex-wrap items-center gap-x-2 rounded-[var(--radius-sm)] bg-canvas px-2.5 max-sm:min-h-11 sm:min-h-8" data-test="map-picture">
        <span role="status" :class="{ 'sr-only': !coarse }">{{ coarse ? MAP_COARSE : "" }}</span>
        <a :href="googleSatelliteLink(spot)" target="_blank" rel="noopener noreferrer" class="inline-flex items-center text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 sm:min-h-8">{{ MAP_GOOGLE }}<span aria-hidden="true">&nbsp;↗</span><span class="sr-only"> (new tab)</span></a>
      </p>
    </div>
    <p class="absolute bottom-0 right-0 m-0 flex flex-wrap justify-end gap-x-2 bg-canvas/80 px-1.5 py-0.5 text-[10px] leading-4 text-muted" data-test="map-credit">
      <a v-for="c in mapCredits(seen, onTheWay)" :key="c.href" :href="c.href" target="_blank" rel="noopener noreferrer" class="hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2">{{ c.label }}</a>
    </p>
  </div>
</template>

<!-- Not scoped: MapLibre and the marks are elements made outside this template. Every rule starts at .places-map. -->
<style lang="postcss">
.places-map .maplibregl-map { font: inherit; }
.places-map .maplibregl-ctrl-top-right { top: var(--map-cover); }
.places-map .maplibregl-ctrl-group { @apply overflow-hidden rounded-[var(--radius-md)] border border-hairline bg-canvas; box-shadow: none !important; }
.places-map .maplibregl-ctrl-group button { @apply h-8 w-8 max-sm:h-11 max-sm:w-11; }
.places-map .maplibregl-ctrl-group button + button { @apply border-t border-hairline; }
.places-map .maplibregl-ctrl-group button:hover { @apply bg-surface-hover; }
.places-map .maplibregl-ctrl-group .maplibregl-ctrl-icon { background-image: none; position: relative; }
.places-map .maplibregl-ctrl-icon::before,
.places-map .maplibregl-ctrl-zoom-in .maplibregl-ctrl-icon::after { content: ""; position: absolute; inset: 0; margin: auto; width: 12px; height: 1.5px; background: rgb(var(--text-secondary)); }
.places-map .maplibregl-ctrl-zoom-in .maplibregl-ctrl-icon::after { width: 1.5px; height: 12px; }
.places-map .maplibregl-ctrl-scale { @apply border-control bg-canvas/80 text-[10px] text-muted; }
/* On a phone the credits need the whole width; the scale stands above them. */
.places-map .maplibregl-ctrl-bottom-left { @apply max-sm:bottom-5; }
.places-map[data-trip] .maplibregl-ctrl-bottom-left { @apply max-sm:bottom-9; }

.places-map .places-mark { @apply grid place-items-center border-0 bg-transparent p-0; width: 26px; height: 26px; }
.places-map .places-mark::before { content: ""; grid-area: 1 / 1; width: 9px; height: 9px; border-radius: 50%; background: rgb(var(--accent-brand)); border: 1.5px solid rgb(var(--canvas)); box-sizing: content-box; }
.places-map .places-mark--found { cursor: pointer; }
.places-map .places-mark--found:hover::before { background: rgb(var(--text-primary)); }
.places-map .places-mark[data-on] { z-index: 3; }
.places-map .places-mark[data-on]::before { width: 16px; height: 16px; border-width: 3px; border-color: rgb(var(--text-primary)); }
.places-map .places-mark--centre { z-index: 1; }
.places-map .places-mark--centre::before { width: 11px; height: 11px; background: rgb(var(--accent-info)); border: 2.5px solid rgb(var(--text-inverse)); outline: 6px solid rgb(var(--accent-info) / 0.25); }
.places-map .places-mark--saved::before { border-radius: 2px; width: 9px; height: 9px; background: rgb(var(--data-3)); rotate: 45deg; }
.places-map .places-mark--saved { cursor: pointer; }
.places-map .places-mark--pin,
.places-map .places-mark--focus { z-index: 4; }
.places-map .places-mark--pin::before,
.places-map .places-mark--focus::before { width: 16px; height: 16px; border-radius: 50% 50% 50% 0; rotate: -45deg; translate: 0 -12px; background: rgb(var(--accent-brand)); }
.places-map .places-mark-name { @apply pointer-events-none absolute left-1/2 hidden max-w-[200px] -translate-x-1/2 truncate rounded-[var(--radius-sm)] bg-canvas px-1.5 py-0.5 text-[length:var(--text-small)] font-medium text-primary; bottom: calc(100% + 2px); width: max-content; }
.places-map .places-mark[data-on] .places-mark-name,
.places-map .places-mark--focus .places-mark-name,
.places-map .places-mark--found:hover .places-mark-name,
.places-map .places-mark--saved:hover .places-mark-name { display: block; }
</style>
