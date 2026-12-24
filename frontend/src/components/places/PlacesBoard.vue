<script setup lang="ts">
import { computed, nextTick, onMounted, ref, shallowRef, watch } from "vue"
import { useRoute } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import PlaceDetails from "./PlaceDetails.vue"
import PlaceSearch from "./PlaceSearch.vue"
import PlacesKinds from "./PlacesKinds.vue"
import PlacesList from "./PlacesList.vue"
import PlacesMap from "./PlacesMap.vue"
import PlacesPinPanel from "./PlacesPinPanel.vue"
import PlacesTools from "./PlacesTools.vue"
import RoutePanel from "./RoutePanel.vue"
import Icon from "../icons/Icon.vue"
import { useDirections } from "../../composables/places/useDirections"
import { useMapLook } from "../../composables/places/useMapLook"
import { usePlaces } from "../../composables/places/usePlaces"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import { motionScroll } from "../../utils/motion"
import { placeKey, worthSearching } from "../../utils/places/geo"
import { formatDistance } from "../../utils/format/distance"
import { toPlaces, toSettings } from "../../router/routes"
import {
  PLACE_BACK, PLACE_BACK_MAP, PLACES_FAILED, PLACES_FAILED_NEXT, PLACES_FORGET_LOCATION, PLACES_FROM_WORDS, PLACES_HERE, PLACES_HTTPS_LINK, PLACES_LOADING,
  PLACES_NOTHING_BODY, PLACES_NOTHING_TITLE, PLACES_NOWHERE_BODY, PLACES_NOWHERE_TITLE, PLACES_OFF_BODY, PLACES_OFF_LINK, PLACES_OFF_TITLE, PLACES_PIN, PLACES_PIN_MIDDLE,
  PLACES_REMOVED, PLACES_RETRY, PLACES_SAVED, PLACES_START, PLACES_START_SAVED, PLACES_USE_LOCATION, PLACES_WHAT_HINT, PLACES_WHAT_LABEL, POSITION_PROBLEMS, ROUTE_MAP_POINT, STORAGE_TITLE, placesFoundLine,
} from "../../constants/places"
import type { GeoPoint, MapScene, MapSight, PinWords, PlacesPin, RouteEnd } from "../../types/places"

// Around me, the Places stack's page on the dashboard: where to look, what for, and how far above; the map and the same places as a list below, side by side on
// a wide screen and one above the other on a tablet. A phone gives the space to the map: what was found is one line that opens the list. A place that is
// opened takes the list's space, with the way back on top. A click on the map drops a pin to look around, keep or start from. A link from the chat opens a kept map.
const route = useRoute()
const toast = useToast()
const p = usePlaces()
const way = useDirections()
const tools = ref<InstanceType<typeof PlacesTools> | null>(null)
const { breakpoint } = useResponsiveLayout()
const phone = computed(() => breakpoint.value === "base")
const map = ref<InstanceType<typeof PlacesMap> | null>(null)
const words = ref("")
const saving = ref(false)
const look = useMapLook()
const sight = shallowRef<MapSight | null>(null)
const last = ref<string | null>(null)
const side = ref<HTMLElement | null>(null)
const card = ref<HTMLElement | null>(null)
/** On a phone: the list of what was found is open under the map. */
const listOpen = ref(false)

const wanted = computed(() => (typeof route.query.result === "string" ? route.query.result : undefined))
onMounted(() => p.load(wanted.value))
watch(wanted, (id) => { if (id) void p.load(id) })

const toolsShown = computed(() => ({
  underway: way.active.value, needs: p.state.value?.needs ?? [], chosen: p.needs.value, check: p.check.value, saved: p.saved.value, start: p.state.value?.start, meters: p.meters.value,
}))
const scene = computed<MapScene>(() => ({
  centre: p.centre.value?.point ?? null, meters: p.meters.value, places: underway.value ? NONE : p.result.value?.places ?? NONE, saved: p.saved.value, pin: way.active.value ? null : p.pin.value, selected: p.selected.value,
  focus: way.active.value ? null : focus.value, trip: way.trip.value,
}))
// With both ends of a route known the map is about the way; what was found comes back when the route is closed.
const underway = computed(() => !!way.from.value && !!way.to.value)
// A place that is not one of the list's has no dot of its own yet: the map goes to it and names it.
const focus = computed(() => {
  const s = p.subject.value
  return s && !p.selected.value ? { lat: s.lat, lon: s.lon, name: s.name } : null
})
const NONE: MapScene["places"] = []
const foundLine = computed(() => {
  const r = p.result.value
  return r ? placesFoundLine(r.what, r.total, r.places.length, formatDistance(r.meters)) : ""
})
const offer = computed(() => !way.active.value && !(phone.value && (panelOpen.value || listOpen.value)) && !!sight.value && !p.busy.value && worthSearching(p.centre.value?.point ?? null, p.meters.value, sight.value))
const groups = computed(() => [...new Set(p.saved.value.map((s) => s.group ?? "").filter(Boolean))])
const problem = computed(() => (p.problem.value ? POSITION_PROBLEMS[p.problem.value] : null))

/** What stands in the list's place and has to be read: no place to look around, a search that failed, or nothing found. */
const mustRead = computed(() => !p.busy.value && (!!p.error.value || !p.centre.value || p.result.value?.places.length === 0))
const panelOpen = computed(() => way.active.value || !!p.subject.value || !!p.pin.value)
const listShown = computed(() => !phone.value || listOpen.value || mustRead.value)
const resultsLine = computed(() => phone.value && !panelOpen.value && !mustRead.value)
// The list holds the same places, so it takes over where the map cannot be drawn.
watch(() => map.value?.status, (status) => { if (status === "unsupported") listOpen.value = true })

function pickKind(what: string) {
  words.value = ""
  p.setWhat(what)
}

// While a route is open a press on the map only fills the end that is being chosen.
function openFound(key: string) {
  if (way.active.value) {
    const found = p.result.value?.places.find((f, i) => placeKey(f, i) === key)
    if (found) way.press({ name: found.name || found.type, lat: found.lat, lon: found.lon })
    return
  }
  last.value = key
  p.openFound(key)
}
function dropPin(at: GeoPoint | null) {
  if (at && way.active.value) way.press({ name: ROUTE_MAP_POINT, ...at })
  else p.dropPin(at)
}
/** A phone has little room beside an open place or list, so there the first press on the empty map clears them and only the next one drops a pin. */
function pressMap(at: GeoPoint) {
  if (phone.value && !way.active.value && (p.subject.value || listOpen.value)) {
    p.closePlace()
    listOpen.value = false
  } else dropPin(at)
}
/** Where a route starts without being told: where the browser last said the owner is, or their start point. */
function knownStart(): RouteEnd | null {
  const { here, start } = p.state.value ?? {}
  if (here) return { name: PLACES_HERE, lat: here.lat, lon: here.lon }
  return start ? { name: start.name || PLACES_START, lat: start.lat, lon: start.lon } : null
}
function openWay() {
  const s = p.subject.value!
  way.open({ name: p.savedSubject.value?.name ?? s.name, lat: s.lat, lon: s.lon }, knownStart())
}
const openWayToPin = () => way.open({ name: PLACES_PIN, ...p.pin.value! }, knownStart())
/** The board's own button: to what is open, a pin or a place, else from any address to any other. */
function toggleWay() {
  if (way.active.value) way.close()
  else if (p.pin.value) openWayToPin()
  else if (p.subject.value) openWay()
  else way.open(null, knownStart())
}
/** Back takes its own button away, so the keyboard goes on at the one that opens directions. */
async function backFromWay() {
  way.close()
  await nextTick()
  if (document.activeElement === document.body) tools.value?.focusDirections()
}
// A new look around takes the place of the route, as it does of an open place.
watch(() => p.busy.value, (busy) => { if (busy) way.close() })
watch(() => p.result.value, () => { last.value = null })
// A panel opens at its top, on a phone too, where the list may be scrolled far below the map.
watch([() => p.subject.value, () => way.active.value], async ([s, onTheWay]) => {
  if (!s && !onTheWay) return
  await nextTick()
  const el = side.value
  if (!el) return
  el.scrollTo?.({ top: 0 })
  if (phone.value) return
  // Below the map the page itself scrolls, and "nearest" may line up the end of a long panel and leave its way back under the map.
  const block = getComputedStyle(el).overflowY === "auto" ? "nearest" : "start"
  el.firstElementChild?.scrollIntoView?.({ block, behavior: motionScroll("smooth") })
})
// On a phone the map and what opens under it fit the screen together, once the page stands at their end.
watch(() => panelOpen.value || listOpen.value, async (open) => {
  if (!open || !phone.value) return
  await nextTick()
  card.value?.scrollIntoView?.({ block: "end", behavior: motionScroll("smooth") })
})
function openSaved(id: number) {
  const pin = p.saved.value.find((s) => s.id === id)
  if (pin && way.active.value) way.press({ name: pin.name, lat: pin.lat, lon: pin.lon })
  else if (pin) p.openSaved(pin)
}
/** Closes the route and lets the map go back first, so that what comes next has the last word on where it looks. */
async function leaveWay() {
  way.close()
  await nextTick()
}
async function goToSaved(pin: PlacesPin) {
  if (way.active.value) await leaveWay()
  p.openSaved(pin)
}
async function goToPoint(at: GeoPoint) {
  if (way.active.value) await leaveWay()
  p.dropPin(at)
  map.value?.goTo(at)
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
const savePlace = (name: string) => change(async () => {
  const at = p.subject.value!
  toast.success(PLACES_SAVED((await p.savePlace({ lat: at.lat, lon: at.lon }, name, at.id ? { place: at.id } : {})).name))
})
const changeSaved = (pin: PlacesPin, next: PinWords) => change(() => p.changePlace(pin.id, next))
const removeSaved = (pin: PlacesPin) => change(async () => {
  await p.removePlace(pin.id)
  const { id: _id, name, lat, lon, ...more } = pin
  toast.undoable(PLACES_REMOVED(name), () => void change(async () => { await p.savePlace({ lat, lon }, name, more) }))
})
const forget = () => change(p.forgetLocation)
</script>

<template>
  <div class="places-board flex min-w-0 flex-col gap-3 max-sm:gap-2">
    <LoadingState v-if="p.loading.value" :label="PLACES_LOADING" :rows="4" />
    <ErrorState v-else-if="p.loadError.value" :title="PLACES_FAILED" :cause="p.loadError.value" :next="PLACES_FAILED_NEXT">
      <template #action><BaseButton @click="p.load(wanted)">{{ PLACES_RETRY }}</BaseButton></template>
    </ErrorState>
    <EmptyState v-else-if="!p.enabled.value" :title="PLACES_OFF_TITLE" :body="PLACES_OFF_BODY">
      <template #action><RouterLink :to="toPlaces('modules')" class="text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2">{{ PLACES_OFF_LINK }}</RouterLink></template>
    </EmptyState>

    <template v-else>
      <!-- A phone has one field and one row of categories above the map: the words for "what" are in More, which searches any. -->
      <div class="grid grid-cols-[minmax(0,1fr)_auto] gap-2 lg:grid-cols-[minmax(220px,1fr)_minmax(200px,1fr)_auto]">
        <PlaceSearch :near="p.centre.value?.point ?? null" @pick="p.pickNamed($event)" />
        <form class="flex min-w-0 gap-1.5 max-lg:order-1 max-lg:col-span-2 max-sm:hidden" @submit.prevent="p.setWhat(words)">
          <SearchInput v-model="words" class="flex-1" :label="PLACES_WHAT_LABEL" :placeholder="PLACES_WHAT_HINT" />
          <BaseButton type="submit" variant="secondary" class-name="sm:!h-8" :disabled="!words.trim() || !p.centre.value">Find</BaseButton>
        </form>
        <BaseButton icon="locate" variant="secondary" :icon-only="phone" :label="PLACES_USE_LOCATION" :class-name="phone ? '!text-accent-info-text' : '!h-8'" :loading="p.locating.value" data-test="use-location" @click="p.useLocation()">{{ PLACES_USE_LOCATION }}</BaseButton>
      </div>
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <PlacesKinds class="max-sm:w-full" :kinds="p.kinds.value" :quick="p.state.value?.quick ?? []" :what="p.what.value" :busy="saving" @pick="pickKind" @toggle="change(() => p.toggleQuick($event))" @reset="change(p.resetQuick)" />
        <PlacesTools
          v-if="!phone" ref="tools" class="ml-auto" v-bind="toolsShown" @directions="toggleWay" @update:chosen="p.setNeeds($event)" @update:check="p.setCheck($event)" @update:meters="p.setMeters($event)"
          @go="goToSaved" @around="p.lookAround($event)" @point="goToPoint"
        />
      </div>

      <Callout v-if="problem" tone="warning" :title="problem.title" data-test="position-problem">
        {{ problem.body }}
        <template v-if="p.problem.value === 'insecure'" #actions>
          <RouterLink :to="toSettings('sign-in')" class="text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2">{{ PLACES_HTTPS_LINK }}</RouterLink>
        </template>
      </Callout>

      <!-- On a tablet the map stays under the page's header (h-12) while the list moves below it, so a place chosen in the list is seen on the map. On a phone
           the whole card fits the screen: the map takes what its foot leaves, and the foot stays above the bottom tabs before the page is scrolled. -->
      <div ref="card" class="places-card grid grid-cols-[minmax(0,1fr)] max-sm:flex max-sm:flex-col rounded-[var(--radius-md)] border border-hairline max-sm:-mx-4 max-sm:rounded-none max-sm:border-x-0 lg:overflow-hidden lg:h-[max(460px,calc(100dvh-330px))] lg:grid-cols-[minmax(0,1fr)_360px]">
        <PlacesMap
          ref="map" class="max-sm:flex-1 sm:h-[var(--map-height)] sm:max-lg:sticky sm:max-lg:top-12 sm:max-lg:z-10 max-lg:border-b max-lg:border-hairline lg:h-full" :scene="scene" :look="look" :offer="offer"
          @select="openFound" @drop="pressMap" @saved="openSaved" @sight="sight = $event" @search="p.lookInSight(sight!)" @update:look="look = $event"
        />
        <div class="places-foot bg-surface sm:contents" data-test="places-foot">
        <PlacesTools
          v-if="phone" ref="tools" flat v-bind="toolsShown" @directions="toggleWay" @update:chosen="p.setNeeds($event)" @update:check="p.setCheck($event)" @update:meters="p.setMeters($event)"
          @go="goToSaved" @around="p.lookAround($event)" @point="goToPoint"
        />
        <button
          v-if="resultsLine" type="button" :aria-expanded="listOpen" aria-controls="places-side" :disabled="p.busy.value" data-test="places-results"
          class="flex min-h-12 w-full items-center justify-between gap-3 px-3 py-1.5 text-left text-[length:var(--text-small)] font-medium text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset" @click="listOpen = !listOpen"
        >
          <span role="status" class="min-w-0" data-test="places-found">{{ p.busy.value ? PLACES_LOADING : foundLine }}</span>
          <Icon :name="listOpen ? 'chevron-down' : 'chevron-up'" size="sm" class-name="flex-none text-muted" />
        </button>
        <div id="places-side" ref="side" v-show="panelOpen || listShown" :class="['places-side', { 'places-side--short': !way.active.value && !p.subject.value && !listOpen }]" class="flex min-h-0 flex-col bg-surface lg:overflow-y-auto lg:border-l lg:border-hairline max-sm:border-t max-sm:border-hairline" data-test="places-side">
          <PlacesPinPanel
            v-if="p.pin.value && !way.active.value" :pin="p.pin.value" :from="p.centre.value?.point ?? null" :busy="saving"
            @look="p.lookAroundPin()" @save="save(p.pin.value!, $event)" @start="startHere(p.pin.value!, $event)" @remove="p.dropPin(null)" @directions="openWayToPin"
          />
          <RoutePanel
            v-if="way.active.value" class="sm:max-lg:scroll-mb-20 sm:max-lg:scroll-mt-[calc(var(--map-height)+3.5rem)]" :from="way.from.value" :to="way.to.value" :by="way.by.value" :editing="way.editing.value"
            :route="way.route.value" :busy="way.busy.value" :error="way.error.value" :problem="way.problem.value" :locating="way.locating.value"
            :start="p.state.value?.start" :saved="p.saved.value" :near="p.centre.value?.point ?? null"
            @close="backFromWay" @edit="way.editing.value = $event" @pick="way.setEnd" @locate="way.locate($event)" @swap="way.swap()" @travel="way.setBy($event)" @retry="way.read()" @show="map?.goTo($event)"
          />
          <PlaceDetails
            v-else-if="p.subject.value" class="sm:max-lg:scroll-mb-20 sm:max-lg:scroll-mt-[calc(var(--map-height)+3.5rem)]" :subject="p.subject.value" :back="phone && !listOpen ? PLACE_BACK_MAP : PLACE_BACK" :saved="p.savedSubject.value" :saving="saving" :groups="groups"
            @close="p.closePlace()" @save="savePlace" @change="changeSaved(p.savedSubject.value!, $event)" @remove="removeSaved(p.savedSubject.value!)" @look="p.lookAround(p.subject.value)" @directions="openWay"
          />
          <div v-else v-show="listShown" class="flex flex-col">
          <header v-if="p.centre.value" class="flex flex-col gap-0.5 border-b border-hairline px-3 py-2.5">
            <h2 class="m-0 text-[15px] font-semibold text-primary" data-test="places-centre">{{ p.centre.value.name }}</h2>
            <p class="m-0 text-[length:var(--text-small)] text-muted">
              {{ PLACES_FROM_WORDS[p.centre.value.from] }}
              <button v-if="p.centre.value.from === 'here'" type="button" class="text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" @click="forget">{{ PLACES_FORGET_LOCATION }}</button>
            </p>
            <p v-if="foundLine && !resultsLine" role="status" class="m-0 mt-1 text-[length:var(--text-small)] text-secondary" data-test="places-found">{{ foundLine }}</p>
            <p v-for="n in p.result.value?.notes ?? []" :key="n" class="m-0 text-[length:var(--text-small)] text-muted">{{ n }}</p>
          </header>

          <LoadingState v-if="p.busy.value" class="px-3 py-3" :label="PLACES_LOADING" :rows="5" />
          <ErrorState v-else-if="p.error.value" class="px-3" :title="PLACES_FAILED" :cause="p.error.value" :next="PLACES_FAILED_NEXT">
            <template #action><BaseButton :disabled="!p.centre.value" @click="p.look()">{{ PLACES_RETRY }}</BaseButton></template>
          </ErrorState>
          <EmptyState v-else-if="!p.centre.value" class="px-3" :title="PLACES_NOWHERE_TITLE" :body="PLACES_NOWHERE_BODY" />
          <EmptyState v-else-if="p.result.value && !p.result.value.places.length" class="px-3" :title="PLACES_NOTHING_TITLE" :body="PLACES_NOTHING_BODY" />
          <PlacesList v-else-if="p.result.value" :result="p.result.value" :last="last" @select="openFound" />
          </div>
        </div>
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-end gap-3">
        <RouterLink :to="toPlaces()" class="inline-flex items-center text-[length:var(--text-small)] text-muted hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11">{{ STORAGE_TITLE }}</RouterLink>
        <BaseButton size="sm" variant="ghost" icon="pin" data-test="pin-middle" @click="dropPin(map?.middle() ?? null)">{{ PLACES_PIN_MIDDLE }}</BaseButton>
      </div>
    </template>
  </div>
</template>

<style scoped>
/* How much of a tablet's screen the map keeps while its list moves under it; everything that is scrolled into view stops below it. */
.places-board { --map-height: 42dvh; }
@media (max-width: 639px) {
  /* The screen without the page's header (3rem), the bottom tabs, and the field and the row of categories above the map (7rem). `svh`, so that the map keeps
     its size while the browser's own bar comes and goes. */
  .places-card {
    --tabs: calc(3.5rem + env(safe-area-inset-bottom));
    --card-height: max(22rem, calc(100svh - 10rem - var(--tabs)));
    height: var(--card-height);
    scroll-margin-bottom: var(--tabs);
  }
  .places-foot { position: sticky; bottom: var(--tabs); z-index: 10; }
  /* A sticky box is a layer of its own; the sheets opened from the tools have to cover the bottom tabs. */
  .places-foot:has([role="dialog"]) { z-index: 40; }
  .places-side { height: calc(var(--card-height) * 0.45); overflow-y: auto; overscroll-behavior: contain; }
  /* A pin's form or a few words take what they need and leave the rest to the map. */
  .places-side--short { height: auto; max-height: calc(var(--card-height) * 0.5); }
  .places-board :deep(input),
  .places-board :deep(button) { font-family: var(--font-sans); }
}
</style>
