<script setup lang="ts">
import { computed, inject } from "vue"
import { RouterLink } from "vue-router"
import StatusTag from "../../common/display/StatusTag.vue"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useNetworkSnapshot } from "../../../composables/netaudit/useNetworkSnapshot"
import { DEVICE_DIRECTORY_INJECTION } from "../../../composables/netaudit/useDeviceNames"
import { OVERVIEW_PROBLEMS_INJECTION } from "../../../composables/netaudit/useOverviewProblems"
import { deviceLabel, severityState } from "../../../utils/netaudit/friendly"
import { needsYou } from "../../../utils/netaudit/report"
import { NEXT_EXPLOITED, NEXT_MORE_DEVICES, NEXT_NONE_OPEN, NEXT_NONE_URGENT, NEXT_PENDING, NEXT_SERIOUS } from "../../../constants/netaudit"
import { toFinding, toNetworkCard } from "../../../router/routes"
import type { NetworkStep, ScanFinding } from "../../../types/netaudit"

// Network overview · what to do first: the few kinds of problem the server puts at the top. Each says what is wrong, on which devices (each one a
// link that opens that very problem) and what to do. Small shows only the first. It never says "no open problems" for a network no audit has looked at.
const DEVICES_SHOWN = 4
const size = useCardSize()
const { overview } = useNetworkSnapshot()
const problems = inject(OVERVIEW_PROBLEMS_INJECTION, null)
const directory = inject(DEVICE_DIRECTORY_INJECTION, null)

// The places of a step, one per device. Until the report has been read, the one place the server names stands for them.
function placesOf(s: NetworkStep): { key: string; label: string }[] {
  const found = (problems?.value ?? []).filter((f: ScanFinding) => f.check === s.check && needsYou(f)).map((f) => ({ key: f.key, device: f.device }))
  const all = found.length ? found : [{ key: s.key, device: s.key.split("|")[0]! }]
  const byDevice = new Map<string, { key: string; label: string }>()
  for (const p of all) {
    const ref = directory?.refOf(p.device)
    const id = ref?.id ?? p.device
    if (!byDevice.has(id)) byDevice.set(id, { key: p.key, label: ref?.label ?? deviceLabel(p.device) })
  }
  return [...byDevice.values()]
}
const steps = computed(() => (overview.value?.next ?? []).slice(0, size.value === "xs" ? 1 : undefined).map((s) => {
  const places = placesOf(s)
  return { ...s, shown: places.slice(0, DEVICES_SHOWN), more: Math.max(0, places.length - DEVICES_SHOWN) }
}))
const none = computed(() => {
  const f = overview.value?.findings
  if (!f?.scanned) return NEXT_PENDING
  if (f.serious > 0) return NEXT_SERIOUS
  return f.open > 0 ? NEXT_NONE_URGENT : NEXT_NONE_OPEN
})
</script>

<template>
  <div v-if="overview" data-test="network-overview-next">
    <p v-if="!steps.length" class="m-0 text-muted" data-test="next-none">{{ none }}</p>
    <ol v-else class="m-0 list-none border-t border-hairline p-0" aria-label="What to do first">
      <li v-for="s in steps" :key="s.key" class="grid gap-x-4 gap-y-0.5 border-b border-hairline/60 py-2 sm:grid-cols-[5.5rem_minmax(0,1fr)_minmax(0,1fr)] sm:items-baseline" data-test="next-step">
        <span><StatusTag :state="severityState(s.severity)" :label="s.severity" /></span>
        <div class="min-w-0">
          <p class="m-0 break-words font-semibold text-primary">{{ s.title }}</p>
          <p v-if="s.fix" class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ s.fix }}</p>
          <p v-if="s.exploited" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="next-exploited">{{ NEXT_EXPLOITED }}</p>
        </div>
        <p class="m-0 flex min-w-0 flex-wrap items-baseline gap-x-4" data-test="next-devices">
          <RouterLink v-for="p in s.shown" :key="p.key" :to="toFinding(p.key)" :aria-label="`${s.title}: ${p.label}`" class="inline-flex min-h-11 min-w-0 items-center break-words text-accent-info-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-8" data-test="next-device">{{ p.label }}</RouterLink>
          <RouterLink v-if="s.more" :to="toNetworkCard('network-findings')" class="inline-flex min-h-11 items-center text-[length:var(--text-small)] text-muted underline decoration-hairline underline-offset-4 hover:text-accent-info-text focus-visible:outline-none focus-visible:ring-2 sm:min-h-8" data-test="next-more">{{ NEXT_MORE_DEVICES(s.more) }}</RouterLink>
        </p>
      </li>
    </ol>
  </div>
</template>
