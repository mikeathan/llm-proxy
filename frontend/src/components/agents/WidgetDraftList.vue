<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import WidgetDraftCard from "../AgentIde/assistant/WidgetDraftCard.vue"
import { useWidgetDraftList } from "../../composables/agents/useWidgetDraftList"
import { DRAFT_BUILDING, DRAFT_DISCARD, DRAFT_FAILED, draftsCount } from "../../constants/drafts"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"

// On top of the Panels page: the widgets that are built, being built or that failed, and that no board has yet (ADR-0163), so one left in a chat is found again. A row
// opens the chat's own card, and only then is the widget run. Nothing shows when there are none.
const list = useWidgetDraftList()
</script>

<template>
  <section v-if="list.drafts.value.length" class="flex flex-col gap-2" aria-labelledby="widget-drafts" data-test="widget-drafts">
    <h3 id="widget-drafts" class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ draftsCount(list.drafts.value.length) }}</h3>
    <ul class="m-0 flex list-none flex-col divide-y divide-hairline rounded-[var(--radius-md)] border border-hairline p-0">
      <li v-for="d in list.drafts.value" :key="d.build" class="flex min-w-0 flex-col gap-2 px-3 py-2" data-test="widget-draft-row">
        <div class="flex min-w-0 items-center gap-2">
          <button type="button" class="flex min-h-8 min-w-0 flex-1 items-center gap-2 rounded-[var(--radius-sm)] text-left focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" :aria-expanded="list.open.value === d.build" data-test="widget-draft-row-open" @click="list.toggle(d)">
            <Icon name="chevron-right" size="sm" :class-name="['flex-none text-faint transition-transform duration-fast', list.open.value === d.build ? 'rotate-90' : ''].join(' ')" />
            <span class="min-w-0 truncate text-[length:var(--text-body)] font-semibold text-primary" :title="d.title">{{ d.title }}</span>
            <span v-if="d.state === 'building'" class="flex-none rounded-[var(--radius-sm)] bg-state-running/15 px-1.5 py-0.5 text-[length:var(--text-micro)] text-state-running">{{ DRAFT_BUILDING }}</span>
            <span v-else-if="d.state === 'failed'" class="flex-none rounded-[var(--radius-sm)] bg-state-error/15 px-1.5 py-0.5 text-[length:var(--text-micro)] text-state-error" data-test="widget-draft-row-failed">{{ DRAFT_FAILED }}</span>
            <span class="flex-none text-[length:var(--text-micro)] text-faint max-sm:hidden" :title="formatAbsoluteTime(d.at)">{{ formatRelativeTime(d.at) }}</span>
          </button>
          <BaseButton variant="ghost" size="sm" class-name="flex-none" :disabled="list.busy.value === d.build" :aria-label="`${DRAFT_DISCARD} ${d.title}`" data-test="widget-draft-row-discard" @click="list.discard(d)">{{ DRAFT_DISCARD }}</BaseButton>
        </div>
        <WidgetDraftCard
          v-if="list.open.value === d.build" :key="list.cardOf(d).key" :card="list.cardOf(d)"
          @dismiss="list.toggle(d)" @added="list.adding()" @settled="(problem) => list.settled(d, problem)" @changed="(build) => list.changed(build)" @retried="(build) => list.changed(build)" @back="list.goBack(d)"
        />
      </li>
    </ul>
  </section>
</template>
