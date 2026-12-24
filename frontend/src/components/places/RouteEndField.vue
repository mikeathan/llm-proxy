<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import { motionScroll } from "../../utils/motion"
import { usePlaceNames } from "../../composables/places/usePlaceNames"
import { PLACES_HERE, PLACES_SAVED_TYPE, PLACES_START_TYPE, PLACES_WHERE_NONE, ROUTE_CHANGE, ROUTE_END_HINT, ROUTE_MY_LOCATION, ROUTE_PRESS_MAP } from "../../constants/places"
import type { GeoPoint, PlacesPin, RouteEnd } from "../../types/places"

// One end of a route. Chosen, it is one line with a name; pressed, it opens in place: the browser's location, the start point and saved places, a place by name,
// or a press on the map.
const props = defineProps<{ label: string; end: RouteEnd | null; other: RouteEnd | null; editing: boolean; start?: PlacesPin; saved: PlacesPin[]; near: GeoPoint | null; locating: boolean }>()
const emit = defineEmits<{ edit: [on: boolean]; pick: [end: RouteEnd]; locate: [] }>()

const MOST_SAVED = 5
const { text, found, busy, error, type, search } = usePlaceNames(() => props.near)
const root = ref<HTMLElement | null>(null)

// What stands at the other end is no choice for this one.
const elsewhere = (p: GeoPoint) => p.lat !== props.other?.lat || p.lon !== props.other.lon
const kept = computed(() => {
  const words = text.value.trim().toLowerCase()
  const own = props.saved.filter((p) => elsewhere(p) && p.name.toLowerCase().includes(words)).sort((a, b) => Number(!!b.favourite) - Number(!!a.favourite) || a.name.localeCompare(b.name))
  return [...(props.start && !words && elsewhere(props.start) ? [{ ...props.start, about: PLACES_START_TYPE }] : []), ...own.slice(0, MOST_SAVED).map((p) => ({ ...p, about: PLACES_SAVED_TYPE }))]
})
const rows = computed(() => found.value?.map((p) => ({ name: p.name, lat: p.lat, lon: p.lon, about: p.where ?? "" })) ?? kept.value)

watch(() => props.editing, async (on) => {
  type("")
  await nextTick()
  // The first one opens with the panel, which has the focus then.
  if (!on || !props.end) return
  root.value?.querySelector("input")?.focus({ preventScroll: true })
  root.value?.scrollIntoView?.({ block: "nearest", behavior: motionScroll("smooth") })
})
const pick = (p: RouteEnd) => emit("pick", { name: p.name, lat: p.lat, lon: p.lon })
const ROW = "flex min-h-9 w-full min-w-0 items-baseline gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 max-sm:items-center"
</script>

<template>
  <div ref="root" class="min-w-0 max-lg:scroll-mb-20 max-lg:scroll-mt-[calc(var(--map-height)+3.5rem)]">
    <button
      v-if="end && !editing" type="button" :aria-label="ROUTE_CHANGE(label, end.name)"
      class="flex h-8 w-full min-w-0 items-center gap-2 rounded-[var(--radius-md)] border border-control bg-canvas px-2.5 text-left text-[length:var(--text-small)] hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:h-11"
      @click="emit('edit', true)"
    >
      <span class="w-9 flex-none text-muted">{{ label }}</span><span class="min-w-0 truncate font-medium text-primary">{{ end.name }}</span>
    </button>
    <form v-else-if="editing" role="search" class="flex flex-col gap-1" @submit.prevent="search" @keydown.esc="end && emit('edit', false)">
      <div class="flex min-w-0 gap-1.5">
        <SearchInput class="flex-1" :model-value="text" :label="label" :placeholder="`${label}: ${ROUTE_END_HINT}`" @update:model-value="type" />
        <BaseButton type="submit" variant="secondary" class-name="sm:!h-8" :loading="busy" :disabled="!text.trim()">Search</BaseButton>
      </div>
      <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
      <p v-else-if="found && !found.length" role="status" class="m-0 text-[length:var(--text-small)] text-muted">{{ PLACES_WHERE_NONE }}</p>
      <ul class="m-0 list-none p-0 text-[length:var(--text-small)]">
        <li v-if="!found && other?.name !== PLACES_HERE"><button type="button" :class="[ROW, 'font-medium text-accent-info-text']" :disabled="locating" :aria-busy="locating" data-test="route-locate" @click="emit('locate')">{{ ROUTE_MY_LOCATION }}</button></li>
        <li v-for="(p, i) in rows" :key="i">
          <button type="button" :class="ROW" @click="pick(p)">
            <span class="min-w-0 truncate text-primary">{{ p.name }}</span><span class="min-w-0 flex-1 truncate text-muted">{{ p.about }}</span>
          </button>
        </li>
      </ul>
      <p class="m-0 px-2 text-[length:var(--text-small)] text-muted">{{ ROUTE_PRESS_MAP }}</p>
    </form>
    <button v-else type="button" class="flex h-8 w-full items-center gap-2 rounded-[var(--radius-md)] border border-control bg-canvas px-2.5 text-left text-[length:var(--text-small)] text-muted hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:h-11" @click="emit('edit', true)">{{ label }}</button>
  </div>
</template>
