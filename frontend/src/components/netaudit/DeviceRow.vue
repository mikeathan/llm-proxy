<script setup lang="ts">
import { computed, inject, useId } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import StatusTag from "../common/display/StatusTag.vue"
import FactList from "../common/display/FactList.vue"
import FactRow from "../common/display/FactRow.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import Icon from "../icons/Icon.vue"
import DeviceProbe from "./DeviceProbe.vue"
import DeviceSshStatus from "./DeviceSshStatus.vue"
import { sshLines } from "../../utils/netaudit/sshLogin"
import { RouterLink } from "vue-router"
import { DEVICE_PROBLEMS_INJECTION } from "../../composables/netaudit/useDeviceProblems"
import { toDeviceFindings, toDeviceTraffic, toFinding, toNewSourceAt, toRadioDevice } from "../../router/routes"
import { webPortsOf } from "../../domain/foundServices"
import { DEVICE_USE_AS_SOURCE, deviceUseAsSourceLabel } from "../../constants/panels"
import { severityState } from "../../utils/netaudit/friendly"
import { DEVICE_AIR_PAGE_LABEL, DEVICE_PROBLEMS_LINK, DEVICE_PROBLEMS_LINK_LABEL, DEVICE_TRAFFIC_LINK, DEVICE_DNS_NOTE, DEVICE_FACTS, DEVICE_IMPORTANT_NOTE, DEVICE_INCLUDE_SSH, DEVICE_MARK_IMPORTANT, DEVICE_SKIP_SSH, DEVICE_MORE_LABEL, DEVICE_NAME_MAX, DEVICE_NOT_SCANNED, DEVICE_REMOVE, DEVICE_UNMARK_IMPORTANT, SUGGESTION_ACCEPT, SUGGESTION_APPROVED, SUGGESTION_DISMISS, SUGGESTION_NEW_DEVICE } from "../../constants/netaudit"
import { RADIO_KIND_ICON, RADIO_KIND_WORDS } from "../../constants/radioIdentity"
import { isRecorded } from "../../utils/format/time"
import { deviceLabel, deviceLine, deviceSeen, isOnline, portsLine, portsSummary } from "../../utils/netaudit/devices"
import { formatRelativeTime } from "../../utils/format/time"
import { airWords } from "../../utils/netaudit/air"
import type { AirState, NetworkDevice } from "../../types/netaudit"
import type { OverflowMenuItem } from "../../types/ui"

// One device in the list: a picture of what it probably is, its name, its maker and address under it, and whether it is online. Everything
// else is folded: what can be done about it first (claim it, name it; the rare actions are behind More), then the facts, then the scans a
// person can run. A row with problems says how many; opened, it names each one and links to it, and to the device's traffic. Advanced adds the hardware address, every IPv6 address and the list of open ports. Naming state is held by the list, so
// a saved name closes the form only once the server has accepted it.
const props = defineProps<{
  device: NetworkDevice
  expanded: boolean
  editing: boolean
  draft: string
  busy: boolean
  advanced: boolean
  /** Whether the Traffic card has a page for it; without one there is no link to it. */
  hasTraffic?: boolean
  /** Whether Radio can say anything now (the list's air state); the device's own facts are on device.air. */
  airState?: AirState
  /** When Radio's latest listening cycle ended (the list's air), so a device heard in it says so instead of a time. */
  airLastCycle?: string
}>()
const emit = defineEmits<{
  (e: "toggle"): void
  (e: "approve"): void
  (e: "start-naming"): void
  (e: "save-name"): void
  (e: "cancel-naming"): void
  (e: "remove"): void
  (e: "toggle-important"): void
  (e: "toggle-ssh-skip"): void
  (e: "accept-suggestion"): void
  (e: "dismiss-suggestion"): void
  (e: "probed"): void
  (e: "update:draft", value: string): void
}>()

const bodyId = useId()
// The open problems the latest audit found on this device, when the card knows them.
const problems = inject(DEVICE_PROBLEMS_INJECTION, null)
const own = computed(() => (props.device.ip ? (problems?.of(props.device.ip) ?? null) : null))
const online = computed(() => isOnline(props.device))
const presence = computed(() => (online.value ? "Online" : deviceSeen(props.device)))
const kind = computed(() => props.device.kind ?? "unknown")
const ports = computed(() => (props.advanced ? portsLine(props.device) : portsSummary(props.device)))
const portsRecorded = computed(() => isRecorded(props.device.ports_scanned_at))
// What Radio heard of it, as a phrase that follows "First seen" (ADR-0061): no new line, and nothing while Radio is off or not listening.
// Its "heard" part links to the device's Radio page when the core gave the page's id.
const air = computed(() => airWords(props.device.air, props.airState, props.advanced, props.airLastCycle))
const airPage = computed(() => (air.value && /^[0-9a-f]{8}$/.test(props.device.air?.page ?? "") ? props.device.air!.page! : ""))
// Its web ports, each a way to start an HTTP source on it (plan http-sources-from-the-network): at most three, the usual ones first.
const webPorts = computed(() => webPortsOf(props.device).slice(0, 3))
const ipv6 = computed(() => (props.advanced ? (props.device.ipv6 ?? []).join(", ") : ""))

const menu = computed<OverflowMenuItem[]>(() => [
  { id: "important", label: props.device.important ? DEVICE_UNMARK_IMPORTANT : DEVICE_MARK_IMPORTANT, disabled: props.busy, dataTest: "device-important-toggle" },
  ...(sshLines(props.device, own.value?.items).length || props.device.skip_ssh_check ? [{ id: "ssh", label: props.device.skip_ssh_check ? DEVICE_INCLUDE_SSH : DEVICE_SKIP_SSH, disabled: props.busy, dataTest: "device-ssh-skip" }] : []),
  { id: "remove", label: DEVICE_REMOVE, disabled: props.busy, danger: true, separated: true, dataTest: "device-remove" },
])
function pick(id: string) {
  if (id === "remove") emit("remove")
  else if (id === "ssh") emit("toggle-ssh-skip")
  else emit("toggle-important")
}
</script>

<template>
  <li class="scroll-mt-16 border-b border-hairline last:border-b-0" :data-test="`device-${device.mac}`">
    <button
      type="button"
      :aria-expanded="expanded"
      :aria-controls="expanded ? bodyId : undefined"
      class="flex min-h-11 w-full min-w-0 items-center gap-3 rounded-[var(--radius-md)] px-2 py-1.5 text-left hover:bg-surface-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus-ring"
      data-test="device-toggle"
      @click="emit('toggle')"
    >
      <Icon :name="RADIO_KIND_ICON[kind]" size="md" :class-name="['flex-none', online ? 'text-secondary' : 'text-faint'].join(' ')" />
      <!-- On a phone the problem tag goes under the name, which keeps the width. -->
      <span class="flex min-w-0 flex-1 flex-col items-start gap-x-3 gap-y-1 sm:flex-row sm:items-center">
      <span class="flex min-w-0 flex-1 flex-col gap-0.5">
        <span class="flex min-w-0 flex-wrap items-center gap-2">
          <span class="min-w-0 break-words text-primary">{{ deviceLabel(device) }}</span>
          <StatusTag v-if="device.new" state="running" label="New" />
        </span>
        <span class="min-w-0 break-words text-[length:var(--text-small)] text-muted" data-test="device-line">{{ deviceLine(device) }}<span v-if="!online" class="sm:hidden" aria-hidden="true"> · {{ presence }}</span></span>
      </span>
      <StatusTag v-if="own" class="flex-none" :state="severityState(own.severity)" :label="DEVICE_PROBLEMS_LINK(own.count)" data-test="device-problem-count" />
      </span>
      <span class="flex flex-none items-center gap-1.5 text-[length:var(--text-small)] text-muted sm:w-28" data-test="device-status">
        <span aria-hidden="true" :class="['h-1.5 w-1.5 flex-none', online ? 'bg-state-success' : 'bg-transparent shadow-[inset_0_0_0_1px_currentColor]']"></span>
        <span class="max-sm:sr-only">{{ presence }}</span>
      </span>
      <Icon name="chevron-right" size="xs" :class-name="['flex-none text-muted transition-transform duration-fast', expanded ? 'rotate-90' : ''].join(' ')" />
    </button>

    <div v-if="expanded" :id="bodyId" class="flex flex-col gap-3 pb-4 pl-10 pr-2 pt-1 max-sm:pl-2">
      <ul v-if="own?.items?.length" class="m-0 flex list-none flex-col p-0" data-test="device-problems">
        <li v-for="f in own.items" :key="f.key" class="flex items-center gap-2">
          <StatusTag :state="severityState(f.severity)" :label="f.severity" />
          <RouterLink :to="toFinding(f.key)" class="inline-flex min-h-11 min-w-0 items-center break-words text-primary underline decoration-hairline underline-offset-4 hover:text-accent-info-text focus-visible:outline-none focus-visible:ring-2 sm:min-h-8" data-test="device-problem">{{ f.check_title || f.evidence }}<template v-if="f.port"> · {{ f.port }}</template></RouterLink>
        </li>
      </ul>
      <p v-if="device.ip && (own || hasTraffic)" class="m-0 flex flex-wrap gap-x-4 text-[length:var(--text-small)]" data-test="device-links">
        <RouterLink v-if="own" :to="toDeviceFindings(device.ip)" :aria-label="DEVICE_PROBLEMS_LINK_LABEL(deviceLabel(device), own.count)" class="inline-flex min-h-11 items-center text-accent-info-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-7" data-test="device-findings-link">Findings</RouterLink>
        <RouterLink v-if="hasTraffic" :to="toDeviceTraffic(device.ip)" :aria-label="`${DEVICE_TRAFFIC_LINK}: ${deviceLabel(device)}`" class="inline-flex min-h-11 items-center text-accent-info-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-7" data-test="device-traffic-link">{{ DEVICE_TRAFFIC_LINK }}</RouterLink>
      </p>
      <DeviceSshStatus :device="device" :problems="own?.items" />
      <p v-if="device.suggested_name && !device.name" class="m-0 flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-secondary" data-test="suggestion">
        <span class="min-w-0 break-words">{{ device.approved ? SUGGESTION_APPROVED(device.suggested_name) : SUGGESTION_NEW_DEVICE(device.suggested_name) }}</span>
        <BaseButton v-if="device.approved" variant="secondary" size="sm" :disabled="busy" @click="emit('accept-suggestion')">{{ SUGGESTION_ACCEPT }}</BaseButton>
        <BaseButton variant="ghost" size="sm" :disabled="busy" @click="emit('dismiss-suggestion')">{{ SUGGESTION_DISMISS }}</BaseButton>
      </p>

      <form v-if="editing" class="flex flex-wrap items-center gap-2" @submit.prevent="emit('save-name')">
        <input
          :value="draft"
          type="text"
          :maxlength="DEVICE_NAME_MAX"
          autocomplete="off"
          aria-label="Device name"
          class="h-8 min-w-0 flex-1 rounded-[var(--radius-md)] border border-control bg-canvas px-2 text-[length:var(--text-small)] text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:h-11"
          @input="emit('update:draft', ($event.target as HTMLInputElement).value)"
        />
        <BaseButton type="submit" size="sm" :loading="busy">Save</BaseButton>
        <BaseButton variant="ghost" size="sm" @click="emit('cancel-naming')">Cancel</BaseButton>
      </form>
      <div v-else class="flex flex-wrap items-center gap-2">
        <BaseButton v-if="!device.approved" size="sm" :disabled="busy" @click="emit('approve')">It's mine</BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="busy" @click="emit('start-naming')">{{ device.name ? "Rename" : "Name it" }}</BaseButton>
        <OverflowMenu :label="DEVICE_MORE_LABEL(deviceLabel(device))" :items="menu" align="left" data-test="device-more" @select="pick" />
        <span v-if="device.important" class="text-[length:var(--text-small)] text-secondary" data-test="device-important">{{ DEVICE_IMPORTANT_NOTE }}</span>
      </div>

      <FactList>
        <FactRow v-if="device.kind" :label="DEVICE_FACTS.kind"><span data-test="device-kind">{{ RADIO_KIND_WORDS[device.kind] }}</span></FactRow>
        <FactRow v-if="device.vendor && !device.randomized" :label="DEVICE_FACTS.maker"><span data-test="device-maker">{{ device.vendor }}</span></FactRow>
        <FactRow :label="DEVICE_FACTS.seen">
          {{ formatRelativeTime(device.first_seen) }}<span v-if="air" data-test="device-air"> · <RouterLink v-if="airPage" :to="toRadioDevice(airPage)" :aria-label="DEVICE_AIR_PAGE_LABEL(deviceLabel(device))" class="text-secondary underline decoration-dotted underline-offset-2 hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring" data-test="device-air-link">{{ air.heard }}</RouterLink><template v-else>{{ air.heard }}</template><template v-if="air.rest">, {{ air.rest }}</template></span>
        </FactRow>
        <FactRow v-if="device.ip" :label="DEVICE_FACTS.ports"><span data-test="device-ports">{{ ports || DEVICE_NOT_SCANNED }}</span></FactRow>
        <FactRow v-if="advanced" :label="DEVICE_FACTS.hardware"><span class="font-mono">{{ device.mac }}</span></FactRow>
        <FactRow v-if="ipv6" :label="DEVICE_FACTS.ipv6"><span class="break-all font-mono" data-test="device-ipv6">{{ ipv6 }}</span></FactRow>
        <FactRow v-if="device.dns_silent" :label="DEVICE_FACTS.dns"><span data-test="device-dns-note">{{ DEVICE_DNS_NOTE }}</span></FactRow>
      </FactList>

      <p v-if="webPorts.length" class="m-0 flex flex-wrap items-center gap-x-2 gap-y-1 text-[length:var(--text-small)]" data-test="device-web-ports">
        <span class="text-muted">{{ DEVICE_USE_AS_SOURCE }}:</span>
        <RouterLink
          v-for="w in webPorts" :key="w.port" :to="toNewSourceAt(w.base)" :aria-label="deviceUseAsSourceLabel(w.port)"
          class="flex min-h-11 items-center gap-1 rounded-[var(--radius-sm)] border border-hairline px-2 text-accent-info-text transition-colors duration-fast hover:border-accent-brand hover:bg-surface-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring sm:min-h-7" data-test="device-use-as-source"
        ><span class="font-mono">:{{ w.port }}</span><span v-if="w.kind" class="text-muted">{{ w.kind }}</span><span aria-hidden="true">→</span></RouterLink>
      </p>
      <DeviceProbe
        v-if="device.ip"
        :ip="device.ip"
        :mac="device.mac"
        :udp-ports="device.udp_ports"
        :udp-at="device.udp_scanned_at"
        :os-guesses="device.os_guesses"
        :os-at="device.os_detected_at"
        :no-open-ports="portsRecorded && !device.open_ports?.length"
        @probed="emit('probed')"
      />
    </div>
  </li>
</template>
