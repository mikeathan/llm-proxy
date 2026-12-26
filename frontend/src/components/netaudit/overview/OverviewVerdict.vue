<script setup lang="ts">
import { computed, inject } from "vue"
import { RouterLink } from "vue-router"
import StatusTag from "../../common/display/StatusTag.vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import ErrorState from "../../common/feedback/ErrorState.vue"
import { CARD_LIST_SCROLL } from "../../../constants/dashboard"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useNetworkSnapshot } from "../../../composables/netaudit/useNetworkSnapshot"
import { attentionReasons, blindOnly, nextAction, postureHeadline } from "../../../utils/netaudit/networkOverview"
import { OVERVIEW_DEVICES_INJECTION, OVERVIEW_PROBLEMS_INJECTION } from "../../../composables/netaudit/useOverviewProblems"
import { needsYou } from "../../../utils/netaudit/report"
import { toNetworkCard } from "../../../router/routes"
import { NETWORK_CHECK_PROBLEM, NETWORK_POSTURE_UNKNOWN_NEXT, PROBLEM_COUNT } from "../../../constants/netaudit"
import type { NetworkPosture } from "../../../types/netaudit"
import type { StatusState } from "../../../types/ui"

// Network overview · the verdict: one line on what is new, each reason a link to the thing it is about, and the count of known problems, so "nothing
// new" is never read as "nothing to do". Small is the verdict and the count of reasons. It only reads what the server already knows.
const POSTURE_TAG: Record<NetworkPosture, { state: StatusState; label: string }> = {
  unknown: { state: "neutral", label: "Not looked at" },
  quiet: { state: "success", label: "Quiet" },
  attention: { state: "warning", label: "Needs a look" },
}
const BLIND_TAG: { state: StatusState; label: string } = { state: "warning", label: "Partly blind" }
const size = useCardSize()
const { overview, error, hasAudit } = useNetworkSnapshot()
const tag = computed(() => {
  if (!overview.value) return null
  return blindOnly(overview.value) ? BLIND_TAG : POSTURE_TAG[overview.value.posture]
})
const problems = inject(OVERVIEW_PROBLEMS_INJECTION, null)
const devices = inject(OVERVIEW_DEVICES_INJECTION, null)
const reasons = computed(() => (overview.value ? attentionReasons(overview.value, { devices: devices?.value ?? [], problems: problems?.value ?? null }) : []))
// The step for a network nothing has looked at; otherwise every reason is its own link.
const next = computed(() => (overview.value?.posture === "unknown" ? nextAction(overview.value, hasAudit.value) : null))
const count = computed(() => {
  const all = problems?.value
  if (!all?.length) return ""
  const need = all.filter(needsYou).length
  return PROBLEM_COUNT(need, all.length - need)
})
</script>

<template>
  <div data-test="network-overview-verdict">
    <ErrorState v-if="error && !overview" title="The network could not be read" :cause="error" next="It is read again in a minute." />
    <LoadingState v-else-if="!overview || !tag" label="Reading the network" :rows="2" />
    <template v-else>
      <div class="mb-2 flex flex-wrap items-center gap-2">
        <StatusTag :state="tag.state" :label="tag.label" />
        <span v-if="size === 'xs'" class="text-muted" data-test="posture-count">{{ reasons.length }} to look at</span>
      </div>
      <p v-if="size !== 'xs'" class="m-0 text-[length:var(--text-heading)] font-semibold text-primary">{{ postureHeadline(overview) }}</p>
      <ul v-if="size !== 'xs' && reasons.length" :class="['m-0 mt-1 list-none p-0', size === 'sm' ? CARD_LIST_SCROLL[size] : '']" aria-label="What needs a look">
        <li v-for="r in reasons" :key="r.text"><RouterLink :to="r.to" class="inline-flex min-h-11 items-center break-words text-accent-info-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-7" data-test="reason">{{ r.text }}</RouterLink></li>
      </ul>
      <RouterLink v-if="size !== 'xs' && count" :to="toNetworkCard('network-findings')" class="mt-1 inline-flex min-h-11 items-center text-secondary underline decoration-hairline underline-offset-4 hover:text-accent-info-text focus-visible:outline-none focus-visible:ring-2 sm:min-h-7" data-test="problem-count">{{ count }}</RouterLink>
      <template v-if="size === 'lg'">
        <p v-if="overview.posture === 'unknown' && !reasons.length" class="m-0 mt-2 text-muted">{{ NETWORK_POSTURE_UNKNOWN_NEXT }}</p>
        <p v-if="overview.presence.problem" role="alert" class="m-0 mt-2 text-[length:var(--text-small)] text-state-error">{{ NETWORK_CHECK_PROBLEM }}: {{ overview.presence.problem }}</p>
        <RouterLink v-if="next" :to="next.to" class="mt-2 inline-flex min-h-8 items-center text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" data-test="next-action">{{ next.label }}</RouterLink>
      </template>
    </template>
  </div>
</template>
