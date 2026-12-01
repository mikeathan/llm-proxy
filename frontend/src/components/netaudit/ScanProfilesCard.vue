<script setup lang="ts">
import { onMounted } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import { useScanProfiles } from "../../composables/netaudit/useScanProfiles"
import { useNetauditViewMode } from "../../composables/netaudit/useNetauditViewMode"
import { SCAN_PROFILES_HINT, SCAN_PROFILES_TITLE } from "../../constants/netaudit"

// Network · Settings · Scanning: which scan types a chat or an automation may ask for. Turning one off is at once and needs nothing; turning one on asks for
// the passphrase (the client asks and repeats the request). Simple is the name and what it is for; Advanced adds what each one sends.
const { profiles, error, busy, load, set } = useScanProfiles()
const { advanced } = useNetauditViewMode()
onMounted(load)
</script>

<template>
  <Panel :title="SCAN_PROFILES_TITLE">
    <div class="flex flex-col gap-3" data-test="scan-profiles">
      <ErrorState v-if="error && !profiles" title="The scan types could not be read" :cause="error" next="Check that the server is running, then retry.">
        <template #action><BaseButton variant="secondary" icon="refresh" class-name="max-sm:!h-11" @click="load">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="!profiles" label="Reading the scan types" />

      <template v-else>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ SCAN_PROFILES_HINT }}</p>
        <ul class="m-0 flex list-none flex-col gap-3 p-0">
          <li v-for="p in profiles" :key="p.profile" class="flex flex-col gap-1" :data-test="`profile-${p.profile}`">
            <BaseToggle class="max-sm:min-h-11" :model-value="p.on" :label="p.label" :disabled="busy" @update:model-value="set(p.profile, $event)" />
            <p class="m-0 text-[length:var(--text-small)] text-muted">{{ p.purpose }}</p>
            <p v-if="advanced" class="m-0 text-[length:var(--text-small)] text-muted">Sends: {{ p.sends }}</p>
          </li>
        </ul>
        <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="profiles-error">{{ error }}</p>
      </template>
    </div>
  </Panel>
</template>
