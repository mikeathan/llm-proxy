<script setup lang="ts">
import { computed, inject, onMounted, provide, ref, watch } from "vue"
import { routerKey } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import AcceptDialog from "./AcceptDialog.vue"
import AuditOverview from "./AuditOverview.vue"
import DeviceLink from "./DeviceLink.vue"
import DeepCheckDialog from "./DeepCheckDialog.vue"
import ExpectedPortsDialog from "./ExpectedPortsDialog.vue"
import FindingsAdvanced from "./FindingsAdvanced.vue"
import FindingsSimple from "./FindingsSimple.vue"
import UnscannedNotice from "./UnscannedNotice.vue"
import { useAuditRecord } from "../../composables/netaudit/useAuditRecord"
import { useDeepCheck } from "../../composables/netaudit/useDeepCheck"
import { useNetauditReadiness } from "../../composables/netaudit/useNetauditReadiness"
import { DEVICE_DIRECTORY_INJECTION, useDeviceNames } from "../../composables/netaudit/useDeviceNames"
import { useModuleSources } from "../../composables/netaudit/useModuleSources"
import { FOCUSED_FINDING_INJECTION, useFindingFocus } from "../../composables/netaudit/useFindingFocus"
import { useFindings } from "../../composables/netaudit/useFindings"
import { RECHECK_INJECTION, useRecheck } from "../../composables/netaudit/useRecheck"
import { useNetauditViewMode } from "../../composables/netaudit/useNetauditViewMode"
import { openPortsOf } from "../../utils/netaudit/expectations"
import { findingTitle, portCount } from "../../utils/netaudit/friendly"
import { deepProblemsOf, reportForDevice, summarize } from "../../utils/netaudit/report"
import { formatAbsoluteTime } from "../../utils/format/time"
import { DEVICE_HAS_NO_PROBLEMS, FINDING_NOT_OPEN, ONLY_DEVICE, SHOW_ALL_DEVICES } from "../../constants/netaudit"
import type { CloserLook, ScanFinding } from "../../types/netaudit"

// The latest scan of one automation. Simple: what needs a look, in plain sentences, one decision each. Advanced:
// counts, filters, and every device with its ports and versions. Both read the same data, so switching loses nothing.
// `refreshKey` changes when a run starts or finishes; the report is read again then, so a finished scan shows up
// without leaving the page.
// `reportPath` is the latest saved report of this audit; the typed record beside it (when it has one) is shown above the problems.
const props = defineProps<{ workspaceId: string; automation: string; refreshKey?: string; busy?: boolean; reportPath?: string }>()
const emit = defineEmits<{ (e: "watch-live"): void }>()

const { advanced } = useNetauditViewMode()
const findings = useFindings(() => props.workspaceId, () => props.automation)
const sources = useModuleSources()
// The cards that show a finding read "Check again" from here, so it is not passed down through every list in between.
provide(RECHECK_INJECTION, useRecheck(() => props.workspaceId, () => props.automation, () => findings.load()))
const { report, expectations, loading, error, actionError, notice, starting } = findings
const deepCheck = useDeepCheck(() => props.workspaceId, () => props.automation)
// Whether the deep check will use testssl.sh decides what the dialog says it will send, so the dialog reads the same readiness answer as the banner.
const readiness = useNetauditReadiness()
const tlsNotice = computed(() => readiness.readiness.value?.notices?.find((n) => n.code === "testssl_missing"))
const closerLook = computed<CloserLook>(() => (!Array.isArray(readiness.readiness.value?.notices) ? "unknown" : tlsNotice.value ? "missing" : "installed"))
const installCommand = computed(() => (tlsNotice.value?.fix?.kind === "copy" ? tlsNotice.value.fix.text : undefined))
const deviceNames = useDeviceNames()
const { self } = deviceNames
provide(DEVICE_DIRECTORY_INJECTION, deviceNames)

// A scan is running when the page says so (`busy`) or when we have just started one and the page has not heard yet. While
// one runs every button in the report is off: a second action would change what the run is about to write. The page's
// word takes over from ours once it says the run started, and the buttons come back when it says the run ended.
const running = computed(() => !!props.busy || starting.value !== "")
const runningText = computed(() => (starting.value && !props.busy ? `Scanning ${starting.value}…` : "A scan is running."))
watch(() => props.busy, (busy) => { if (busy) findings.clearStarting() })

const accepting = ref<ScanFinding | null>(null)
// Several findings accepted in one go ("This is fine for all 9"): one note and one time for all of them.
const acceptingMany = ref<ScanFinding[]>([])
const saving = ref(false)

// The device whose expected ports are being edited, and what the dialog starts from: what it expects now, or what is open.
const editing = ref("")
const editingPorts = computed(() => expectations.value.find((e) => e.device === editing.value)?.ports ?? openPortsOf(report.value?.findings ?? [], editing.value))

// The device whose deep check is being asked for; the dialog says what will be sent before anything is.
const deepDevice = ref("")
const deepPorts = computed(() => openPortsOf(report.value?.findings ?? [], deepDevice.value))
async function runDeep() {
  if (await deepCheck.run(deepDevice.value)) deepDevice.value = ""
}

// A link from another page names a finding (it is opened, scrolled to and marked) or a device (only its problems are shown until the reader asks
// for all). `shown` is the report the lists draw; the dialogs keep reading the whole one.
const section = ref<HTMLElement | null>(null)
const focus = useFindingFocus(section, computed(() => !!report.value?.scanned && !!summary.value), { filtersDevice: true })
provide(FOCUSED_FINDING_INJECTION, focus.finding)
// The device a missing finding was about (the first part of its key), so the message still leads somewhere.
const missingDevice = computed(() => (focus.finding.value.includes("|") ? focus.finding.value.split("|")[0]! : ""))
const only = computed(() => (focus.finding.value ? "" : focus.device.value))
const shown = computed(() => (report.value && only.value ? reportForDevice(report.value, only.value, self.value) : report.value))
const router = inject(routerKey, null)
function showAll() {
  const { device: _device, ...query } = router?.currentRoute.value.query ?? {}
  void router?.replace({ query })
}

const summary = computed(() => (shown.value ? summarize(shown.value) : null))

// The record is shown only when it is of the scan the findings below come from: a newer scan the page has not read yet, or an older record, is left out.
const SAME_SCAN_MS = 2000
const auditRecord = useAuditRecord(() => props.workspaceId, () => props.reportPath ?? "", () => props.refreshKey ?? "")
const overview = computed(() => {
  const rec = auditRecord.record.value
  const at = report.value?.scanned_at
  return rec && at && Math.abs(Date.parse(rec.scanned_at) - Date.parse(at)) <= SAME_SCAN_MS ? rec : null
})

// Problems from a deep check no audit has carried into the report yet: shown with the others, read-only and dated.
const deepProblems = computed(() => (report.value ? deepProblemsOf(report.value, deepCheck.checks.value).filter((f) => !only.value || deviceNames.refOf(f.device).id === deviceNames.refOf(only.value).id) : []))

// Devices the scan ran out of time on that still have findings from a scan before: those are kept.
const hasEarlier = computed(() => !!report.value?.unscanned.some((d) => report.value?.findings.some((f) => f.device === d)))

const meta = computed(() => {
  const r = report.value
  if (!r?.scanned) return ""
  const ports = portCount(r.findings)
  const parts = [`Scanned ${formatAbsoluteTime(r.scanned_at ?? "")}`, `${r.devices_up} ${r.devices_up === 1 ? "device" : "devices"} up`, `${ports} open ${ports === 1 ? "port" : "ports"}`, advanced.value && r.engine ? r.engine : ""]
  return parts.filter(Boolean).join(" · ")
})

async function accept(days: number, note: string) {
  if (!accepting.value && !acceptingMany.value.length) return
  saving.value = true
  const ok = accepting.value
    ? await findings.accept(accepting.value.key, note, days)
    : await findings.acceptMany(acceptingMany.value.map((f) => f.key), note, days)
  saving.value = false
  if (ok) {
    accepting.value = null
    acceptingMany.value = []
  }
}
const cancelAccept = () => {
  accepting.value = null
  acceptingMany.value = []
}
const ACCEPT_MANY_WHAT = (n: number) => `${n} findings`
const acceptWhat = computed(() => (accepting.value ? findingTitle(accepting.value) : acceptingMany.value.length ? ACCEPT_MANY_WHAT(acceptingMany.value.length) : ""))

async function saveExpected(ports: number[]) {
  saving.value = true
  const ok = await findings.setExpected(editing.value, ports)
  saving.value = false
  if (ok) editing.value = ""
}

watch(() => [props.workspaceId, props.automation, props.refreshKey], () => { void findings.load(); void deepCheck.load() })
onMounted(() => { void findings.load(); void deepCheck.load(); void sources.load(); void deviceNames.load(); void readiness.refresh() })
</script>

<template>
  <section ref="section" aria-label="Latest network scan" class="min-w-0">
    <h2 class="sr-only">Latest network scan</h2>
    <div v-if="running" role="status" data-test="scan-running" class="mb-3 flex flex-wrap items-center justify-between gap-2 border border-hairline bg-surface px-3 py-2.5">
      <span class="min-w-0 break-words text-primary"><span class="font-semibold">{{ runningText }}</span> The buttons are off until it finishes.</span>
      <BaseButton variant="secondary" size="sm" data-test="watch-live" @click="emit('watch-live')">Watch it live</BaseButton>
    </div>
    <LoadingState v-if="loading && !report" label="Reading the latest scan" />
    <ErrorState v-else-if="error" title="The latest scan could not be read" :cause="error" next="Check that the server is running, then try again.">
      <template #action><BaseButton variant="secondary" icon="refresh" @click="findings.load">Retry</BaseButton></template>
    </ErrorState>
    <EmptyState v-else-if="!report?.scanned || !summary" title="Not scanned yet" body="The first report appears here after the automation's first scan." />

    <fieldset v-else :disabled="running" data-test="report-controls" class="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
      <p v-if="only" class="m-0 flex flex-wrap items-center gap-x-2 gap-y-1 text-secondary" data-test="only-device">
        {{ ONLY_DEVICE }} <DeviceLink :device="only" class="font-semibold text-primary" />
        <BaseButton variant="secondary" size="sm" data-test="show-all-devices" @click="showAll">{{ SHOW_ALL_DEVICES }}</BaseButton>
      </p>
      <p v-else class="m-0 text-[length:var(--text-small)] text-muted" data-test="scan-meta">{{ meta }}</p>
      <p v-if="actionError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ actionError }}</p>
      <p v-if="notice" role="status" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="scan-notice">{{ notice }}</p>
      <p v-if="focus.missing.value" role="status" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="focus-missing">{{ FINDING_NOT_OPEN }}<template v-if="missingDevice">{{ " " }}<DeviceLink :device="missingDevice" any /></template></p>

      <p v-if="only && !summary.problems.length && !deepProblems.length" class="m-0 text-muted" data-test="device-clear">{{ DEVICE_HAS_NO_PROBLEMS }}</p>
      <AuditOverview v-if="overview && !only" :record="overview" />

      <FindingsAdvanced v-if="advanced" :report="shown!" :summary="summary" :self="self" :only="!!only" :extra-problems="deepProblems" :expectations="expectations" :deep-checks="deepCheck.checks.value" :deep-running="deepCheck.running.value" @deep="deepDevice = $event" @expect="findings.setExpected" @edit-expected="editing = $event" @unexpect="findings.removeExpected($event)" @accept="accepting = $event" @accept-many="acceptingMany = $event" @revoke="findings.revoke($event.key)" @rescan="findings.rescan($event)" @mark="findings.markFixed($event.key)" @unmark="findings.unmarkFixed($event.key)">
        <template #notice><UnscannedNotice :devices="shown!.unscanned" :has-earlier="hasEarlier" @rescan="findings.rescan($event)" /></template>
      </FindingsAdvanced>
      <template v-else>
        <UnscannedNotice :devices="shown!.unscanned" :has-earlier="hasEarlier" @rescan="findings.rescan($event)" />
        <FindingsSimple :report="shown!" :summary="summary" :self="self" :only="!!only" :extra-problems="deepProblems" @accept="accepting = $event" @accept-many="acceptingMany = $event" @revoke="findings.revoke($event.key)" @mark="findings.markFixed($event.key)" @unmark="findings.unmarkFixed($event.key)" @rescan="findings.rescan($event)" />
      </template>
    </fieldset>

    <DeepCheckDialog :open="deepDevice !== ''" :device="deepDevice" :ports="deepPorts" :running="deepCheck.running.value !== ''" :error="deepCheck.error.value" :closer-look="closerLook" :install-command="installCommand" @run="runDeep" @cancel="deepDevice = ''" />
    <ExpectedPortsDialog :open="editing !== ''" :device="editing" :ports="editingPorts" :saving="saving || running" :error="actionError" @save="saveExpected" @cancel="editing = ''" />
    <AcceptDialog :open="accepting !== null || acceptingMany.length > 0" :what="acceptWhat" :saving="saving || running" :error="actionError" @accept="accept" @cancel="cancelAccept" />
  </section>
</template>
