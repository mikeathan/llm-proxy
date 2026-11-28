<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import StatusTag from "../common/display/StatusTag.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import { useStorageReport } from "../../composables/settings/useStorageReport"
import { NewsroomService } from "../../services/newsroom/newsroomService"
import { errorMessage } from "../../utils/errors"
import { formatBytes } from "../../utils/format/formatters"
import {
  STORAGE_CLEAR_FAILED, STORAGE_INTRO, STORAGE_LEVEL_WORDS, STORAGE_LOADING, STORAGE_NEWSROOM_ACTIONS, STORAGE_NEWSROOM_ROW, STORAGE_NOT_DESCRIBED, STORAGE_STACK, STORAGE_TITLE, storageCapLine, storageRecordsLine,
  storageTotalLine,
} from "../../constants/storage"
import type { StatusState } from "../../types/ui"
import type { StorageAction, StorageRow } from "../../types/storage"

// Settings · Storage & logging · What is stored: one row per kind of store in the data folder, largest first, each with its size and where it
// can be removed; a stack's file says what the stack keeps it to; anything the service does not recognise is listed under its own name. The
// workspace folders are people's own work, so only their size is shown. It reads, with one exception the owner asked for: the Newsroom file offers to
// clear its read list and its feed (below), through the Newsroom's own routes; every other removal stays where it already is.
const { report, error, busy, load } = useStorageReport()
const LEVEL_STATE: Record<string, StatusState> = { ok: "success", low: "warning", critical: "error", unknown: "neutral" }
const rows = computed<StorageRow[]>(() => [...(report.value?.rows ?? []), ...(report.value?.workspaces ? [report.value.workspaces] : [])])
function detail(r: StorageRow): string {
  const parts: string[] = []
  if (r.owner !== "core" && r.owner !== "people" && r.described) parts.push(STORAGE_STACK)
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
  <Panel :title="STORAGE_TITLE">
    <div class="flex flex-col gap-3" data-test="storage-report">
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ STORAGE_INTRO }}</p>
      <ErrorState v-if="error && !report" title="The data folder could not be measured" :cause="error" next="Check that the server is running, then retry.">
        <template #action><BaseButton variant="secondary" icon="refresh" class-name="max-sm:!h-11" @click="load">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="!report" :label="STORAGE_LOADING" />
      <template v-else>
        <div class="flex flex-wrap items-center gap-3">
          <StatusTag :state="LEVEL_STATE[report.level] ?? 'neutral'" :label="STORAGE_LEVEL_WORDS[report.level] ?? report.level" data-test="storage-level" />
          <span class="text-[length:var(--text-small)] text-secondary" data-test="storage-total">{{ storageTotalLine(formatBytes(report.total), formatBytes(report.free), formatBytes(report.size)) }}</span>
          <BaseButton variant="ghost" size="sm" icon="refresh" class-name="max-sm:!h-11" :disabled="busy" data-test="storage-refresh" @click="load">Refresh</BaseButton>
        </div>
        <ul class="m-0 flex list-none flex-col divide-y divide-hairline p-0">
          <li v-for="r in rows" :key="r.id" class="flex flex-col gap-0.5 py-2" :data-test="`storage-row-${r.id}`">
            <span class="flex flex-wrap items-baseline justify-between gap-2">
              <span class="min-w-0 break-words text-primary">{{ r.title }}</span>
              <span class="font-mono tabular-nums text-[length:var(--text-small)] text-secondary">{{ formatBytes(r.bytes) }}</span>
            </span>
            <span v-if="!r.described" class="text-[length:var(--text-small)] text-state-running" data-test="storage-unknown">{{ STORAGE_NOT_DESCRIBED }}</span>
            <span v-if="detail(r)" class="text-[length:var(--text-small)] text-muted">{{ detail(r) }}</span>
            <span v-if="r.clean" class="text-[length:var(--text-small)] text-muted" data-test="storage-clean">{{ r.clean }}</span>
            <span v-if="r.id === STORAGE_NEWSROOM_ROW" class="flex flex-col items-start gap-1.5 pt-1">
              <span v-for="a in STORAGE_NEWSROOM_ACTIONS" :key="a.id" class="flex flex-col items-start gap-1.5">
                <BaseButton v-if="asking !== a.id" variant="secondary" size="sm" class-name="max-sm:!h-11" :disabled="clearing" :data-test="`storage-clear-${a.id}`" @click="asking = a.id">{{ a.label }}</BaseButton>
                <template v-else>
                  <span class="text-[length:var(--text-small)] text-muted">{{ a.ask }}</span>
                  <span class="flex gap-2">
                    <BaseButton variant="danger" size="sm" class-name="max-sm:!h-11" :disabled="clearing" :data-test="`storage-clear-${a.id}-confirm`" @click="runAction(a)">{{ a.confirm }}</BaseButton>
                    <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="clearing" @click="asking = null">Cancel</BaseButton>
                  </span>
                </template>
                <span v-if="cleared[a.id] !== undefined && asking !== a.id" role="status" class="text-[length:var(--text-small)] text-secondary" :data-test="`storage-clear-${a.id}-done`">{{ a.done(cleared[a.id] ?? 0) }}</span>
              </span>
              <span v-if="clearError" role="alert" class="text-[length:var(--text-small)] text-state-error">{{ clearError }}</span>
            </span>
          </li>
        </ul>
        <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
      </template>
    </div>
  </Panel>
</template>
