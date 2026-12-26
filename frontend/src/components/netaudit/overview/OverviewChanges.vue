<script setup lang="ts">
import { computed } from "vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import ErrorState from "../../common/feedback/ErrorState.vue"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useNetworkSnapshot } from "../../../composables/netaudit/useNetworkSnapshot"
import DeviceLink from "../DeviceLink.vue"
import { changeWords } from "../../../utils/netaudit/networkOverview"
import { formatRelativeTime } from "../../../utils/format/time"
import { NETWORK_RECENT_NONE } from "../../../constants/netaudit"

// Network overview · what changed: the latest changes on the network (a new device, a port that opened), newest first. Small shows the
// latest one; the others show the few latest, each device linked to its row, and the Activity tab has the rest.
const RECENT_SHOWN = 5
const size = useCardSize()
const { overview, error } = useNetworkSnapshot()
const shown = computed(() => overview.value?.recent.slice(0, size.value === "xs" ? 1 : RECENT_SHOWN) ?? [])
</script>

<template>
  <div data-test="network-overview-changes">
    <ErrorState v-if="error && !overview" title="The network could not be read" :cause="error" next="It is read again in a minute." />
    <LoadingState v-else-if="!overview" label="Reading the network" :rows="2" />
    <p v-else-if="!overview.recent.length" class="m-0 text-muted">{{ NETWORK_RECENT_NONE }}</p>
    <ul v-else class="m-0 list-none p-0" aria-label="Recent changes">
      <li v-for="c in shown" :key="`${c.kind}|${c.at}|${c.mac ?? c.ip}`" class="flex flex-wrap items-baseline justify-between gap-2 border-b border-hairline/60 py-2 last:border-b-0">
        <span class="min-w-0 break-words text-primary"><DeviceLink v-if="c.ip" :device="c.ip" /><template v-else>{{ c.name || c.mac }}</template> {{ changeWords(c) }}</span>
        <span class="text-[length:var(--text-small)] text-muted">{{ formatRelativeTime(c.at) }}</span>
      </li>
    </ul>
  </div>
</template>
