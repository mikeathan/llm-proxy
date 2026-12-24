<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import CheckboxGroup from "../common/forms/CheckboxGroup.vue"
import FormField from "../common/forms/FormField.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import Meter from "../common/display/Meter.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import Panel from "../common/layout/Panel.vue"
import PlaceSearch from "./PlaceSearch.vue"
import { PlacesService } from "../../services/places/placesService"
import { useMapStorage } from "../../composables/places/useMapStorage"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import { formatDistance } from "../../utils/format/distance"
import { formatMegabytes } from "../../utils/format/units"
import {
  AREA_GUESS, AREA_LAYERS, AREA_LAYERS_LABEL, AREA_LIMIT_NOTE, AREA_REMOVE, AREA_REMOVE_ASK, AREA_SAVE, AREA_SIZE, AREA_SIZES, AREA_STATES, AREA_UPDATE, AREA_WHERE, AREAS_ADD,
  AREAS_NONE, AREAS_TITLE, PLACES_FAILED, STORAGE_CACHE, STORAGE_CLEAR, STORAGE_CLEARED, STORAGE_INFO, STORAGE_LIMIT, STORAGE_LIMITS, STORAGE_TITLE,
} from "../../constants/places"
import type { GeoPoint, MapArea, MapAreaRequest, MapLayer } from "../../types/places"

// What the map takes on this computer: what was looked at lately, up to a limit the owner sets, and the areas they saved, which stay until they remove them.
const props = defineProps<{ start: (GeoPoint & { name: string }) | null }>()
const toast = useToast()
const { confirm } = useConfirm()
const m = useMapStorage()
onMounted(m.read)

const BYTES_PER_MB = 1024 * 1024
const DEFAULT_SIZE = 5000
const size = (bytes: number) => formatMegabytes(bytes / BYTES_PER_MB)
const limits = computed(() => [...new Set([...STORAGE_LIMITS, m.storage.value?.limit_mb ?? STORAGE_LIMITS[0]!])].sort((a, b) => a - b).map((mb) => ({ value: String(mb), label: formatMegabytes(mb) })))
const sizes = AREA_SIZES.map((s) => ({ value: String(s), label: formatDistance(s) }))
const layerNames = (a: MapArea) => AREA_LAYERS.filter((l) => a.layers.includes(l.value)).map((l) => l.label).join(", ")

const adding = ref(false)
const middle = shallowRef<(GeoPoint & { name: string }) | null>(null)
const form = reactive<{ meters: number; layers: MapLayer[] }>({ meters: DEFAULT_SIZE, layers: ["streets"] })
const guess = ref("")
const refused = ref("")
const request = computed<MapAreaRequest | null>(() => (middle.value && form.layers.length ? { name: middle.value.name, lat: middle.value.lat, lon: middle.value.lon, meters: form.meters, layers: form.layers } : null))

function begin() {
  adding.value = !adding.value
  middle.value = middle.value ?? props.start
}

let turn = 0
watch(request, async (area) => {
  const mine = ++turn
  guess.value = ""
  refused.value = ""
  if (!area) return
  try {
    const g = await PlacesService.guess(area)
    if (mine === turn) guess.value = AREA_GUESS(size(g.bytes))
  } catch (err) {
    if (mine === turn) refused.value = errorMessage(err, PLACES_FAILED)
  }
})

async function change(run: () => Promise<void>, said = "") {
  try {
    await run()
    if (said) toast.success(said)
  } catch (err) {
    toast.error(errorMessage(err, PLACES_FAILED))
  }
}
const save = () => change(async () => {
  if (!request.value) return
  await m.saveArea(request.value)
  adding.value = false
})
async function remove(a: MapArea) {
  if (await confirm(AREA_REMOVE_ASK(a.name, size(a.bytes)))) await change(() => m.removeArea(a.id))
}
</script>

<template>
  <Panel :title="STORAGE_TITLE" :info="STORAGE_INFO">
    <p v-if="m.error.value" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ m.error.value }}</p>
    <div v-if="m.storage.value" class="flex max-w-[760px] flex-col gap-5" data-test="map-storage">
      <div class="grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_auto_auto]">
        <Meter :label="STORAGE_CACHE" :value="m.storage.value.cache_bytes / BYTES_PER_MB" :max="m.storage.value.limit_mb" :text="`${size(m.storage.value.cache_bytes)} of ${formatMegabytes(m.storage.value.limit_mb)}`" />
        <SelectInput :model-value="String(m.storage.value.limit_mb)" :options="limits" :label="STORAGE_LIMIT" @update:model-value="change(() => m.setLimit(Number($event)))" />
        <BaseButton variant="secondary" class-name="sm:!h-8" :disabled="m.busy.value || !m.storage.value.cache_bytes" data-test="cache-clear" @click="change(m.clear, STORAGE_CLEARED)">{{ STORAGE_CLEAR }}</BaseButton>
      </div>

      <section class="flex flex-col gap-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <MicroLabel>{{ m.storage.value.areas.length ? `${AREAS_TITLE}: ${size(m.storage.value.area_bytes)} of ${size(m.storage.value.area_limit)}` : AREAS_TITLE }}</MicroLabel>
          <BaseButton size="sm" variant="secondary" icon="plus" :aria-expanded="adding" data-test="area-add" @click="begin">{{ AREAS_ADD }}</BaseButton>
        </div>
        <div v-if="adding" class="flex flex-col gap-3 rounded-[var(--radius-md)] bg-canvas p-3" data-test="area-form">
          <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ AREA_WHERE }}<template v-if="middle">: <span class="text-primary" data-test="area-middle">{{ middle.name }}</span></template></span>
          <PlaceSearch :near="middle" @pick="middle = $event" />
          <form class="flex flex-col gap-3" @submit.prevent="save">
            <FormField :label="AREA_SIZE"><SelectInput class="w-fit" :model-value="String(form.meters)" :options="sizes" :label="AREA_SIZE" @update:model-value="form.meters = Number($event)" /></FormField>
            <CheckboxGroup :model-value="form.layers" :options="[...AREA_LAYERS]" :label="AREA_LAYERS_LABEL" @update:model-value="form.layers = $event as MapLayer[]" />
            <p v-if="refused" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ refused }}</p>
            <p class="m-0 max-w-[70ch] text-[length:var(--text-small)] text-muted">{{ AREA_LIMIT_NOTE }}</p>
            <div class="flex items-center gap-3">
              <BaseButton type="submit" :disabled="!guess || m.busy.value" data-test="area-save">{{ AREA_SAVE }}</BaseButton>
              <span class="text-[length:var(--text-small)] text-secondary" role="status">{{ guess }}</span>
            </div>
          </form>
        </div>
        <p v-if="!m.storage.value.areas.length && !adding" class="m-0 text-muted">{{ AREAS_NONE }}</p>
        <ul class="m-0 flex list-none flex-col p-0">
          <li v-for="a in m.storage.value.areas" :key="a.id" class="flex flex-col gap-1.5 border-b border-hairline py-2 last:border-b-0" :data-area="a.id">
            <div class="flex items-center gap-2">
              <span class="mr-auto min-w-0">
                <span class="block truncate font-medium text-primary">{{ a.name }}</span>
                <span class="block text-[length:var(--text-small)] text-muted">{{ [AREA_STATES[a.state], formatDistance(a.meters), layerNames(a), size(a.bytes)].join(", ") }}</span>
              </span>
              <BaseButton v-if="a.state === 'kept' || a.state === 'stopped'" size="sm" variant="ghost" icon="refresh" :disabled="m.busy.value" @click="change(() => m.updateArea(a.id))">{{ AREA_UPDATE }}</BaseButton>
              <BaseButton size="sm" variant="ghost" icon="trash" icon-only :label="AREA_REMOVE(a.name)" :disabled="m.busy.value" @click="remove(a)" />
            </div>
            <Meter v-if="a.state === 'loading' && a.total" :label="AREA_STATES.loading" state="running" :value="a.done ?? 0" :max="a.total" />
            <p v-if="a.note" class="m-0 max-w-[70ch] text-[length:var(--text-small)] text-secondary">{{ a.note }}</p>
          </li>
        </ul>
      </section>
    </div>
  </Panel>
</template>
