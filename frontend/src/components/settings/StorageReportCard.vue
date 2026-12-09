<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import StatusTag from "../common/display/StatusTag.vue"
import InfoTip from "../common/display/InfoTip.vue"
import Icon from "../icons/Icon.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import { useStorageReport } from "../../composables/settings/useStorageReport"
import { NewsroomService } from "../../services/newsroom/newsroomService"
import { groupStorage, storageFileName } from "../../utils/storage/groups"
import { errorMessage } from "../../utils/errors"
import { formatBytes } from "../../utils/format/formatters"
import {
  STORAGE_CLEAR_FAILED, STORAGE_INFO, STORAGE_LEVEL_WORDS, STORAGE_LOADING, STORAGE_NEWSROOM_ACTIONS, STORAGE_NEWSROOM_ROW, STORAGE_OTHER_NOTE, STORAGE_PEOPLE_NOTE, STORAGE_TITLE,
  storageCapLine, storageRecordsLine, storageTotalLine,
} from "../../constants/storage"
import type { StatusState } from "../../types/ui"
import type { StorageAction, StorageRow } from "../../types/storage"

// Settings · Storage & logging · What is stored: the data folder in groups (this service, one group per stack, your workspaces), largest first, one line a
// row (its name and its size; a stack's file shows its file name under the stack's words for it). What a row is, and where it can be removed, is behind its (i); a stack file's cap and record count sit beside its name. The
// files nothing describes are folded into one muted group at the end, still listed, never alarming. It reads, with one exception the owner asked for: the
// Newsroom file offers to clear its read list and its feed, through the Newsroom's own routes; every other removal stays where it already is.
const { report, error, busy, load } = useStorageReport()
const LEVEL_STATE: Record<string, StatusState> = { ok: "success", low: "warning", critical: "error", unknown: "neutral" }
const groups = computed(() => (report.value ? groupStorage(report.value) : []))
const showOther = ref(false)
const groupNote = (id: string): string => (id === "people" ? STORAGE_PEOPLE_NOTE : id === "other" ? STORAGE_OTHER_NOTE : "")
function meta(r: StorageRow): string {
  const parts: string[] = []
  if (r.cap_bytes) parts.push(storageCapLine(formatBytes(r.cap_bytes)))
  if (r.records) parts.push(storageRecordsLine(r.records))
  return parts.join(" · ")
}
// The Newsroom's file is the one row with buttons: its read list and its feed are look-back data the owner may empty. Each asks once, then the sizes reload.
const asking = ref<StorageAction["id"] | null>(null)
const clearing = ref(false)
const cleared = ref<Partial<Record<StorageAction["id"], number>>>({})
const clearError = ref("")
const RUN: Record<StorageAction["id"], () => Promise<number>> = {
  "read-list": () => NewsroomService.clearReadToday(),
  feed: () => NewsroomService.clear({ scope: "all" }),
}
const askingAction = computed(() => STORAGE_NEWSROOM_ACTIONS.find((a) => a.id === asking.value))
async function runAction(a: StorageAction): Promise<void> {
  clearing.value = true
  clearError.value = ""
  try {
    cleared.value = { ...cleared.value, [a.id]: await RUN[a.id]() }
    asking.value = null
    await load()
  } catch (err) {
    clearError.value = errorMessage(err, STORAGE_CLEAR_FAILED)
  } finally {
    clearing.value = false
  }
}
onMounted(load)
</script>

<template>
  <Panel :title="STORAGE_TITLE" :info="STORAGE_INFO">
    <div class="flex flex-col gap-5" data-test="storage-report">
      <ErrorState v-if="error && !report" title="The data folder could not be measured" :cause="error" next="Check that the server is running, then retry.">
        <template #action><BaseButton variant="secondary" icon="refresh" class-name="max-sm:!h-11" @click="load">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="!report" :label="STORAGE_LOADING" />
      <template v-else>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <StatusTag :state="LEVEL_STATE[report.level] ?? 'neutral'" :label="STORAGE_LEVEL_WORDS[report.level] ?? report.level" data-test="storage-level" />
          <span class="text-[length:var(--text-small)] text-secondary" data-test="storage-total">{{ storageTotalLine(formatBytes(report.total), formatBytes(report.free), formatBytes(report.size)) }}</span>
          <BaseButton variant="ghost" size="sm" icon="refresh" class-name="ml-auto max-sm:!h-11" :disabled="busy" data-test="storage-refresh" @click="load">Refresh</BaseButton>
        </div>
        <section v-for="g in groups" :key="g.id" class="flex min-w-0 flex-col" :data-test="`storage-group-${g.id}`">
          <component
            :is="g.other ? 'button' : 'div'"
            :type="g.other ? 'button' : undefined"
            :aria-expanded="g.other ? showOther : undefined"
            :class="['flex min-h-9 items-center gap-2 border-b border-hairline pb-1.5 text-left', g.other ? 'max-sm:min-h-11 hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring' : '']"
            @click="g.other && (showOther = !showOther)"
          >
            <Icon v-if="g.other" name="chevron-right" size="xs" :class="['flex-none text-muted transition-transform', showOther ? 'rotate-90' : '']" />
            <span :class="['font-mono text-[length:var(--text-small)] uppercase tracking-[0.04em]', g.other ? 'text-muted' : 'text-primary']">{{ g.label }}<template v-if="g.other"> ({{ g.rows.length }})</template></span>
            <InfoTip v-if="groupNote(g.id) && !g.other" :text="groupNote(g.id)" :label="`About ${g.label}`" />
            <span class="ml-auto flex-none whitespace-nowrap font-mono tabular-nums text-[length:var(--text-small)] text-secondary">{{ formatBytes(g.bytes) }}</span>
          </component>
          <p v-if="g.other && showOther" class="m-0 py-2 text-[length:var(--text-small)] text-muted">{{ groupNote(g.id) }}</p>
          <ul v-if="!g.other || showOther" class="m-0 flex list-none flex-col divide-y divide-hairline/60 p-0">
            <li v-for="r in g.rows" :key="r.id" class="flex flex-col gap-1.5 py-1.5" :data-test="`storage-row-${r.id}`">
              <span class="flex min-h-7 items-center gap-2">
                <span class="flex min-w-0 flex-col">
                  <span :class="['break-words', g.other ? 'text-muted' : 'text-primary']">{{ r.title }}</span>
                  <span v-if="storageFileName(r)" class="break-all font-mono text-[length:var(--text-micro)] text-muted" data-test="storage-file">{{ storageFileName(r) }}</span>
                </span>
                <span v-if="meta(r)" class="text-[length:var(--text-small)] text-muted">{{ meta(r) }}</span>
                <InfoTip v-if="r.clean" :text="r.clean" :label="`Where to remove ${r.title}`" data-test="storage-clean" />
                <span class="ml-auto flex-none whitespace-nowrap font-mono tabular-nums text-[length:var(--text-small)] text-secondary">{{ formatBytes(r.bytes) }}</span>
              </span>
              <span v-if="r.id === STORAGE_NEWSROOM_ROW" class="flex flex-col items-start gap-1.5">
                <span class="flex flex-wrap gap-2">
                  <BaseButton
                    v-for="a in STORAGE_NEWSROOM_ACTIONS" :key="a.id" variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="clearing"
                    :data-test="`storage-clear-${a.id}`" @click="asking = a.id"
                  >{{ a.label }}</BaseButton>
                </span>
                <span v-if="askingAction" class="flex flex-col items-start gap-1.5">
                  <span class="text-[length:var(--text-small)] text-secondary">{{ askingAction.ask }}</span>
                  <span class="flex gap-2">
                    <BaseButton variant="danger" size="sm" class-name="max-sm:!h-11" :disabled="clearing" :data-test="`storage-clear-${askingAction.id}-confirm`" @click="runAction(askingAction)">{{ askingAction.confirm }}</BaseButton>
                    <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="clearing" @click="asking = null">Cancel</BaseButton>
                  </span>
                </span>
                <template v-for="a in STORAGE_NEWSROOM_ACTIONS" :key="a.id">
                  <span v-if="cleared[a.id] !== undefined && asking !== a.id" role="status" class="text-[length:var(--text-small)] text-secondary" :data-test="`storage-clear-${a.id}-done`">{{ a.done(cleared[a.id] ?? 0) }}</span>
                </template>
                <span v-if="clearError" role="alert" class="text-[length:var(--text-small)] text-state-error">{{ clearError }}</span>
              </span>
            </li>
          </ul>
        </section>
        <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
      </template>
    </div>
  </Panel>
</template>
