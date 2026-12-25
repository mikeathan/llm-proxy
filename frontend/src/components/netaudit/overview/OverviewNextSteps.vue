<script setup lang="ts">
import { computed } from "vue"
import { RouterLink } from "vue-router"
import StatusTag from "../../common/display/StatusTag.vue"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { useNetworkSnapshot } from "../../../composables/netaudit/useNetworkSnapshot"
import { severityState } from "../../../utils/netaudit/friendly"
import { ageSentence, weekSentence } from "../../../utils/netaudit/standing"
import { NEXT_EXPLOITED, NEXT_MORE, NEXT_NONE_OPEN, NEXT_NONE_URGENT, NEXT_NOT_PROOF, NEXT_PENDING, NEXT_PLACES, NEXT_SERIOUS } from "../../../constants/netaudit"
import { toFinding } from "../../../router/routes"

// Network overview · what to do first: the few kinds of problem the server puts at the top, each with one short action and a link to the
// first place it was found, where the full fix is. Under them, one line: how many more, how old, and the last week. Small shows only the
// first. It never says "no open problems" for a network no audit has looked at.
const size = useCardSize()
const { overview } = useNetworkSnapshot()
const steps = computed(() => (overview.value?.next ?? []).slice(0, size.value === "xs" ? 1 : undefined))
const none = computed(() => {
  const f = overview.value?.findings
  if (!f?.scanned) return NEXT_PENDING
  if (f.serious > 0) return NEXT_SERIOUS
  return f.open > 0 ? NEXT_NONE_URGENT : NEXT_NONE_OPEN
})
const standing = computed(() => {
  const s = overview.value?.standing
  return s && overview.value?.findings.scanned ? [ageSentence(s), weekSentence(s)] : []
})
const footer = computed(() => [steps.value.length && overview.value?.next_more ? NEXT_MORE(overview.value.next_more) : "", ...standing.value].filter(Boolean).join(" "))
</script>

<template>
  <div v-if="overview" class="flex flex-col gap-2" data-test="network-overview-next">
    <p v-if="!steps.length" class="m-0 text-muted" data-test="next-none">{{ none }}</p>
    <ol v-else class="m-0 list-none border-y border-hairline p-0" aria-label="What to do first">
      <li v-for="s in steps" :key="s.key" class="flex flex-col gap-1 border-b border-hairline/60 py-2.5 last:border-b-0" data-test="next-step">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <StatusTag :state="severityState(s.severity)" :label="s.severity" />
          <RouterLink :to="toFinding(s.key)" class="inline-flex min-h-11 min-w-0 items-center break-words font-semibold text-primary underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-8">{{ s.title }}</RouterLink>
          <span v-if="s.places > 1" class="text-[length:var(--text-small)] text-muted">{{ NEXT_PLACES(s.places) }}</span>
          <span v-if="s.exploited" class="text-[length:var(--text-small)] text-state-error" data-test="next-exploited">{{ NEXT_EXPLOITED }}</span>
          <span v-if="s.exploited" class="text-[length:var(--text-small)] text-muted">{{ NEXT_NOT_PROOF }}</span>
        </div>
        <p v-if="s.fix" class="m-0 break-words text-secondary">{{ s.fix }}</p>
      </li>
    </ol>
    <p v-if="footer" class="m-0 text-[length:var(--text-small)] text-muted" data-test="next-footer">{{ footer }}</p>
  </div>
</template>
