<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import RouteEndField from "./RouteEndField.vue"
import { formatDistance } from "../../utils/format/distance"
import { formatTravelTime } from "../../utils/format/time"
import { directionsLink } from "../../utils/places/geo"
import {
  MAP_FIX, PLACES_RETRY, POSITION_PROBLEMS, ROUTE_BACK, ROUTE_ELSEWHERE, ROUTE_FAILED, ROUTE_FAILED_NEXT, ROUTE_FROM, ROUTE_LOADING, ROUTE_SENT, ROUTE_STEPS_HIDE, ROUTE_STEPS_SHOW,
  ROUTE_SWAP, ROUTE_TIME_NOTE, ROUTE_TITLE, ROUTE_TO, TRAVEL_LABEL, TRAVEL_WAYS,
} from "../../constants/places"
import type { Directions, GeoPoint, PlacesPin, PositionProblem, RouteEnd, RouteEndId, TravelBy } from "../../types/places"

// The way to a place, in the space its details had. Everything about a route is in here and on the map while it is open, and nothing of it anywhere else.
// Folded, under a phone's map, it says how long and how far, and the rest waits. The names of streets were written by others, so they are only ever set as text.
const props = defineProps<{
  from: RouteEnd | null; to: RouteEnd | null; by: TravelBy; editing: RouteEndId | null; route: Directions | null; busy: boolean; error: string
  problem: PositionProblem | null; locating: boolean; folded?: boolean; start?: PlacesPin; saved: PlacesPin[]; near: GeoPoint | null
}>()
const emit = defineEmits<{
  close: []; edit: [which: RouteEndId | null]; pick: [which: RouteEndId, end: RouteEnd]; locate: [which: RouteEndId]; swap: []; travel: [by: TravelBy]; retry: []; show: [at: GeoPoint]
}>()

const ENDS: readonly { id: RouteEndId; label: string }[] = [{ id: "from", label: ROUTE_FROM }, { id: "to", label: ROUTE_TO }]
const LINK = "inline-flex items-center text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
const title = ref<HTMLElement | null>(null)
const steps = ref(false)
watch(() => props.route, () => { steps.value = false })
onMounted(() => title.value?.focus({ preventScroll: true }))
const why = computed(() => (props.problem ? POSITION_PROBLEMS[props.problem] : null))
</script>

<template>
  <article class="flex flex-col" :aria-label="ROUTE_TITLE" data-test="route-panel">
    <div class="sticky top-0 z-[1] border-b border-hairline bg-surface px-1.5 py-1 sm:max-lg:static">
      <BaseButton size="sm" variant="ghost" icon="chevron-left" data-test="route-close" @click="emit('close')">{{ ROUTE_BACK }}</BaseButton>
    </div>
    <div class="flex flex-col gap-3 p-3">
      <h3 ref="title" tabindex="-1" :class="{ 'sr-only': folded }" class="m-0 text-[17px] font-semibold leading-6 text-primary focus:outline-none">{{ ROUTE_TITLE }}</h3>
      <div v-show="!folded" class="flex items-center gap-1.5">
        <div class="flex min-w-0 flex-1 flex-col gap-1.5">
          <RouteEndField
            v-for="e in ENDS" :key="e.id" :label="e.label" :end="props[e.id]" :other="e.id === 'from' ? to : from" :editing="editing === e.id" :start="start" :saved="saved" :near="near" :locating="locating"
            :data-test="`route-${e.id}`" @edit="emit('edit', $event ? e.id : null)" @pick="emit('pick', e.id, $event)" @locate="emit('locate', e.id)"
          />
        </div>
        <BaseButton v-if="!editing" variant="ghost" icon="swap" icon-only :label="ROUTE_SWAP" data-test="route-swap" @click="emit('swap')" />
      </div>
      <Callout v-if="why" tone="warning" :title="why.title" data-test="route-position">{{ why.body }}</Callout>
      <SegmentedControl class="self-start" :model-value="by" :options="[...TRAVEL_WAYS]" :label="TRAVEL_LABEL" @update:model-value="emit('travel', $event as TravelBy)" />

      <LoadingState v-if="busy" :label="ROUTE_LOADING" :rows="2" />
      <ErrorState v-else-if="error" class="!px-0 !py-2" :title="ROUTE_FAILED" :cause="error" :next="ROUTE_FAILED_NEXT">
        <template #action>
          <div class="flex flex-wrap items-center gap-3 text-[length:var(--text-small)]">
            <BaseButton size="sm" @click="emit('retry')">{{ PLACES_RETRY }}</BaseButton>
            <a v-if="to" :href="directionsLink(to)" target="_blank" rel="noopener noreferrer" :class="LINK">{{ ROUTE_ELSEWHERE }}</a>
          </div>
        </template>
      </ErrorState>
      <template v-else-if="route">
        <div role="status" data-test="route-found">
          <p class="m-0 flex items-baseline gap-2"><span class="text-[17px] font-semibold text-primary">{{ formatTravelTime(route.seconds) }}</span><span class="text-secondary">{{ formatDistance(route.meters) }}</span></p>
          <p class="m-0 text-[length:var(--text-small)] text-muted">{{ ROUTE_TIME_NOTE[by] }}</p>
          <p v-for="n in route.notes ?? []" :key="n" class="m-0 text-[length:var(--text-small)] text-secondary">{{ n }}</p>
        </div>
        <div v-if="route.steps.length" v-show="!folded">
          <BaseButton size="sm" variant="secondary" :icon="steps ? 'chevron-up' : 'chevron-down'" :aria-expanded="steps" data-test="route-steps-toggle" @click="steps = !steps">
            {{ steps ? ROUTE_STEPS_HIDE : ROUTE_STEPS_SHOW(route.steps.length) }}
          </BaseButton>
          <ol v-if="steps" class="m-0 mt-2 list-none p-0 text-[length:var(--text-small)]" data-test="route-steps">
            <li v-for="(s, i) in route.steps" :key="i" class="border-b border-hairline last:border-b-0">
              <button type="button" class="grid w-full grid-cols-[minmax(0,1fr)_auto] items-baseline gap-3 px-1 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset max-sm:min-h-11" @click="emit('show', s.at)">
                <span class="break-words text-primary">{{ s.text }}</span><span class="tabular-nums text-muted">{{ s.meters ? formatDistance(s.meters) : "" }}</span>
              </button>
            </li>
          </ol>
        </div>
      </template>
      <footer v-show="!folded" class="border-t border-hairline pt-2.5 text-[11px] text-muted">
        {{ ROUTE_SENT }}
        <a :href="MAP_FIX.href" target="_blank" rel="noopener noreferrer" :class="LINK">{{ MAP_FIX.label }}</a>
      </footer>
    </div>
  </article>
</template>
