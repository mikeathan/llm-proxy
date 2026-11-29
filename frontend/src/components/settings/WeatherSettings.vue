<script setup lang="ts">
import { computed, ref } from "vue"
import type { GlobalConfig, WeatherConfig, WeatherPlace, WeatherProviderInfo, WeatherTestResult } from "../../types/admin"
import { AdminApiService } from "../../services/admin/adminService"
import { errorMessage } from "../../utils/errors"
import {
  WEATHER_INFO, WEATHER_KEY_HINT, WEATHER_KEY_LABEL, WEATHER_NO_SERVICE, WEATHER_PLACE_CHANGE, WEATHER_PLACE_LABEL, WEATHER_PLACE_NONE, WEATHER_PLACE_NO_MATCH,
  WEATHER_PLACE_SEARCH_BUTTON, WEATHER_PLACE_SEARCH_LABEL, WEATHER_PRIVACY, WEATHER_PROBLEM_FIX, WEATHER_REMOVE_KEY_MESSAGE, WEATHER_SAVE_LABEL,
  WEATHER_SERVICE_LABEL, WEATHER_STATE_LINES, WEATHER_TEST_BUTTON, WEATHER_TEST_FAILED, WEATHER_TEST_OLD, WEATHER_TEST_RUNNING, WEATHER_TEST_SAVE_FIRST,
  WEATHER_TITLE, weatherConditionWord, weatherKeyHelp, weatherRemoveKeyTitle, weatherTestWhere,
} from "../../constants/weather"
import BaseButton from "../common/buttons/BaseButton.vue"
import Panel from "../common/layout/Panel.vue"
import FormField from "../common/forms/FormField.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SettingsActions from "./SettingsActions.vue"
import StoredKeyField from "./StoredKeyField.vue"

// Settings · Weather (Connectors): the one place and the one forecast service the whole app reads weather for (ADR-0092). The service and place live in the
// shared configuration (the registry), the key is a stored secret saved first by this section's Save, like Search. The list of services, each one's region
// and whether it needs a key come from the server. Test reads what is saved, fresh, and shows the next hours or why it cannot.
const props = defineProps<{ editConfig: GlobalConfig; configDirty?: boolean; saving?: boolean; configError?: string }>()
const emit = defineEmits<{
  (e: "update:editConfig", config: GlobalConfig): void
  (e: "updateConfig"): void
  (e: "discard"): void
  (e: "dirty-change", dirty: boolean): void
}>()

const key = ref<InstanceType<typeof StoredKeyField> | null>(null)
const keyDirty = ref(false)
const saveError = ref("")
const dirty = computed(() => !!props.configDirty || keyDirty.value)

const providers = computed<WeatherProviderInfo[]>(() => props.editConfig.weather_providers ?? [])
const weather = computed<WeatherConfig>(() => props.editConfig.weather ?? {})
const provider = computed<WeatherProviderInfo | undefined>(() => providers.value.find((p) => p.id === weather.value.provider))
const label = (p: WeatherProviderInfo): string => (p.region ? p.label + " · " + p.region : p.label)
function update(patch: Partial<WeatherConfig>) {
  emit("update:editConfig", { ...props.editConfig, weather: { ...weather.value, ...patch } })
}
function onProvider(id: string) {
  update({ provider: id || undefined })
  test.value = null
}

// Where the setup stands, from what is on the screen: nothing chosen, a key still to give, or ready.
const state = computed<keyof typeof WEATHER_STATE_LINES>(() => {
  if (!provider.value || !weather.value.place) return "not_set_up"
  if (provider.value.requires_key && !(key.value?.hasKey || key.value?.dirty)) return "no_key"
  return "ready"
})

// Finding a place: what is typed goes to the place search; a pick is the only way a place is set, so no coordinate is ever typed.
const query = ref("")
const results = ref<WeatherPlace[] | null>(null)
const searching = ref(false)
const searchError = ref("")
const changing = ref(false)
async function search() {
  const text = query.value.trim()
  if (!text) return
  searching.value = true
  searchError.value = ""
  try {
    results.value = await AdminApiService.weatherSearch(text)
  } catch (err) {
    results.value = null
    searchError.value = errorMessage(err, "The place search could not be reached.")
  } finally {
    searching.value = false
  }
}
function pick(p: WeatherPlace) {
  update({ place: p })
  results.value = null
  query.value = ""
  changing.value = false
  test.value = null
}
function cancelChange() {
  changing.value = false
  results.value = null
}

const test = ref<WeatherTestResult | null>(null)
const testing = ref(false)
const testError = ref("")
async function runTest() {
  testing.value = true
  testError.value = ""
  try {
    test.value = await AdminApiService.weatherTest()
  } catch (err) {
    test.value = null
    testError.value = errorMessage(err, WEATHER_TEST_FAILED)
  } finally {
    testing.value = false
  }
}
function hourOf(iso: string, zone: string): string {
  try {
    return new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", timeZone: zone }).format(new Date(iso))
  } catch {
    return iso.slice(11, 16)
  }
}
const num = (v: number | undefined, unit: string): string => (v === undefined ? "–" : Math.round(v) + unit)

async function save() {
  saveError.value = ""
  if (!key.value || (await key.value.saveDirty())) emit("updateConfig")
}
function discard() {
  saveError.value = ""
  key.value?.discard()
  cancelChange()
  emit("discard")
}
function onKeyDirty(d: boolean) {
  keyDirty.value = d
  emit("dirty-change", d)
}
</script>

<template>
  <div class="flex flex-col gap-4" data-test="weather-settings">
    <Panel :title="WEATHER_TITLE" :info="WEATHER_INFO">
      <LoadingState v-if="!providers.length" label="Loading weather settings" :rows="3" />
      <div v-else class="flex flex-col gap-4">
        <p class="m-0 text-[length:var(--text-small)]" :class="state === 'ready' ? 'text-secondary' : 'text-state-running'" data-test="weather-state">{{ WEATHER_STATE_LINES[state] }}</p>
        <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,260px),1fr))] gap-4">
          <FormField :label="WEATHER_SERVICE_LABEL">
            <template #default="{ id }">
              <select :id="id" :value="weather.provider ?? ''" class="form-control" data-test="weather-service" @change="onProvider(($event.target as HTMLSelectElement).value)">
                <option value="">{{ WEATHER_NO_SERVICE }}</option>
                <option v-for="p in providers" :key="p.id" :value="p.id">{{ label(p) }}</option>
              </select>
            </template>
          </FormField>
          <StoredKeyField
            v-if="provider?.requires_key"
            ref="key"
            category="weather"
            :name="provider.id"
            :label="WEATHER_KEY_LABEL"
            :hint="(provider.key_help ? weatherKeyHelp(provider.key_help) + ' ' : '') + WEATHER_KEY_HINT"
            :remove-title="weatherRemoveKeyTitle(provider.label)"
            :remove-message="WEATHER_REMOVE_KEY_MESSAGE"
            @dirty-change="onKeyDirty"
            @removed="emit('updateConfig')"
          />
        </div>

        <FormField :label="WEATHER_PLACE_LABEL">
          <template #default>
            <div class="flex min-w-0 flex-col gap-2">
              <div v-if="weather.place && !changing" class="flex flex-wrap items-center gap-2">
                <span class="min-w-0 break-words text-primary" data-test="weather-place">{{ weather.place.name }}</span>
                <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="weather-change" @click="changing = true">{{ WEATHER_PLACE_CHANGE }}</BaseButton>
              </div>
              <template v-else>
                <p v-if="!weather.place" class="m-0 text-[length:var(--text-small)] text-muted">{{ WEATHER_PLACE_NONE }}</p>
                <form class="flex min-w-0 flex-wrap items-center gap-2" role="search" @submit.prevent="search">
                  <input v-model="query" type="search" :aria-label="WEATHER_PLACE_SEARCH_LABEL" :placeholder="WEATHER_PLACE_SEARCH_LABEL" autocomplete="off" class="form-control min-w-0 flex-1" data-test="weather-query" />
                  <BaseButton type="submit" variant="secondary" size="sm" class-name="max-sm:!h-11" :disabled="searching || !query.trim()" data-test="weather-search">{{ WEATHER_PLACE_SEARCH_BUTTON }}</BaseButton>
                  <BaseButton v-if="weather.place" variant="ghost" size="sm" class-name="max-sm:!h-11" @click="cancelChange">Cancel</BaseButton>
                </form>
                <p class="m-0 text-[length:var(--text-small)] text-muted" data-test="weather-privacy">{{ WEATHER_PRIVACY }}</p>
                <p v-if="searchError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ searchError }}</p>
                <p v-else-if="results && !results.length" class="m-0 text-[length:var(--text-small)] text-muted" data-test="weather-no-match">{{ WEATHER_PLACE_NO_MATCH }}</p>
                <ul v-if="results?.length" class="m-0 flex list-none flex-col divide-y divide-hairline/60 p-0" data-test="weather-results">
                  <li v-for="p in results" :key="p.name + p.latitude + p.longitude">
                    <button type="button" class="flex min-h-9 w-full items-center text-left text-primary hover:bg-surface-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring max-sm:min-h-11" @click="pick(p)">{{ p.name }}</button>
                  </li>
                </ul>
              </template>
            </div>
          </template>
        </FormField>

        <div class="flex min-w-0 flex-col gap-2 border-t border-hairline pt-3">
          <div class="flex flex-wrap items-center gap-3">
            <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" :disabled="testing || dirty" data-test="weather-test" @click="runTest">{{ WEATHER_TEST_BUTTON }}</BaseButton>
            <span v-if="dirty" class="text-[length:var(--text-small)] text-muted">{{ WEATHER_TEST_SAVE_FIRST }}</span>
            <span v-else-if="testing" role="status" class="text-[length:var(--text-small)] text-muted">{{ WEATHER_TEST_RUNNING }}</span>
          </div>
          <p v-if="testError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ testError }}</p>
          <div v-if="test && !test.ok" role="alert" class="flex flex-col gap-0.5 text-[length:var(--text-small)]" data-test="weather-problem">
            <span class="text-state-error">{{ test.problem }}</span>
            <span class="text-secondary">{{ WEATHER_PROBLEM_FIX[test.state] }}</span>
          </div>
          <div v-if="test?.ok" class="flex min-w-0 flex-col gap-1" data-test="weather-result">
            <span class="text-[length:var(--text-small)] text-secondary">{{ weatherTestWhere(test.place, test.hours.length) }}</span>
            <span v-if="test.stale" class="text-[length:var(--text-small)] text-state-running">{{ WEATHER_TEST_OLD }}</span>
            <ul class="m-0 flex list-none flex-col divide-y divide-hairline/60 p-0">
              <li v-for="h in test.hours" :key="h.time" class="grid min-h-8 grid-cols-[3.5rem_1fr_auto] items-baseline gap-x-4 py-1 text-[length:var(--text-small)] sm:grid-cols-[3.5rem_1fr_3rem_6rem_6rem]">
                <span class="font-mono tabular-nums text-secondary">{{ hourOf(h.time, test.timezone) }}</span>
                <span class="min-w-0 text-primary">{{ weatherConditionWord(h.condition) }}</span>
                <span class="text-right font-mono tabular-nums">{{ num(h.temperature, "°") }}</span>
                <span class="col-span-2 col-start-2 flex gap-4 text-muted sm:contents">
                  <span class="font-mono tabular-nums sm:text-right">{{ num(h.precipitation_probability, "% rain") }}</span>
                  <span class="font-mono tabular-nums sm:text-right">{{ num(h.wind, " km/h") }}</span>
                </span>
              </li>
            </ul>
            <span class="text-[length:var(--text-small)] text-muted">{{ test.attribution }}</span>
          </div>
        </div>
      </div>
    </Panel>

    <SettingsActions :dirty="dirty" :saving="saving" :error="saveError || configError" :save-label="WEATHER_SAVE_LABEL" @save="save" @discard="discard" />
  </div>
</template>
