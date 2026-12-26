<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import DeviceLink from "./DeviceLink.vue"
import ProblemGroups from "./ProblemGroups.vue"
import { NEEDS_YOU_TITLE, NOTES_TITLE } from "../../constants/netaudit"
import { groupDeviceKinds, needsYou } from "../../utils/netaudit/report"
import type { DeviceProblems, ScanFinding } from "../../types/netaudit"

// The problems laid out by device, the way the page opens: one card per device, named and linked to its row, with one line per kind of problem that
// opens in place. The lines are the same ProblemGroups as the by-kind layout, so nothing can be done in one layout and not in the other. A device
// with only notes comes after those with something to look at. `fold` is the page's Collapse all; `open` is one device shown
// alone; its lines, and those of a report with only a problem or two, start open: a single problem is never behind a tap.
const props = defineProps<{ devices: readonly DeviceProblems[]; advanced: boolean; fold?: { all: boolean; n: number }; open?: boolean }>()
const emit = defineEmits<{
  (e: "accept", finding: ScanFinding): void
  (e: "accept-many", findings: ScanFinding[]): void
  (e: "mark", finding: ScanFinding): void
  (e: "unmark", finding: ScanFinding): void
  (e: "rescan", device: string): void
}>()

const ACCEPT_ALL = "This is fine for all"
// SHORT is the most lines of the whole report that start open.
const SHORT = 2
const short = computed(() => props.devices.reduce((n, d) => n + groupDeviceKinds(d.items).length, 0) <= SHORT)
const canAcceptAll = (d: DeviceProblems) => d.items.length > 1 && d.items.every((f) => !f.deep_at)
const sections = computed(() => [
  { id: "needs-you", title: NEEDS_YOU_TITLE, devices: props.devices.filter((d) => d.items.some(needsYou)) },
  { id: "notes", title: NOTES_TITLE, devices: props.devices.filter((d) => !d.items.some(needsYou)) },
].filter((s) => s.devices.length > 0))
</script>

<template>
  <div v-if="devices.length" class="flex flex-col gap-4" data-test="problems-by-device">
    <section v-for="s in sections" :key="s.id" :aria-label="s.title" class="flex flex-col gap-2" :data-test="s.id">
      <h3 class="m-0 font-mono text-[length:var(--text-micro)] font-normal uppercase tracking-[var(--tracking-micro)] text-muted">{{ s.title }}</h3>
      <article v-for="d in s.devices" :key="d.device" :data-device="d.device" data-test="device-card" class="min-w-0 rounded-[var(--radius-md)] border border-hairline bg-surface">
        <header class="flex min-h-11 flex-wrap items-center justify-between gap-x-3 px-3 max-sm:pt-2">
          <h4 class="m-0 min-w-0 text-[length:var(--text-body)] font-semibold text-primary" data-test="device-name"><DeviceLink :device="d.device" address /></h4>
          <BaseButton v-if="canAcceptAll(d)" variant="ghost" size="sm" class="max-sm:-ml-3" data-test="accept-all-device" @click="emit('accept-many', d.items)">{{ ACCEPT_ALL }} {{ d.items.length }}</BaseButton>
        </header>
        <ProblemGroups nested :notes="!open && !short" :groups="groupDeviceKinds(d.items)" :advanced="advanced" :fold="fold" @accept="emit('accept', $event)" @accept-many="emit('accept-many', $event)" @mark="emit('mark', $event)" @unmark="emit('unmark', $event)" @rescan="emit('rescan', $event)" />
      </article>
    </section>
  </div>
</template>
