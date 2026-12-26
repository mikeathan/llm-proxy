<script setup lang="ts">
import { computed, inject, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import DeviceText from "./DeviceText.vue"
import ProblemGroups from "./ProblemGroups.vue"
import ProblemsByDevice from "./ProblemsByDevice.vue"
import { useNetauditHelp } from "../../composables/netaudit/useNetauditHelp"
import { FOCUSED_FINDING_INJECTION } from "../../composables/netaudit/useFindingFocus"
import { useProblemLayout } from "../../composables/netaudit/useProblemLayout"
import { describePort, describeResolved, devicesIn, isCheck, isPlainText, lookSentence, portCount, seenSentence, shortTitle } from "../../utils/netaudit/friendly"
import { formatAbsoluteTime } from "../../utils/format/time"
import { NOTES_TITLE, NEEDS_YOU_TITLE, PROBLEM_COUNT } from "../../constants/netaudit"
import { groupByDevice, groupProblems, groupProblemsByDevice, needsYou, splitProblems } from "../../utils/netaudit/report"
import type { FindingsReport, ProblemLayout, ReportSummary, ScanFinding } from "../../types/netaudit"
import type { ChoiceOption } from "../../types/ui"

// The Simple report. One count at the top (the same words and the same number as the Overview), then the problems by device, or by kind; either way
// what needs the reader comes before the notes, and every problem is one line that opens in place. Below them, one quiet list per kind of thing
// (new or changed ports, marked as fine, gone), each folded to its count when it is long. `self` is the addresses of this computer, and `only` is true while one device is shown alone.
const props = withDefaults(defineProps<{ report: FindingsReport; summary: ReportSummary; extraProblems?: readonly ScanFinding[]; self?: readonly string[]; only?: boolean }>(), { extraProblems: () => [], self: () => [] })
const emit = defineEmits<{
  (e: "accept", finding: ScanFinding): void
  (e: "accept-many", findings: ScanFinding[]): void
  (e: "revoke", finding: ScanFinding): void
  (e: "mark", finding: ScanFinding): void
  (e: "unmark", finding: ScanFinding): void
  (e: "rescan", device: string): void
}>()
const help = useNetauditHelp()
const { layout, set: setLayout } = useProblemLayout()
const LAYOUT_LABEL = "Group the problems"
const LAYOUT_OPTIONS: ChoiceOption[] = [{ value: "device", label: "By device" }, { value: "check", label: "By kind" }]
const onLayout = (value: string) => setLayout(value as ProblemLayout)
// LONG_LIST is the most rows a list shows before it starts folded to its count.
const LONG_LIST = 3
const portsOpen = ref<boolean | null>(null)
const acceptedOpen = ref(false)
const resolvedOpen = ref(false)
// Problems are listed by kind in ProblemGroups; what is left to look at here is a port that is new or changed.
// Problems a check found, and any from a deep check the audit has not carried into the report yet.
const problemCount = computed(() => props.summary.problems.length + props.extraProblems.length)
const allProblems = computed(() => [...props.summary.problems, ...props.extraProblems])
const problemGroups = computed(() => groupProblems(allProblems.value))
const split = computed(() => splitProblems(problemGroups.value))
const deviceProblems = computed(() => groupProblemsByDevice(allProblems.value, props.self))
const portsToLook = computed(() => props.summary.needLook.filter((f) => !isCheck(f)))
const problemNeeds = computed(() => allProblems.value.filter(needsYou).length)
const count = computed(() => PROBLEM_COUNT(problemNeeds.value, problemCount.value - problemNeeds.value, portsToLook.value.length))
// A link can name something in a folded list below the problems: that list opens.
const focused = inject(FOCUSED_FINDING_INJECTION, null)
watch(() => focused?.value, (key) => {
  if (key && props.summary.accepted.some((f) => f.key === key)) acceptedOpen.value = true
  if (key && portsToLook.value.some((f) => f.key === key)) portsOpen.value = true
}, { immediate: true, flush: "sync" })
const portsShown = computed(() => portsOpen.value ?? portsToLook.value.length <= LONG_LIST)
const portsSummary = computed(() => `${portsToLook.value.length} new or changed`)
const inventoryOpen = ref(false)
const inventory = computed(() => groupByDevice(props.report.findings.filter((f) => !isCheck(f))))
const inventorySummary = computed(() => seenSentence(devicesIn(props.report.findings), portCount(props.report.findings)))
</script>

<template>
  <div class="flex flex-col gap-4" data-test="findings-simple">
    <div class="flex min-h-8 flex-wrap items-center justify-between gap-2">
      <p class="m-0 text-[length:var(--text-heading)] font-semibold text-primary" data-test="summary">{{ count }}</p>
      <SegmentedControl v-if="problemCount && !only" data-test="layout-switch" :model-value="layout" :options="LAYOUT_OPTIONS" :label="LAYOUT_LABEL" variant="compact" @update:model-value="onLayout" />
    </div>
    <p v-if="summary.baseline" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="baseline-note">
      First scan: saved as the baseline. Later scans list only what changed.
    </p>
    <ProblemsByDevice v-if="only || layout === 'device'" :devices="deviceProblems" :advanced="false" :open="only" @accept="emit('accept', $event)" @accept-many="emit('accept-many', $event)" @mark="emit('mark', $event)" @unmark="emit('unmark', $event)" @rescan="emit('rescan', $event)" />
    <template v-else>
      <section v-if="split.needsYou.length" aria-labelledby="needs-you-heading" class="flex flex-col gap-2" data-test="needs-you">
        <h3 id="needs-you-heading" class="m-0 font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted">{{ NEEDS_YOU_TITLE }}</h3>
        <ProblemGroups :groups="split.needsYou" :advanced="false" @accept="emit('accept', $event)" @accept-many="emit('accept-many', $event)" @mark="emit('mark', $event)" @unmark="emit('unmark', $event)" @rescan="emit('rescan', $event)" />
      </section>
      <section v-if="split.notes.length" aria-labelledby="notes-heading" class="flex flex-col gap-2" data-test="notes">
        <h3 id="notes-heading" class="m-0 font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted" data-test="notes-heading">{{ NOTES_TITLE }}</h3>
        <ProblemGroups :groups="split.notes" :advanced="false" notes @accept="emit('accept', $event)" @accept-many="emit('accept-many', $event)" @mark="emit('mark', $event)" @unmark="emit('unmark', $event)" @rescan="emit('rescan', $event)" />
      </section>
    </template>
    <Disclosure v-if="portsToLook.length" data-test="ports-to-look" title="Ports to look at" :summary="portsSummary" :open="portsShown" @update:open="portsOpen = $event">
      <ul class="m-0 flex list-none flex-col divide-y divide-hairline p-0">
        <li v-for="f in portsToLook" :key="f.key" :data-key="f.key" class="flex flex-wrap items-center justify-between gap-x-3 py-1.5 first:pt-0 last:pb-0 sm:flex-nowrap">
          <span class="flex min-w-0 flex-col gap-0.5 max-sm:basis-full">
            <span class="block break-words text-primary"><DeviceText :text="lookSentence(f)" :device="f.device" /></span>
            <span v-if="isPlainText(f)" class="flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-state-error">
              It sends everything unencrypted.
              <BaseButton variant="ghost" size="sm" @click="help.show('words')">Learn more</BaseButton>
            </span>
          </span>
          <BaseButton variant="ghost" size="sm" class-name="flex-none" @click="emit('accept', f)">This is fine</BaseButton>
        </li>
      </ul>
    </Disclosure>
    <Disclosure v-if="summary.baseline && inventory.length" data-test="inventory" title="What was found" :summary="inventorySummary" :open="inventoryOpen" @update:open="inventoryOpen = $event">
      <p v-for="g in inventory" :key="g.device" class="m-0 break-words text-[length:var(--text-small)] text-secondary"><span class="font-mono font-semibold text-primary">{{ g.device }}</span> {{ g.items.map(describePort).join(", ") }}</p>
    </Disclosure>
    <Disclosure v-if="summary.accepted.length" aria-label="Marked as fine" data-test="accepted" title="Marked as fine" :summary="String(summary.accepted.length)" :open="acceptedOpen" @update:open="acceptedOpen = $event">
      <ul class="m-0 flex list-none flex-col divide-y divide-hairline p-0">
        <li v-for="f in summary.accepted" :key="f.key" :data-key="f.key" class="flex flex-wrap items-center justify-between gap-x-3 py-1 first:pt-0 last:pb-0 sm:flex-nowrap">
          <span class="min-w-0 break-words text-[length:var(--text-small)] text-secondary max-sm:basis-full"><DeviceText :text="shortTitle(f)" :device="f.device" /><template v-if="f.accepted_note"> · {{ f.accepted_note }}</template></span>
          <BaseButton variant="ghost" size="sm" class-name="flex-none" @click="emit('revoke', f)">Take back</BaseButton>
        </li>
      </ul>
    </Disclosure>
    <Disclosure v-if="summary.resolved.length" aria-label="Gone since last time" data-test="resolved" title="Gone since last time" :summary="String(summary.resolved.length)" :open="resolvedOpen" @update:open="resolvedOpen = $event">
      <p v-for="r in summary.resolved" :key="describeResolved(r)" class="m-0 break-words text-[length:var(--text-small)] text-secondary">
        <DeviceText :text="describeResolved(r)" :device="r.device" /><template v-if="r.fixed_at">{{ " " }}<span class="text-state-success" data-test="fixed-confirmed">· fixed: you marked it on {{ formatAbsoluteTime(r.fixed_at) }} and the scan confirms it</span></template>
      </p>
    </Disclosure>
  </div>
</template>
