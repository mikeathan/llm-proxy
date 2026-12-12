<script setup lang="ts">
import { computed } from "vue"
import Panel from "../common/layout/Panel.vue"
import ReminderRow from "./ReminderRow.vue"
import FollowUpRow from "./FollowUpRow.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import { toReminders } from "../../router/routes"
import { useReminders } from "../../composables/reminders/useReminders"
import { useFollowUps } from "../../composables/reminders/useFollowUps"
import { upcomingAgenda } from "../../utils/reminders/agenda"
import { RECENT_REMINDERS_SHOWN, REMINDER_EXAMPLE, RELOAD_HINT } from "../../constants/reminders"

// Dashboard · Reminders: what is coming up (reminders and the assistant's own follow-ups, soonest first), and what happened to the last few
// reminders (sent, missed while the service was off, or failed to deliver). It shows and links; the page changes things (ADR-0064).

const { reminders, loading, error } = useReminders()
// A follow-up read that fails leaves none to show; the reminders' own error is the one reported.
const followUps = useFollowUps()

const upcoming = computed(() => upcomingAgenda(reminders.value.open, followUps.items.value))
const recent = computed(() => reminders.value.recent.slice(0, RECENT_REMINDERS_SHOWN))
const empty = computed(() => !upcoming.value.length && !recent.value.length)
</script>

<template>
  <Panel title="Reminders">
    <template #actions>
      <RouterLink :to="toReminders()" class="font-mono text-[length:var(--text-small)] text-muted hover:text-primary focus-visible:outline-none focus-visible:ring-2">Manage reminders →</RouterLink>
    </template>
    <LoadingState v-if="loading" label="Loading reminders" :rows="2" />
    <ErrorState v-else-if="error" title="Reminders unavailable" :cause="error" :next="RELOAD_HINT" />
    <EmptyState v-else-if="empty" title="No reminders" :body="REMINDER_EXAMPLE" />
    <ul v-else class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Reminders">
      <li v-for="e in upcoming" :key="e.key" class="py-2 first:pt-0 last:pb-0">
        <ReminderRow v-if="e.kind === 'reminder'" :reminder="e.reminder" readonly />
        <FollowUpRow v-else :item="e.followUp" readonly />
      </li>
      <li v-for="r in recent" :key="`recent-${r.id}`" class="py-2 first:pt-0 last:pb-0">
        <ReminderRow :reminder="r" readonly />
      </li>
    </ul>
  </Panel>
</template>
