<script setup lang="ts">
import { computed } from "vue"
import { RouterLink, useRouter } from "vue-router"
import MicroLabel from "../../common/display/MicroLabel.vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import OverviewVerdict from "../../netaudit/overview/OverviewVerdict.vue"
import OverviewNextSteps from "../../netaudit/overview/OverviewNextSteps.vue"
import OverviewFigures from "../../netaudit/overview/OverviewFigures.vue"
import OverviewChanges from "../../netaudit/overview/OverviewChanges.vue"
import CoverageStrip from "../../netaudit/CoverageStrip.vue"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useNetworkSnapshot } from "../../../composables/netaudit/useNetworkSnapshot"
import { OVERVIEW_ALL_ACTIVITY, OVERVIEW_CHANGES_TITLE, OVERVIEW_COVERAGE_TITLE, OVERVIEW_NEXT_TITLE, PROBLEMS_SEE_ALL } from "../../../constants/netaudit"
import { toNetwork, toNetworkCard } from "../../../router/routes"

// Dashboard card · Network overview: how the network is, in one place. The verdict, what changed lately, what to do first, the
// figures with their trend, and what is watching. They are one card because they are one read of the server (the overview), so the
// first screen of the Network tab answers "is it all right?" without a trip to five cards. The sections are plain headings, not boxes inside a box:
// a Panel in a card draws only its content. Wide (a large card on a screen from the tablet width up), the verdict and the changes sit side by side;
// on a phone they are one after another.
const size = useCardSize()
const router = useRouter()
const { overview } = useNetworkSnapshot()
const wide = computed(() => size.value === "lg")
</script>

<template>
  <div class="flex flex-col gap-6" data-test="network-overview-card">
    <div :class="['grid gap-6', wide ? 'md:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]' : '']">
      <OverviewVerdict class="min-w-0" />
      <section class="flex min-w-0 flex-col gap-2" aria-labelledby="overview-changes-title">
        <div class="flex items-baseline justify-between gap-2">
          <MicroLabel id="overview-changes-title">{{ OVERVIEW_CHANGES_TITLE }}</MicroLabel>
          <RouterLink :to="toNetworkCard('network-timeline')" class="inline-flex min-h-8 items-center font-mono text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" data-test="all-activity">{{ OVERVIEW_ALL_ACTIVITY }} →</RouterLink>
        </div>
        <OverviewChanges />
      </section>
    </div>
    <LoadingState v-if="!overview" label="Reading the network" :rows="1" />
    <section v-else class="flex min-w-0 flex-col gap-2" aria-labelledby="overview-next-title">
      <div class="flex items-baseline justify-between gap-2">
        <MicroLabel id="overview-next-title">{{ OVERVIEW_NEXT_TITLE }}</MicroLabel>
        <RouterLink v-if="overview.findings.open > 0" :to="toNetworkCard('network-findings')" class="inline-flex min-h-8 items-center font-mono text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" data-test="problems-link">{{ PROBLEMS_SEE_ALL }} →</RouterLink>
      </div>
      <OverviewNextSteps />
    </section>
    <OverviewFigures />
    <section class="flex min-w-0 flex-col gap-2" aria-labelledby="overview-coverage-title">
      <MicroLabel id="overview-coverage-title">{{ OVERVIEW_COVERAGE_TITLE }}</MicroLabel>
      <CoverageStrip data-test="network-coverage-card" @open-tab="router.push(toNetwork($event))" />
    </section>
  </div>
</template>
