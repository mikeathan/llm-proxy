<script setup lang="ts">
import { computed, ref } from "vue"
import { useRoute } from "vue-router"
import PageHeader from "../components/common/layout/PageHeader.vue"
import Panel from "../components/common/layout/Panel.vue"
import BaseButton from "../components/common/buttons/BaseButton.vue"
import LoadingState from "../components/common/feedback/LoadingState.vue"
import EmptyState from "../components/common/feedback/EmptyState.vue"
import ErrorState from "../components/common/feedback/ErrorState.vue"
import StackTabs from "../components/stacks/StackTabs.vue"
import StackModules from "../components/stacks/StackModules.vue"
import AttentionGlance from "../components/reminders/AttentionGlance.vue"
import ReminderEditor from "../components/reminders/ReminderEditor.vue"
import ReminderRow from "../components/reminders/ReminderRow.vue"
import FollowUpRow from "../components/reminders/FollowUpRow.vue"
import Icon from "../components/icons/Icon.vue"
import GoalsPanel from "../components/reminders/GoalsPanel.vue"
import { useReminders } from "../composables/reminders/useReminders"
import { useReminderChannels } from "../composables/reminders/useReminderChannels"
import { useFollowUps } from "../composables/reminders/useFollowUps"
import { useConfirm } from "../composables/ui/useConfirm"
import { useToast } from "../composables/useToast"
import { browserTimeZone, defaultReminderTime } from "../utils/format/timezone"
import {
  FOLLOWUPS_CLEAR, FOLLOWUPS_CLEAR_CONFIRM, FOLLOWUPS_HINT, FOLLOWUPS_TITLE, REMINDER_EXAMPLE, REMINDERS_CLEAR_HISTORY, REMINDERS_CLEAR_HISTORY_CONFIRM,
  RELOAD_HINT, followUpCancelConfirm, followUpsCleared, followUpsFinished,
} from "../constants/reminders"
import { REMINDERS_LIST_LABEL, REMINDERS_TAB_LABELS } from "../constants/stacks"
import { toReminders } from "../router/routes"
import type { StackTabItem } from "../types/stacks"
import type { ReminderEdit, ReminderItem } from "../types/reminders"
import type { FollowUpItem } from "../types/followups"

// Reminders: everything the assistant has been asked to remind you of, and what
// you set here. Upcoming ones can be edited, deleted, and (repeating ones) paused
// or skipped; finished ones (sent, missed, failed) stay in the history until
// deleted, and can be rescheduled. The page is a stack's page (ADR-0068): its Modules tab is where the stack is switched on and off.
const route = useRoute()
const onModules = computed(() => route.params.tab === "modules")
const tabs: readonly StackTabItem[] = [
  { id: "reminders", label: REMINDERS_LIST_LABEL, to: toReminders() },
  { id: "modules", label: REMINDERS_TAB_LABELS.modules, to: toReminders("modules") },
]

const NEW = "new" as const

const { reminders, loading, error, actionError, saving, create, save, remove, pause, resume, skip, snooze, clearHistory } = useReminders()
const channels = useReminderChannels()
const followUps = useFollowUps()
// The assistant's follow-ups: the waiting and running ones, then the ones that ended folded under one line, with Clear finished. The
// section is there only while there is one.
const waitingFollowUps = computed(() => followUps.items.value.filter((f) => f.status === "open" || f.status === "running"))
const endedFollowUps = computed(() => followUps.items.value.filter((f) => f.status !== "open" && f.status !== "running"))
const shownFollowUps = computed(() => followUps.items.value)
const { confirm } = useConfirm()
const toast = useToast()

// Which row's form is open: a reminder id, or NEW for the "New reminder" form.
const editing = ref<number | typeof NEW | null>(null)
const empty = computed(() => !reminders.value.open.length && !reminders.value.recent.length && !shownFollowUps.value.length)

function blankReminder(): ReminderItem {
  const zone = browserTimeZone()
  return {
    id: 0, message: "", fire_at: defaultReminderTime(new Date(), zone), timezone: zone,
    connector: "", channel: "", status: "scheduled",
  }
}

function open(what: number | typeof NEW) {
  actionError.value = ""
  editing.value = what
}

async function submit(target: number | typeof NEW, edit: ReminderEdit) {
  const saved = target === NEW ? await create(edit) : await save(target, edit)
  if (!saved) return
  editing.value = null
  toast.success(target === NEW ? "Reminder created" : "Reminder saved")
}

async function askDelete(r: ReminderItem) {
  const sure = await confirm({
    title: "Delete reminder",
    message: r.status === "done" || r.status === "missed" || r.status === "failed" ? `Remove "${r.message}" from the history.` : `"${r.message}" will not be sent.`,
    type: "warning",
    confirmText: "Delete",
  })
  if (!sure) return
  if (await remove(r.id)) toast.success("Reminder deleted")
  else toast.error(actionError.value)
}

async function askClearHistory() {
  if (!(await confirm({ ...REMINDERS_CLEAR_HISTORY_CONFIRM, type: "warning" }))) return
  if (await clearHistory()) toast.success("Reminder history cleared")
  else toast.error(actionError.value)
}

// A follow-up is cancelled or deleted only after the owner confirms; the whole of the finished list goes with one confirm.
async function askCancelFollowUp(f: FollowUpItem) {
  if (await confirm({ ...followUpCancelConfirm(f.task), type: "warning" })) await followUps.cancel(f.id)
}
async function askDeleteFollowUp(f: FollowUpItem) {
  if (!(await confirm({ title: "Delete follow-up", message: `Remove "${f.task}" from the list.`, type: "warning", confirmText: "Delete" }))) return
  if (await followUps.remove(f.id)) toast.success("Follow-up deleted")
}
async function askClearFollowUps() {
  if (!(await confirm({ ...FOLLOWUPS_CLEAR_CONFIRM, type: "warning" }))) return
  const n = endedFollowUps.value.length
  if (await followUps.clearFinished()) toast.success(followUpsCleared(n))
}

// Pause, resume and skip report a refusal in the page (not a form), where the user is looking.
const act = (run: (id: number) => Promise<boolean>, r: ReminderItem) => {
  actionError.value = ""
  return run(r.id)
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader eyebrow="Assistant" title="Reminders" subtitle="Ask the assistant to set one, or add one here; edit or delete them here">
      <template v-if="!onModules" #actions>
        <BaseButton size="sm" icon="plus" :disabled="editing === NEW" @click="open(NEW)">New reminder</BaseButton>
      </template>
    </PageHeader>
    <StackTabs label="Reminders" :tabs="tabs" :active="onModules ? 'modules' : 'reminders'" />
    <StackModules v-if="onModules" stack="reminders" />

    <template v-else>

    <AttentionGlance />
    <Panel v-if="editing === NEW" title="New reminder">
      <ReminderEditor :reminder="blankReminder()" :channels="channels" :saving="saving" :error="actionError" creating @save="submit(NEW, $event)" @cancel="editing = null" />
    </Panel>

    <GoalsPanel />

    <LoadingState v-if="loading" label="Loading reminders" :rows="3" />
    <ErrorState v-else-if="error" title="Reminders unavailable" :cause="error" :next="RELOAD_HINT" />
    <EmptyState v-else-if="empty && editing !== NEW" title="No reminders" :body="REMINDER_EXAMPLE" />
    <template v-else>
      <p v-if="actionError && editing === null" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ actionError }}</p>

      <Panel v-if="reminders.open.length" title="Upcoming">
        <ul class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Upcoming reminders">
          <li v-for="r in reminders.open" :key="r.id" class="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
            <ReminderEditor v-if="editing === r.id" :reminder="r" :channels="channels" :saving="saving" :error="actionError" @save="submit(r.id, $event)" @cancel="editing = null" />
            <ReminderRow
              v-else
              :reminder="r"
              @edit="open(r.id)"
              @delete="askDelete(r)"
              @pause="act(pause, r)"
              @resume="act(resume, r)"
              @skip="act(skip, r)"
              @snooze="(minutes: number) => act((id) => snooze(id, minutes), r)"
            />
          </li>
        </ul>
      </Panel>

      <Panel v-if="shownFollowUps.length" :title="FOLLOWUPS_TITLE" data-test="followups">
        <template v-if="endedFollowUps.length" #actions>
          <BaseButton variant="ghost" size="sm" icon="trash" :disabled="!!followUps.busy.value" data-test="followups-clear" @click="askClearFollowUps">{{ FOLLOWUPS_CLEAR }}</BaseButton>
        </template>
        <p class="m-0 mb-3 text-[length:var(--text-small)] text-muted">{{ FOLLOWUPS_HINT }}</p>
        <p v-if="followUps.actionError.value" role="alert" class="m-0 mb-2 text-[length:var(--text-small)] text-state-error">{{ followUps.actionError.value }}</p>
        <ul v-if="waitingFollowUps.length" class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Waiting follow-ups">
          <li v-for="f in waitingFollowUps" :key="f.id" class="py-3 first:pt-0 last:pb-0">
            <FollowUpRow :item="f" :busy="followUps.busy.value === f.id" @cancel="askCancelFollowUp(f)" @snooze="(minutes: number) => followUps.snooze(f.id, minutes)" />
          </li>
        </ul>
        <details v-if="endedFollowUps.length" class="group" :class="waitingFollowUps.length ? 'mt-3' : ''" :open="!waitingFollowUps.length" data-test="followups-finished">
          <summary class="flex min-h-8 cursor-pointer list-none items-center gap-2 rounded-[var(--radius-sm)] text-[length:var(--text-small)] font-medium text-secondary hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 [&::-webkit-details-marker]:hidden">
            <Icon name="chevron-right" size="sm" class-name="flex-none text-faint transition-transform duration-fast group-open:rotate-90" />
            {{ followUpsFinished(endedFollowUps.length) }}
          </summary>
          <ul class="m-0 mt-2 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Finished follow-ups">
            <li v-for="f in endedFollowUps" :key="f.id" class="py-3 last:pb-0">
              <FollowUpRow :item="f" :busy="followUps.busy.value === f.id" @delete="askDeleteFollowUp(f)" />
            </li>
          </ul>
        </details>
      </Panel>

      <Panel v-if="reminders.recent.length" title="History">
        <template #actions>
          <BaseButton variant="ghost" size="sm" icon="trash" :disabled="saving" data-test="reminders-clear-history" @click="askClearHistory">{{ REMINDERS_CLEAR_HISTORY }}</BaseButton>
        </template>
        <ul class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Past reminders">
          <li v-for="r in reminders.recent" :key="r.id" class="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
            <ReminderEditor v-if="editing === r.id" :reminder="r" :channels="channels" :saving="saving" :error="actionError" reschedule @save="submit(r.id, $event)" @cancel="editing = null" />
            <ReminderRow v-else :reminder="r" @reschedule="open(r.id)" @delete="askDelete(r)" />
          </li>
        </ul>
      </Panel>
    </template>
    </template>
  </div>
</template>
