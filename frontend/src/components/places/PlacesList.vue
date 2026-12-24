<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue"
import { bearingTo, placeKey } from "../../utils/places/geo"
import { formatDistance } from "../../utils/format/distance"
import { motionScroll } from "../../utils/motion"
import { openWords } from "../../utils/places/hours"
import { PLACES_LIST_LABEL } from "../../constants/places"
import type { FoundPlace, PlacesResult } from "../../types/places"

// The places found, each with a needle that points the way it really lies from the middle of the search, so the list can be read without the map. Choosing one
// opens its panel and marks it on the map. The one opened last stays marked here, so the way back leads to the same spot.
const props = defineProps<{ result: PlacesResult; last: string | null }>()
const emit = defineEmits<{ select: [key: string] }>()

const list = ref<HTMLElement | null>(null)
const aboutOf = (p: FoundPlace) => [p.type, p.english, p.cuisine].filter(Boolean).join(", ")
const rows = computed(() => props.result.places.map((place, i) => ({ key: placeKey(place, i), place, bearing: bearingTo(props.result.center, place), about: aboutOf(place) })))

watch(() => props.last, async (key) => {
  if (!key) return
  await nextTick()
  const row = list.value?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)
  row?.scrollIntoView?.({ block: "nearest", behavior: motionScroll("smooth") })
}, { immediate: true })
</script>

<template>
  <ul ref="list" class="m-0 flex list-none flex-col p-0" :aria-label="PLACES_LIST_LABEL" data-test="places-list">
    <li v-for="r in rows" :key="r.key" :data-key="r.key" :class="['border-b border-hairline last:border-b-0 sm:max-lg:scroll-mb-20 sm:max-lg:scroll-mt-[calc(var(--map-height)+3.5rem)]', r.key === last ? 'bg-surface-active' : '']">
      <button
        type="button"
        class="grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 px-3 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset max-sm:min-h-11"
        @click="emit('select', r.key)"
      >
        <span class="min-w-0">
          <span class="block truncate font-medium text-primary">{{ r.place.name || r.place.type }}</span>
          <span class="block truncate text-[length:var(--text-small)] text-muted">{{ r.about }}</span>
          <span v-if="r.place.now" :class="['block truncate text-[length:var(--text-small)]', r.place.now.open ? 'text-secondary' : 'text-muted']" data-test="row-now">{{ openWords(r.place.now) }}</span>
        </span>
        <span class="flex items-center gap-2 text-[length:var(--text-small)] text-secondary">
          <span class="tabular-nums">{{ formatDistance(r.place.meters) }}</span>
          <svg viewBox="0 0 16 16" class="h-4 w-4 flex-none text-accent-brand" :style="{ rotate: `${Math.round(r.bearing)}deg` }" role="img" :aria-label="r.place.direction">
            <path d="M8 1.5 12 14 8 11.2 4 14Z" fill="currentColor" />
          </svg>
        </span>
      </button>
    </li>
  </ul>
</template>
