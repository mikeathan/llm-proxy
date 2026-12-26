<script setup lang="ts">
import { computed, inject, nextTick, onMounted, onScopeDispose, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import DeviceRow from "./DeviceRow.vue"
import { useConfirm } from "../../composables/ui/useConfirm"
import { DEVICE_PROBLEMS_INJECTION } from "../../composables/netaudit/useDeviceProblems"
import { useTrafficAddresses } from "../../composables/netaudit/useTrafficAddresses"
import { useHostLink } from "../../composables/netaudit/useHostLink"
import { useDevices } from "../../composables/netaudit/useDevices"
import { useNetauditViewMode } from "../../composables/netaudit/useNetauditViewMode"
import {
  DEVICE_FILTER_LABEL,
  DEVICE_NOT_KNOWN,
  DEVICE_FILTER_LABELS,
  DEVICE_FILTERS,
  DEVICE_GROUP_TITLES,
  DEVICE_SEARCH_LABEL,
  DEVICE_SEARCH_PLACEHOLDER,
  DEVICES_BASELINE_NOTE,
  DEVICES_CHECK_OFF,
  DEVICES_EMPTY,
  DEVICES_NO_MATCH,
  FORGET_CONFIRM,
  GATEWAY_CHANGED_BODY,
  GATEWAY_CHANGED_TITLE,
  UNNAMED_HINT,
  deviceCount,
} from "../../constants/netaudit"
import { deviceSummary, filterCounts, groupDevices, nameableDevices, presenceLine, udpCoverageLine } from "../../utils/netaudit/devices"
import { scrollToLinked } from "../../utils/scrollToLinked"
import type { DeviceFilter, DeviceStatus, NetworkDevice } from "../../types/netaudit"

// Network · Devices: who has been seen on the network. A search box and filter chips narrow the list (a chip with nothing behind it is
// not drawn); the devices fall into New, Online, Offline and Not seen for a month, each folded to one line. A device is one row that opens in place. Naming a device
// approves it. A new device is never hidden: it is in the first group, open, and All shows it. The switches that control the
// check are on the Settings tab. Simple shows names and one decision per device; Advanced adds hardware and IPv6 addresses
// and the open-port list.
const { inventory, presence, loadError, actionError, busy, load, name, approve, markImportant, skipSSHCheck, forget, dismissSuggestion, confirmGateway } = useDevices()
const { confirm } = useConfirm()
const { advanced } = useNetauditViewMode()

const filter = ref<DeviceFilter>("all")
const query = ref("")
const devices = computed(() => inventory.value?.devices ?? [])
const udpCoverage = computed(() => udpCoverageLine(devices.value))
const problems = inject(DEVICE_PROBLEMS_INJECTION, null)
const hasProblem = (device: NetworkDevice) => Boolean(device.ip && problems?.of(device.ip))
const counts = computed(() => filterCounts(devices.value, Date.now(), hasProblem))
const filterOptions = computed(() => DEVICE_FILTERS.filter((value) => value === "all" || value === filter.value || counts.value[value] > 0).map((value) => ({ value, label: `${DEVICE_FILTER_LABELS[value]} (${counts.value[value]})` })))
const groups = computed(() => groupDevices(devices.value, filter.value, query.value, Date.now(), hasProblem))
const narrowed = computed(() => filter.value !== "all" || query.value.trim() !== "")
const showUnnamedHint = computed(() => filter.value === "unnamed" && nameableDevices(devices.value).length > 0)

// A group is open unless it is Offline or Not seen for a month, which are folded to a line; searching or filtering opens every group, because the person
// asked to see those devices. A fold the person made themselves wins.
const folded = ref<Partial<Record<DeviceStatus, boolean>>>({})
const isOpen = (status: DeviceStatus) => folded.value[status] ?? (narrowed.value || status === "attention" || status === "online")

// Rows open themselves for a device that needs a decision, once, when the list first arrives, so claiming it is one tap; a row
// the person opens or closes is theirs, and approving the last new device does not fold anything under them.
const expanded = ref<string[]>([])
let seeded = false
watch(inventory, (inv) => {
  if (seeded || !inv) return
  seeded = true
  expanded.value = inv.devices.filter((d) => d.new).map((d) => d.mac)
}, { immediate: true })
const toggleRow = (mac: string) => {
  expanded.value = expanded.value.includes(mac) ? expanded.value.filter((m) => m !== mac) : [...expanded.value, mac]
}

const traffic = useTrafficAddresses(devices)
onMounted(() => void traffic.load())

// A link from another page names a device: whatever hides its row (a filter, a search, a folded group) is cleared, the row opens and is scrolled to.
const root = ref<HTMLElement | null>(null)
const linked = useHostLink()
const linkMissing = ref(false)
let letGo = () => {}
onScopeDispose(() => letGo())
watch([linked, () => !!inventory.value], async ([host, ready]) => {
  linkMissing.value = false
  if (!host || !ready) return
  const device = devices.value.find((d) => d.ip === host || d.mac.toLowerCase() === host.toLowerCase())
  if (!device) {
    linkMissing.value = true
    return
  }
  filter.value = "all"
  query.value = ""
  const group = groups.value.find((g) => g.devices.includes(device))
  if (group) folded.value = { ...folded.value, [group.status]: true }
  if (!expanded.value.includes(device.mac)) toggleRow(device.mac)
  await nextTick()
  letGo()
  const row = root.value?.querySelector<HTMLElement>(`[data-test="device-${CSS.escape(device.mac)}"]`)
  if (row) letGo = scrollToLinked(row)
}, { immediate: true, flush: "post" })

const editing = ref<string | null>(null)
const draft = ref("")

function startNaming(device: NetworkDevice) {
  editing.value = device.mac
  draft.value = device.name ?? device.suggested_name ?? ""
  if (!expanded.value.includes(device.mac)) toggleRow(device.mac)
}

async function saveName(device: NetworkDevice) {
  if (await name(device.mac, draft.value)) editing.value = null
}

async function remove(device: NetworkDevice) {
  const ok = await confirm({ ...FORGET_CONFIRM, type: "warning" })
  if (ok) await forget(device.mac)
}

onMounted(load)
</script>

<template>
  <div ref="root">
    <div class="flex flex-col gap-3" data-test="devices">
      <p v-if="linkMissing" role="status" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="device-link-missing">{{ DEVICE_NOT_KNOWN }}</p>
      <ErrorState v-if="loadError && !inventory && !presence" title="The devices could not be read" :cause="loadError" next="Check that the server is running, then retry.">
        <template #action><BaseButton variant="secondary" icon="refresh" @click="load">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="!inventory && !presence" label="Reading the devices" />

      <template v-else>
        <div class="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
          <p v-if="inventory && devices.length" class="m-0 font-semibold text-primary" data-test="devices-summary">{{ deviceSummary(devices) }}</p>
          <p v-if="presence" :class="['m-0 text-[length:var(--text-small)]', presence.problem && presence.enabled ? 'text-state-error' : 'text-muted']" data-test="presence-line">{{ !presence.enabled && devices.length ? DEVICES_CHECK_OFF : presenceLine(presence) }}</p>
          <p v-if="advanced && udpCoverage" class="m-0 text-[length:var(--text-small)] text-muted" data-test="udp-coverage">{{ udpCoverage }}</p>
        </div>

        <Callout v-if="inventory?.gateway.changed" tone="error" :title="GATEWAY_CHANGED_TITLE" data-test="gateway-changed">
          {{ GATEWAY_CHANGED_BODY }}
          <template #actions>
            <BaseButton variant="secondary" :disabled="busy" @click="confirmGateway">I know why: confirm</BaseButton>
          </template>
        </Callout>

        <p v-if="inventory && !inventory.baselined" class="m-0 text-[length:var(--text-small)] text-muted">{{ DEVICES_BASELINE_NOTE }}</p>

        <template v-if="inventory && devices.length">
          <div class="flex flex-col gap-2">
            <SearchInput v-model="query" :label="DEVICE_SEARCH_LABEL" :placeholder="DEVICE_SEARCH_PLACEHOLDER" data-test="devices-search" />
            <SegmentedControl v-model="filter" :options="filterOptions" :label="DEVICE_FILTER_LABEL" variant="pills" />
          </div>
          <p v-if="showUnnamedHint" class="m-0 text-[length:var(--text-small)] text-muted" data-test="unnamed-hint">{{ UNNAMED_HINT }}</p>

          <p v-if="!groups.length" class="m-0 text-secondary" data-test="devices-no-match">{{ DEVICES_NO_MATCH }}</p>
          <div v-else class="flex flex-col gap-2" data-test="devices-list">
            <Disclosure
              v-for="group in groups"
              :key="group.status"
              :title="DEVICE_GROUP_TITLES[group.status]"
              :summary="deviceCount(group.devices.length)"
              :open="isOpen(group.status)"
              :data-test="`group-${group.status}`"
              @update:open="folded[group.status] = $event"
            >
              <ul class="m-0 flex list-none flex-col p-0" :aria-label="DEVICE_GROUP_TITLES[group.status]">
                <DeviceRow
                  v-for="device in group.devices"
                  :key="device.mac"
                  :device="device"
                  :expanded="expanded.includes(device.mac)"
                  :editing="editing === device.mac"
                  :draft="draft"
                  :busy="busy"
                  :advanced="advanced"
                  :has-traffic="!!device.ip && traffic.addresses.value.has(device.ip)"
                  :air-state="inventory?.air?.state"
                  :air-last-cycle="inventory?.air?.last_cycle"
                  @toggle="toggleRow(device.mac)"
                  @approve="approve(device.mac)"
                  @start-naming="startNaming(device)"
                  @save-name="saveName(device)"
                  @cancel-naming="editing = null"
                  @remove="remove(device)"
                  @toggle-important="markImportant(device.mac, !device.important)"
                  @toggle-ssh-skip="skipSSHCheck(device.mac, !device.skip_ssh_check)"
                  @accept-suggestion="name(device.mac, device.suggested_name ?? '')"
                  @dismiss-suggestion="dismissSuggestion(device.mac)"
                  @probed="load"
                  @update:draft="draft = $event"
                />
              </ul>
            </Disclosure>
          </div>
        </template>
        <p v-else-if="inventory" class="m-0 text-secondary" data-test="devices-empty">{{ DEVICES_EMPTY }}</p>

        <p v-if="actionError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ actionError }}</p>
        <p v-else-if="loadError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ loadError }}</p>
      </template>
    </div>
  </div>
</template>
