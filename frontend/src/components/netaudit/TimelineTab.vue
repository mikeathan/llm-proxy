<script setup lang="ts">
import { computed, onMounted, ref, toRef } from "vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import StatusTag from "../common/display/StatusTag.vue"
import RouterBlocksCard from "./RouterBlocksCard.vue"
import Icon from "../icons/Icon.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import DeviceLink from "./DeviceLink.vue"
import InfoTip from "../common/display/InfoTip.vue"
import { useDeviceNames } from "../../composables/netaudit/useDeviceNames"
import { useNetworkActivity } from "../../composables/netaudit/useNetworkActivity"
import { useTimelineSummary } from "../../composables/netaudit/useTimelineSummary"
import { useNetauditViewMode } from "../../composables/netaudit/useNetauditViewMode"
import { activityText, alertParts, clockTime, rowLink, daySummary, dropEchoedAlerts, filterRows, foldFindings, foldRows, groupByDay, nameRows } from "../../utils/netaudit/activity"
import {
  ACTIVITY_EMPTY, ACTIVITY_EMPTY_FILTERED, ROUTER_FILTER_OPTION, ACTIVITY_FILTER_LABEL, ACTIVITY_FILTER_OPTIONS, ACTIVITY_LIMIT_ADVANCED, ACTIVITY_LIMIT_SIMPLE,
  ACTIVITY_RELATED_NOTE, ACTIVITY_RELATED_TAG, TIMELINE_EXPLAIN_HINT, TIMELINE_EXPLAIN_LABEL, TIMELINE_EXPLAIN_NOTE, TIMELINE_EXPLAINING, TIMELINE_EXPLAIN_NOTHING,
} from "../../constants/netaudit"
import type { ActivityFilter, ActivityItem, ActivityRow, NetworkAudit } from "../../types/netaudit"

// The Timeline card on the dashboard's Network board: one timeline of what happened lately, built by the server from records it already keeps (new devices,
// changed ports, the last audit, the alerts). Simple shows the latest few rows; Advanced a longer list and each device's
// addresses. It reads, and starts nothing.
const props = defineProps<{ audit: NetworkAudit | null }>()
const { advanced } = useNetauditViewMode()
const limit = computed(() => (advanced.value ? ACTIVITY_LIMIT_ADVANCED : ACTIVITY_LIMIT_SIMPLE))
const { rows, router, loaded, loading, error, load } = useNetworkActivity(toRef(props, "audit"), limit)
const filter = ref<ActivityFilter>("all")
const auditRef = toRef(props, "audit")
const explain = useTimelineSummary(auditRef)

// Simple reads like a summary: an alert that only repeats a new-device row is left out, and three or more new devices of one
// day are one line. Advanced lists every row. Either way the days are folded: the latest two are open (all of them when a
// filter is chosen) and an older day shows one line of counts until it is opened.
const OPEN_DAYS = 2
const directory = useDeviceNames()
// An alert that names a known device links the device in its words; any other row is one link to where it leads.
const partsOf = (row: ActivityRow) => alertParts(activityText(row), (address) => !!directory.deviceAt(address))
const namesDevice = (row: ActivityRow) => row.kind === "alert" && partsOf(row).some((p) => p.device)
const linkOf = (row: ActivityRow) => (namesDevice(row) ? null : rowLink(row, directory.refOf))
// The new devices folded to one line, each still a link to its row.
const deviceOf = (row: ActivityRow) => ({ id: row.mac ?? row.ip ?? "", label: row.name || row.ip || row.mac || "", address: "", to: rowLink(row, directory.refOf) })
const visibleRows = computed(() => {
  // The repeats are found in all the rows and not in the filtered ones: the Alerts filter alone would not see the arrival an alert repeats.
  const own = filterRows(advanced.value ? rows.value : dropEchoedAlerts(rows.value), filter.value)
  const named = nameRows(own, (device) => directory.refOf(device).label)
  return advanced.value ? named : foldFindings(named)
})
// The Router filter is offered only once the router's log has been counted: a house whose router sends nothing never sees it.
const filterOptions = computed(() => (router.value || rows.value.some((r) => r.group === "router") ? [...ACTIVITY_FILTER_OPTIONS, ROUTER_FILTER_OPTION] : ACTIVITY_FILTER_OPTIONS))
const groups = computed(() =>
  groupByDay(visibleRows.value).map((g) => ({
    heading: g.heading,
    summary: daySummary(g.rows),
    items: advanced.value ? g.rows.map((row): ActivityItem => ({ kind: "row", row })) : foldRows(g.rows),
  })),
)
const toggled = ref<Record<string, boolean>>({})
const isOpen = (heading: string, index: number) => toggled.value[heading] ?? (filter.value !== "all" || index < OPEN_DAYS)
const toggleDay = (heading: string, index: number) => (toggled.value = { ...toggled.value, [heading]: !isOpen(heading, index) })
const showsAddress = (row: ActivityRow) => advanced.value && (row.kind === "new_device" || row.kind === "address_changed" || row.kind === "related") && (row.mac || row.ip)
onMounted(() => { void load(); void directory.load() })
</script>

<template>
  <div data-test="activity">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-hairline/60 pb-3">
      <SegmentedControl v-model="filter" :options="filterOptions" :label="ACTIVITY_FILTER_LABEL" variant="quiet" />
      <BaseButton variant="ghost" size="sm" icon="refresh" :loading="loading" @click="load">Refresh</BaseButton>
    </div>
    <div v-if="audit" class="flex flex-col gap-2 border-b border-hairline/60 py-3" data-test="explain">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <BaseButton variant="secondary" :loading="explain.loading.value" data-test="explain-button" @click="explain.explain">{{ explain.loading.value ? TIMELINE_EXPLAINING : TIMELINE_EXPLAIN_LABEL }}</BaseButton>
        <InfoTip :text="TIMELINE_EXPLAIN_HINT" :label="`About ${TIMELINE_EXPLAIN_LABEL}`" />
      </div>
      <p v-if="explain.error.value" role="alert" class="m-0 break-words text-[length:var(--text-small)] text-state-error" data-test="explain-error">{{ explain.error.value }}</p>
      <p v-else-if="explain.nothing.value" class="m-0 text-muted" data-test="explain-nothing">{{ TIMELINE_EXPLAIN_NOTHING }}</p>
      <div v-else-if="explain.summary.value" class="flex flex-col gap-1" data-test="explain-result">
        <p class="m-0 whitespace-pre-line break-words text-primary">{{ explain.summary.value }}</p>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ TIMELINE_EXPLAIN_NOTE }}<template v-if="explain.model.value"> ({{ explain.model.value }})</template></p>
      </div>
    </div>
    <RouterBlocksCard v-if="router" :router="router" />
    <ErrorState v-if="error && !loaded" title="The activity could not be read" :cause="error" next="Check that the server is running, then refresh.">
      <template #action><BaseButton variant="secondary" icon="refresh" @click="load">Retry</BaseButton></template>
    </ErrorState>
    <LoadingState v-else-if="!loaded" label="Reading the activity" :rows="3" />
    <EmptyState v-else-if="!groups.length" :title="filter === 'all' ? 'Quiet' : 'Nothing here'" :body="filter === 'all' ? ACTIVITY_EMPTY : ACTIVITY_EMPTY_FILTERED" />
    <template v-else>
      <p v-if="error" role="alert" class="m-0 py-2 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
      <div class="max-w-3xl">
        <section v-for="(g, gi) in groups" :key="g.heading" :aria-label="g.heading" data-test="activity-day">
          <h3 class="m-0">
            <button
              type="button"
              :aria-expanded="isOpen(g.heading, gi)"
              class="flex min-h-11 w-full items-center gap-2 border-0 bg-transparent px-4 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset"
              data-test="day-toggle"
              @click="toggleDay(g.heading, gi)"
            >
              <Icon :name="isOpen(g.heading, gi) ? 'chevron-down' : 'chevron-right'" size="sm" class-name="flex-none text-muted" />
              <span class="flex min-w-0 flex-wrap items-baseline gap-x-3">
                <span class="font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)] text-muted">{{ g.heading }}</span>
                <span v-if="!isOpen(g.heading, gi)" class="text-[length:var(--text-small)] font-normal text-secondary" data-test="day-summary">{{ g.summary }}</span>
              </span>
            </button>
          </h3>
          <ul v-if="isOpen(g.heading, gi)" class="m-0 flex list-none flex-col p-0">
            <li
              v-for="(item, i) in g.items"
              :key="`${item.kind}|${item.kind === 'row' ? item.row.kind + item.row.at + (item.row.mac ?? item.row.ip ?? '') : item.text}|${i}`"
              :data-kind="item.kind === 'row' ? item.row.kind : 'fold'"
              class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 border-b border-hairline/60 py-2 pl-10 pr-4 last:border-b-0"
            >
              <template v-if="item.kind === 'fold'">
                <span class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-2 text-primary">{{ item.text }}<DeviceLink v-for="(r, n) in item.rows" :key="n" :of="deviceOf(r)" /></span>
              </template>
              <template v-else>
                <div class="flex min-w-0 flex-col gap-1">
                  <RouterLink v-if="linkOf(item.row)" :to="linkOf(item.row)!" class="break-words text-primary underline decoration-hairline underline-offset-2 hover:text-accent-info-text" data-test="activity-link">{{ activityText(item.row) }}</RouterLink>
                  <span v-else-if="namesDevice(item.row)" class="break-words text-primary"><template v-for="(p, n) in partsOf(item.row)" :key="n"><DeviceLink v-if="p.device" :of="directory.refOf(p.device)" /><template v-else>{{ p.text }}</template></template></span>
                  <span v-else class="break-words text-primary">{{ activityText(item.row) }}</span>
                  <span v-if="item.row.kind === 'related'" class="flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-muted">
                    <StatusTag state="warning" :label="ACTIVITY_RELATED_TAG" />{{ ACTIVITY_RELATED_NOTE }}
                  </span>
                  <span v-if="showsAddress(item.row)" class="break-all font-mono text-[length:var(--text-small)] text-muted" data-test="activity-address">{{ [item.row.mac, item.row.ip].filter(Boolean).join(" · ") }}</span>
                </div>
                <span v-if="clockTime(item.row)" class="font-mono text-[length:var(--text-small)] text-muted">{{ clockTime(item.row) }}</span>
              </template>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </div>
</template>
