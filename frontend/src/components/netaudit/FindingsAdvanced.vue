<script setup lang="ts">
import { computed, inject, ref, watch } from "vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import CollapsibleCard from "../common/layout/CollapsibleCard.vue"
import DeviceFindings from "./DeviceFindings.vue"
import ProblemGroups from "./ProblemGroups.vue"
import ProblemsByDevice from "./ProblemsByDevice.vue"
import { FOCUSED_FINDING_INJECTION } from "../../composables/netaudit/useFindingFocus"
import { useProblemLayout } from "../../composables/netaudit/useProblemLayout"
import QuietDevices from "./QuietDevices.vue"
import { describePort, deviceLabel, isCheck } from "../../utils/netaudit/friendly"
import { openPortsOf } from "../../utils/netaudit/expectations"
import { groupByDevice, groupProblems, groupProblemsByDevice, quietDevices } from "../../utils/netaudit/report"
import { formatAbsoluteTime } from "../../utils/format/time"
import type { DeepCheck, DeviceExpectation, FindingFilter, FindingsReport, ProblemLayout, ReportSummary, ScanFinding } from "../../types/netaudit"

// The Advanced report: a tile for each part (they filter the list), the problems the checks found grouped by kind, then
// every device with its ports, services and versions. Both views read the same data.
const props = withDefaults(defineProps<{ report: FindingsReport; summary: ReportSummary; expectations?: readonly DeviceExpectation[]; deepChecks?: readonly DeepCheck[]; deepRunning?: string; extraProblems?: readonly ScanFinding[]; names?: Readonly<Record<string, string>>; self?: readonly string[]; only?: boolean }>(), { self: () => [], expectations: () => [], deepChecks: () => [], deepRunning: "", extraProblems: () => [], names: () => ({}) })
const emit = defineEmits<{
  (e: "accept", finding: ScanFinding): void
  (e: "accept-many", findings: ScanFinding[]): void
  (e: "revoke", finding: ScanFinding): void
  (e: "rescan", device: string): void
  (e: "mark", finding: ScanFinding): void
  (e: "unmark", finding: ScanFinding): void
  (e: "expect", device: string, ports: number[]): void
  (e: "edit-expected", device: string): void
  (e: "unexpect", device: string): void
  (e: "deep", device: string): void
}>()

// Opens on the problems when the checks found any, otherwise on the devices.
const allProblems = computed(() => [...props.summary.problems, ...props.extraProblems])
const filter = ref<FindingFilter>(allProblems.value.length ? "problems" : "all")
// The stored deep results can arrive after the report; until the reader picks a part, the report moves to Problems when they do.
let picked = false
watch(() => allProblems.value.length, (n) => { if (n && !picked && filter.value === "all") filter.value = "problems" })
const { layout, set: setLayout } = useProblemLayout()
const LAYOUT_OPTIONS = [{ value: "device", label: "By device" }, { value: "check", label: "By kind" }]
const byDevice = computed(() => filter.value === "problems" && (props.only || layout.value === "device"))
const deviceProblems = computed(() => groupProblemsByDevice(allProblems.value, props.self))
// A link names a finding: the part of the report that holds it opens.
const focused = inject(FOCUSED_FINDING_INJECTION, null)
watch(() => focused?.value, (key) => {
  if (!key) return
  if (allProblems.value.some((f) => f.key === key)) filter.value = "problems"
  else if (props.summary.accepted.some((f) => f.key === key)) filter.value = "accepted"
  else if (props.report.findings.some((f) => f.key === key)) filter.value = "all"
}, { immediate: true, flush: "sync" })
// A device the reader opened or folded by hand; every other device is open, so nothing is hidden until it is folded.
const toggled = ref<Record<string, boolean>>({})
// Collapse all / Expand all: `n` changes on each press so the problem cards fold too.
const fold = ref({ all: false, n: 0 })
const foldAll = (all: boolean) => { fold.value = { all, n: fold.value.n + 1 }; toggled.value = Object.fromEntries([...groups.value, ...resolvedGroups.value].map((g) => [g.device, !all])) }

// One row of pills, each a part of the report with its count, so a long report is read one part at a time. Problems come
// first and are what opens when there are any; "Devices" is every device with its ports.
const quiet = computed(() => quietDevices(props.report))
const countOf = (value: FindingFilter): number => {
  switch (value) {
    case "problems": return allProblems.value.length
    case "all": return groupByDevice(props.report.findings.filter((f) => !isCheck(f))).length + quiet.value.length
    case "new": return props.summary.added.length
    case "changed": return props.summary.changed.length
    case "resolved": return props.summary.resolved.length
    default: return props.summary.accepted.length
  }
}
const PILLS: { value: FindingFilter; label: string }[] = [
  { value: "problems", label: "Problems" }, { value: "all", label: "Devices" }, { value: "new", label: "New" },
  { value: "changed", label: "Changed" }, { value: "resolved", label: "Resolved" }, { value: "accepted", label: "Accepted" },
]
const chipOptions = computed(() => PILLS.map((c) => ({ value: c.value, label: `${c.label} (${countOf(c.value)})` })))
const EMPTY_TEXT: Record<string, string> = {
  problems: "The checks found no problems.", new: "Nothing is new since the scan before.", changed: "Nothing has changed since the scan before.",
  accepted: "Nothing is marked as fine.", all: "No devices were found.",
}

// The problems a filter lists, grouped; every unaccepted problem is in the Problems block, so a device list never repeats one.
const problemGroups = computed(() => {
  switch (filter.value) {
    case "problems": return groupProblems(allProblems.value)
    case "new": return groupProblems(props.summary.problems.filter((f) => f.new))
    case "changed": return groupProblems(props.summary.problems.filter((f) => f.changed))
    default: return []
  }
})
const visible = computed<ScanFinding[]>(() => {
  const ports = (list: ScanFinding[]) => list.filter((f) => !isCheck(f) || f.accepted)
  switch (filter.value) {
    case "problems":
    case "resolved": return []
    case "new": return ports(props.summary.added)
    case "changed": return ports(props.summary.changed)
    case "accepted": return props.summary.accepted
    default: return ports(props.report.findings)
  }
})
const groups = computed(() => groupByDevice(visible.value))
const resolvedGroups = computed(() => groupByDevice(props.summary.resolved))
const showDevices = computed(() => filter.value !== "resolved" && filter.value !== "problems")

const setFilter = (value: string) => { picked = true; filter.value = value as FindingFilter }
const expectedOf = (device: string) => props.expectations.find((e) => e.device === device)
const deepOf = (device: string) => props.deepChecks.find((c) => c.device === device)
const problemsOn = (device: string) => allProblems.value.filter((f) => f.device === device).length
const isOpen = (device: string) => toggled.value[device] ?? true
const toggle = (device: string) => { toggled.value = { ...toggled.value, [device]: !isOpen(device) } }
</script>

<template>
  <div class="flex flex-col gap-4" data-test="findings-advanced">
    <slot name="notice" />

    <p v-if="summary.baseline" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="baseline-note">
      First scan: saved as the baseline. Later scans mark only changes as new.
    </p>

    <div class="flex flex-wrap items-end justify-between gap-x-4 gap-y-2">
      <SegmentedControl class="min-w-0 flex-1" :model-value="filter" :options="chipOptions" label="Show part of the report" variant="tabs" @update:model-value="setFilter" />
      <span class="flex flex-none flex-wrap items-center gap-1.5 max-sm:w-full">
        <SegmentedControl v-if="filter === 'problems' && allProblems.length && !only" data-test="layout-switch" :model-value="layout" :options="LAYOUT_OPTIONS" label="Group the problems" variant="compact" @update:model-value="setLayout($event as ProblemLayout)" />
        <BaseButton variant="ghost" size="sm" data-test="collapse-all" @click="foldAll(true)">Collapse all</BaseButton>
        <BaseButton variant="ghost" size="sm" data-test="expand-all" @click="foldAll(false)">Expand all</BaseButton>
      </span>
    </div>

    <p v-if="filter === 'problems' && !problemGroups.length" class="m-0 text-muted" data-test="empty-part">{{ EMPTY_TEXT.problems }}</p>
    <ProblemsByDevice v-if="byDevice" :devices="deviceProblems" advanced :fold="fold" :open="only" @accept="emit('accept', $event)" @accept-many="emit('accept-many', $event)" @mark="emit('mark', $event)" @unmark="emit('unmark', $event)" @rescan="emit('rescan', $event)" />
    <ProblemGroups v-else :groups="problemGroups" :fold="fold" advanced @accept="emit('accept', $event)" @accept-many="emit('accept-many', $event)" @mark="emit('mark', $event)" @unmark="emit('unmark', $event)" @rescan="emit('rescan', $event)" />

    <template v-if="showDevices">
      <p v-if="!groups.length && !problemGroups.length && !(filter === 'all' && quiet.length)" class="m-0 text-muted" data-test="empty-part">{{ EMPTY_TEXT[filter] ?? "Nothing to show here." }}</p>
      <DeviceFindings
        v-for="g in groups"
        :key="g.device"
        :group="g"
        :open="isOpen(g.device)"
        :baseline="summary.baseline"
        :problems="problemsOn(g.device)"
        @toggle="toggle(g.device)"
        @accept="emit('accept', $event)"
        @revoke="emit('revoke', $event)"
        :expected="expectedOf(g.device)"
        :deep="deepOf(g.device)"
        :deep-running="deepRunning === g.device"
        :deep-busy="deepRunning !== ''"
        @deep="emit('deep', $event)"
        @expect="emit('expect', $event, openPortsOf(report.findings, $event))"
        @edit-expected="emit('edit-expected', $event)"
        @unexpect="emit('unexpect', $event)"
        @rescan="emit('rescan', $event)"
      />
    </template>

    <QuietDevices v-if="filter === 'all'" :devices="quiet" :names="names" />

    <template v-if="filter === 'resolved'">
      <p v-if="!resolvedGroups.length" class="m-0 text-muted">Nothing has gone away since the scan before.</p>
      <CollapsibleCard v-for="g in resolvedGroups" :key="g.device" :label="g.device" :open="isOpen(g.device)" @update:open="toggle(g.device)">
        <template #title><span class="font-mono text-[length:var(--text-heading)] text-primary">{{ deviceLabel(g.device) }}</span></template>
        <p v-for="r in g.items" :key="`${describePort(r)}|${r.check ?? ''}`" class="m-0 border-t border-hairline px-4 py-2.5 text-[length:var(--text-small)] text-secondary first:border-t-0"><span class="font-mono text-primary">{{ isCheck(r) ? (r.evidence || "A check finding") : describePort(r) }}</span> <span class="text-muted">is no longer there</span><template v-if="r.fixed_at">{{ " " }}<span class="text-state-success" data-test="fixed-confirmed">· fixed: you marked it on {{ formatAbsoluteTime(r.fixed_at) }} and the scan confirms it</span></template></p>
      </CollapsibleCard>
    </template>
  </div>
</template>
