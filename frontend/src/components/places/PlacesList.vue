<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import { bearingTo, osmLink, placeKey } from "../../utils/places/geo"
import { formatDistance } from "../../utils/format/distance"
import { motionScroll } from "../../utils/motion"
import { PLACES_LIST_LABEL, PLACES_OSM_LINK, PLACES_SAVE } from "../../constants/places"
import type { FoundPlace, PlacesResult } from "../../types/places"

// The places found, each with a needle that points the way it really lies from the middle of the search, so the list can be read without the map. Choosing one
// opens it here and marks it on the map; choosing a dot on the map opens it here.
const props = defineProps<{ result: PlacesResult; selected: string | null }>()
const emit = defineEmits<{ select: [key: string | null]; save: [place: FoundPlace] }>()

const list = ref<HTMLElement | null>(null)
const rows = computed(() => props.result.places.map((place, i) => ({ key: placeKey(place, i), place, bearing: bearingTo(props.result.center, place), osm: osmLink(place.id) })))

watch(() => props.selected, async (key) => {
  if (!key) return
  await nextTick()
  const row = list.value?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)
  row?.scrollIntoView?.({ block: "nearest", behavior: motionScroll("smooth") })
})
</script>

<template>
  <ul ref="list" class="m-0 flex list-none flex-col p-0" :aria-label="PLACES_LIST_LABEL" data-test="places-list">
    <li v-for="r in rows" :key="r.key" :data-key="r.key" :class="['border-b border-hairline last:border-b-0 max-lg:scroll-mb-20 max-lg:scroll-mt-[calc(38dvh+3.5rem)]', r.key === selected ? 'bg-surface-active' : '']">
      <button
        type="button"
        :aria-expanded="r.key === selected"
        class="grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 px-3 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset max-sm:min-h-11"
        @click="emit('select', r.key === selected ? null : r.key)"
      >
        <span class="min-w-0">
          <span :class="['block font-medium text-primary', r.key === selected ? '' : 'truncate']">{{ r.place.name || r.place.type }}</span>
          <span :class="['block text-[length:var(--text-small)] text-muted', r.key === selected ? '' : 'truncate']">{{ r.place.english ? `${r.place.type}, ${r.place.english}` : r.place.type }}</span>
        </span>
        <span class="flex items-center gap-2 text-[length:var(--text-small)] text-secondary">
          <span class="tabular-nums">{{ formatDistance(r.place.meters) }}</span>
          <svg viewBox="0 0 16 16" class="h-4 w-4 flex-none text-accent-brand" :style="{ rotate: `${Math.round(r.bearing)}deg` }" role="img" :aria-label="r.place.direction">
            <path d="M8 1.5 12 14 8 11.2 4 14Z" fill="currentColor" />
          </svg>
        </span>
      </button>
      <div v-if="r.key === selected" class="flex flex-wrap items-center gap-3 px-3 pb-2.5">
        <BaseButton size="sm" variant="secondary" icon="pin" data-test="place-save" @click="emit('save', r.place)">{{ PLACES_SAVE }}</BaseButton>
        <a v-if="r.osm" :href="r.osm" target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-1 text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11">
          <Icon name="globe" size="xs" />{{ PLACES_OSM_LINK }}
        </a>
      </div>
    </li>
  </ul>
</template>
