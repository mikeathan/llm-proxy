<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import PlacesFilters from "./PlacesFilters.vue"
import PlacesSaved from "./PlacesSaved.vue"
import { formatDistance } from "../../utils/format/distance"
import { PLACES_DISTANCE_LABEL, PLACES_DISTANCES, ROUTE_TITLE } from "../../constants/places"
import type { GeoPoint, PlacesNeed, PlacesPin } from "../../types/places"

// What shapes a search or leaves it: directions, filters, the saved places and how far to look. Beside the categories on a wide screen; on a phone one
// row of pictures beside what was found (`flat`), so that all of it is one line under the map.
const props = defineProps<{ flat?: boolean; underway: boolean; needs: PlacesNeed[]; chosen: string[]; check: boolean; saved: PlacesPin[]; start?: PlacesPin; meters: number }>()
const emit = defineEmits<{
  directions: []; "update:chosen": [ids: string[]]; "update:check": [on: boolean]; "update:meters": [meters: number]
  go: [pin: PlacesPin]; around: [pin: PlacesPin]; point: [at: GeoPoint]
}>()

const wayButton = ref<InstanceType<typeof BaseButton> | null>(null)
defineExpose({ focusDirections: () => wayButton.value?.$el.focus({ preventScroll: true }) })
const distances = computed(() => [...new Set([...PLACES_DISTANCES, props.meters])].sort((a, b) => a - b).map((m) => ({ value: String(m), label: formatDistance(m) })))
</script>

<template>
  <div :class="['flex flex-wrap items-center', flat ? 'flat flex-none !flex-nowrap' : 'gap-2']" data-test="places-tools">
    <BaseButton ref="wayButton" variant="secondary" icon="route" :icon-only="flat" :label="ROUTE_TITLE" :aria-expanded="underway" data-test="places-directions" @click="emit('directions')">{{ ROUTE_TITLE }}</BaseButton>
    <PlacesFilters :flat="flat" :needs="needs" :chosen="chosen" :check="check" @update:chosen="emit('update:chosen', $event)" @update:check="emit('update:check', $event)" />
    <PlacesSaved :flat="flat" :saved="saved" :start="start" @go="emit('go', $event)" @around="emit('around', $event)" @point="emit('point', $event)" />
    <SelectInput :model-value="String(meters)" :options="distances" :label="PLACES_DISTANCE_LABEL" @update:model-value="emit('update:meters', Number($event))" />
  </div>
</template>

<style scoped>
/* No frames: four boxes in a row would compete with the map above them. */
.flat > :deep(button),
.flat > :deep(div > button) { @apply min-w-11 border-transparent px-2 font-sans shadow-none; }
.flat > :deep(select) { @apply border-transparent bg-transparent px-1 font-sans font-medium; }
</style>
