<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import Panel from "../common/layout/Panel.vue"
import PlaceSearch from "./PlaceSearch.vue"
import PlacesStorage from "./PlacesStorage.vue"
import { PlacesService } from "../../services/places/placesService"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import { toPlaces } from "../../router/routes"
import {
  PLACES_FAILED, PLACES_FAILED_NEXT, PLACES_OFF_BODY, PLACES_OFF_LINK, PLACES_OFF_TITLE, PLACES_START_REMOVED, PLACES_START_SAVED, PRIVACY_LINES, PRIVACY_TITLE,
  START_CHANGE, START_CLEAR, START_INFO, START_NONE, START_TITLE,
} from "../../constants/places"
import type { NamedPlace, PlacesState } from "../../types/places"

// Where a look around begins when the browser gives no location, what the map takes on this computer, and what each outside service sees.
const toast = useToast()
const state = ref<PlacesState | null>(null)
const error = ref("")
const saving = ref(false)
const changing = ref(false)
const start = computed(() => state.value?.start ?? null)

async function read() {
  error.value = ""
  try {
    state.value = await PlacesService.state()
  } catch (err) {
    error.value = errorMessage(err, PLACES_FAILED)
  }
}
onMounted(read)

async function change(run: () => Promise<unknown>, said: string) {
  saving.value = true
  try {
    await run()
    await read()
    changing.value = false
    toast.success(said)
  } catch (err) {
    toast.error(errorMessage(err, PLACES_FAILED))
  } finally {
    saving.value = false
  }
}
const set = (p: NamedPlace) => change(() => PlacesService.setStart({ lat: p.lat, lon: p.lon }, p.name), PLACES_START_SAVED(p.name))
const clear = () => change(() => PlacesService.clearStart(), PLACES_START_REMOVED)
</script>

<template>
  <div class="flex max-w-[1072px] flex-col gap-4">
    <LoadingState v-if="!state && !error" :label="START_TITLE" :rows="2" />
    <ErrorState v-else-if="error" :title="PLACES_FAILED" :cause="error" :next="PLACES_FAILED_NEXT" />
    <EmptyState v-else-if="!state?.enabled" :title="PLACES_OFF_TITLE" :body="PLACES_OFF_BODY">
      <template #action><RouterLink :to="toPlaces('modules')" class="text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2">{{ PLACES_OFF_LINK }}</RouterLink></template>
    </EmptyState>
    <Panel v-else :title="START_TITLE" :info="START_INFO">
      <div class="flex max-w-[60ch] flex-col gap-3">
        <div v-if="start" class="flex flex-wrap items-center gap-2" data-test="start-point">
          <span class="mr-auto font-medium text-primary">{{ start.name }}</span>
          <BaseButton size="sm" variant="secondary" :disabled="saving" @click="changing = !changing">{{ START_CHANGE }}</BaseButton>
          <BaseButton size="sm" variant="ghost" :disabled="saving" @click="clear">{{ START_CLEAR }}</BaseButton>
        </div>
        <p v-else class="m-0 text-muted">{{ START_NONE }}</p>
        <PlaceSearch v-if="!start || changing" :near="start" @pick="set" />
      </div>
    </Panel>
    <PlacesStorage v-if="state?.enabled" :start="start" />
    <Panel :title="PRIVACY_TITLE">
      <dl class="m-0 grid gap-x-6 gap-y-2 sm:grid-cols-[210px_minmax(0,1fr)]">
        <template v-for="l in PRIVACY_LINES" :key="l.who">
          <dt class="font-medium text-primary">{{ l.who }}</dt>
          <dd class="m-0 max-w-[70ch] text-secondary max-sm:mb-2">{{ l.sees }}</dd>
        </template>
      </dl>
    </Panel>
  </div>
</template>
