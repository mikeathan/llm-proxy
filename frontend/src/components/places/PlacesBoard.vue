<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { useRoute } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import PlaceSearch from "./PlaceSearch.vue"
import PlacesList from "./PlacesList.vue"
import PlacesMap from "./PlacesMap.vue"
import PlacesPinPanel from "./PlacesPinPanel.vue"
import { usePlaces } from "../../composables/places/usePlaces"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import { formatDistance } from "../../utils/format/distance"
import { toPlaces, toSettings } from "../../router/routes"
import {
  PLACES_DISTANCE_LABEL, PLACES_DISTANCES, PLACES_FAILED, PLACES_FAILED_NEXT, PLACES_FORGET_LOCATION, PLACES_FROM_WORDS, PLACES_HTTPS_LINK, PLACES_KINDS_LABEL,
  PLACES_LOADING, PLACES_NOTHING_BODY, PLACES_NOTHING_TITLE, PLACES_NOWHERE_BODY, PLACES_NOWHERE_TITLE, PLACES_OFF_BODY, PLACES_OFF_LINK, PLACES_OFF_TITLE,
  PLACES_PIN, PLACES_PIN_MIDDLE, PLACES_REMOVED, PLACES_REMOVE_SAVED, PLACES_RETRY, PLACES_SAVED, PLACES_SAVED_NONE, PLACES_SAVED_TITLE, PLACES_START_SAVED,
  PLACES_USE_LOCATION, PLACES_WHAT_HINT, PLACES_WHAT_LABEL, POSITION_PROBLEMS, placesFoundLine,
} from "../../constants/places"
import type { GeoPoint, MapScene, PlacesPin } from "../../types/places"

// Around me, the Places stack's page on the dashboard: where to look, what for, and how far above; the map and the same places as a list below, side by side on
// a wide screen and one above the other on a phone. A click on the map drops a pin to look around, keep or start from. A link from the chat opens a kept map.
const route = useRoute()
const toast = useToast()
const p = usePlaces()
const map = ref<InstanceType<typeof PlacesMap> | null>(null)
const words = ref("")
const saving = ref(false)
const savedOpen = ref(false)

const wanted = computed(() => (typeof route.query.result === "string" ? route.query.result : undefined))
onMounted(() => p.load(wanted.value))
watch(wanted, (id) => { if (id) void p.load(id) })

const kindOptions = computed(() => p.kinds.value.map((k) => ({ value: k.id, label: k.label })))
const distanceOptions = computed(() => [...new Set([...PLACES_DISTANCES, p.meters.value])].sort((a, b) => a - b).map((m) => ({ value: String(m), label: formatDistance(m) })))
const scene = computed<MapScene>(() => ({
  centre: p.centre.value?.point ?? null, meters: p.meters.value, places: p.result.value?.places ?? NONE, saved: p.saved.value, pin: p.pin.value, selected: p.selected.value,
}))
const NONE: MapScene["places"] = []
const foundLine = computed(() => {
  const r = p.result.value
  return r ? placesFoundLine(r.what, r.total, r.places.length, formatDistance(r.meters)) : ""
})
const problem = computed(() => (p.problem.value ? POSITION_PROBLEMS[p.problem.value] : null))

function pickKind(id: string) {
  words.value = ""
  p.setWhat(id)
}

async function change(run: () => Promise<void>) {
  saving.value = true
  try {
    await run()
  } catch (err) {
    toast.error(errorMessage(err, PLACES_FAILED))
  } finally {
    saving.value = false
  }
}
const save = (at: GeoPoint, name: string) => change(async () => {
  const kept = await p.savePlace({ lat: at.lat, lon: at.lon }, name)
  p.dropPin(null)
  toast.success(PLACES_SAVED(kept.name))
})
const startHere = (at: GeoPoint, name: string) => change(async () => {
  await p.makeStart(at, name || PLACES_PIN)
  toast.success(PLACES_START_SAVED(name || PLACES_PIN))
})
const removeSaved = (pin: PlacesPin) => change(async () => {
  await p.removePlace(pin.id)
  toast.undoable(PLACES_REMOVED(pin.name), () => void change(async () => { await p.savePlace({ lat: pin.lat, lon: pin.lon }, pin.name) }))
})
const forget = () => change(p.forgetLocation)
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3">
    <LoadingState v-if="p.loading.value" :label="PLACES_LOADING" :rows="4" />
    <ErrorState v-else-if="p.loadError.value" :title="PLACES_FAILED" :cause="p.loadError.value" :next="PLACES_FAILED_NEXT">
      <template #action><BaseButton @click="p.load(wanted)">{{ PLACES_RETRY }}</BaseButton></template>
    </ErrorState>
    <EmptyState v-else-if="!p.enabled.value" :title="PLACES_OFF_TITLE" :body="PLACES_OFF_BODY">
      <template #action><RouterLink :to="toPlaces('modules')" class="text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2">{{ PLACES_OFF_LINK }}</RouterLink></template>
    </EmptyState>

    <template v-else>
      <div class="grid grid-cols-[minmax(0,1fr)_auto] gap-2 lg:grid-cols-[auto_minmax(220px,1fr)_minmax(200px,1fr)_auto]">
        <BaseButton icon="pin" class-name="sm:!h-8" :loading="p.locating.value" data-test="use-location" @click="p.useLocation()">{{ PLACES_USE_LOCATION }}</BaseButton>
        <PlaceSearch class="max-lg:order-1 max-lg:col-span-2" :near="p.centre.value?.point ?? null" @pick="p.lookAround($event)" />
        <form class="flex min-w-0 gap-1.5 max-lg:order-2 max-lg:col-span-2" @submit.prevent="p.setWhat(words)">
          <SearchInput v-model="words" class="flex-1" :label="PLACES_WHAT_LABEL" :placeholder="PLACES_WHAT_HINT" />
          <BaseButton type="submit" variant="secondary" class-name="sm:!h-8" :disabled="!words.trim() || !p.centre.value">Find</BaseButton>
        </form>
        <SelectInput :model-value="String(p.meters.value)" :options="distanceOptions" :label="PLACES_DISTANCE_LABEL" @update:model-value="p.setMeters(Number($event))" />
      </div>
      <SegmentedControl :model-value="p.what.value" :options="kindOptions" :label="PLACES_KINDS_LABEL" strip @update:model-value="pickKind" />

      <Callout v-if="problem" tone="warning" :title="problem.title" data-test="position-problem">
        {{ problem.body }}
        <template v-if="p.problem.value === 'insecure'" #actions>
          <RouterLink :to="toSettings('sign-in')" class="text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2">{{ PLACES_HTTPS_LINK }}</RouterLink>
        </template>
      </Callout>

      <!-- On a phone the map stays under the page's header (h-12) while the list moves below it, so a place chosen in the list is seen on the map. -->
      <div class="grid grid-cols-[minmax(0,1fr)] rounded-[var(--radius-md)] border border-strong lg:overflow-hidden lg:h-[max(460px,calc(100dvh-330px))] lg:grid-cols-[minmax(0,1fr)_360px]">
        <PlacesMap ref="map" class="h-[38dvh] max-lg:sticky max-lg:top-12 max-lg:z-10 max-lg:border-b max-lg:border-strong lg:h-full" :scene="scene" @select="p.selected.value = $event" @drop="p.dropPin($event)" />
        <div class="flex min-h-0 flex-col bg-surface lg:overflow-y-auto lg:border-l lg:border-strong" data-test="places-side">
          <PlacesPinPanel
            v-if="p.pin.value" :pin="p.pin.value" :from="p.centre.value?.point ?? null" :busy="saving"
            @look="p.lookAroundPin()" @save="save(p.pin.value!, $event)" @start="startHere(p.pin.value!, $event)" @remove="p.dropPin(null)"
          />
          <header v-if="p.centre.value" class="flex flex-col gap-0.5 border-b border-hairline px-3 py-2.5">
            <h2 class="m-0 text-[15px] font-semibold text-primary" data-test="places-centre">{{ p.centre.value.name }}</h2>
            <p class="m-0 text-[length:var(--text-small)] text-muted">
              {{ PLACES_FROM_WORDS[p.centre.value.from] }}
              <button v-if="p.centre.value.from === 'here'" type="button" class="text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" @click="forget">{{ PLACES_FORGET_LOCATION }}</button>
            </p>
            <p v-if="foundLine" role="status" class="m-0 mt-1 text-[length:var(--text-small)] text-secondary" data-test="places-found">{{ foundLine }}</p>
            <p v-for="n in p.result.value?.notes ?? []" :key="n" class="m-0 text-[length:var(--text-small)] text-muted">{{ n }}</p>
          </header>

          <LoadingState v-if="p.busy.value" class="px-3 py-3" :label="PLACES_LOADING" :rows="5" />
          <ErrorState v-else-if="p.error.value" class="px-3" :title="PLACES_FAILED" :cause="p.error.value" :next="PLACES_FAILED_NEXT">
            <template #action><BaseButton :disabled="!p.centre.value" @click="p.look()">{{ PLACES_RETRY }}</BaseButton></template>
          </ErrorState>
          <EmptyState v-else-if="!p.centre.value" class="px-3" :title="PLACES_NOWHERE_TITLE" :body="PLACES_NOWHERE_BODY" />
          <EmptyState v-else-if="p.result.value && !p.result.value.places.length" class="px-3" :title="PLACES_NOTHING_TITLE" :body="PLACES_NOTHING_BODY" />
          <PlacesList v-else-if="p.result.value" :result="p.result.value" :selected="p.selected.value" @select="p.selected.value = $event" @save="save($event, $event.name || $event.type)" />
        </div>
      </div>

      <div class="flex items-start justify-between gap-3 max-sm:flex-col-reverse">
        <Disclosure v-model:open="savedOpen" quiet :title="`${PLACES_SAVED_TITLE} (${p.saved.value.length})`" class="min-w-0 flex-1 max-sm:w-full" data-test="saved-places">
          <p v-if="!p.saved.value.length" class="m-0 text-[length:var(--text-small)] text-muted">{{ PLACES_SAVED_NONE }}</p>
          <ul v-else class="m-0 flex list-none flex-col p-0">
            <li v-for="s in p.saved.value" :key="s.id" class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 border-b border-hairline py-1 last:border-b-0">
              <button type="button" class="truncate text-left text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" @click="p.lookAround(s)">{{ s.name }}</button>
              <BaseButton icon="trash" icon-only size="sm" variant="ghost" :label="PLACES_REMOVE_SAVED(s.name)" :disabled="saving" @click="removeSaved(s)" />
            </li>
          </ul>
        </Disclosure>
        <BaseButton size="sm" variant="ghost" icon="pin" data-test="pin-middle" @click="p.dropPin(map?.middle() ?? null)">{{ PLACES_PIN_MIDDLE }}</BaseButton>
      </div>
    </template>
  </div>
</template>
