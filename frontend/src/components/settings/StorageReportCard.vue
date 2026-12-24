<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import StatusTag from "../common/display/StatusTag.vue"
import FactChip from "../common/display/FactChip.vue"
import ItemRow from "../common/display/ItemRow.vue"
import ShareBar from "../common/display/ShareBar.vue"
import InfoTip from "../common/display/InfoTip.vue"
import Icon from "../icons/Icon.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import { useStorageReport } from "../../composables/settings/useStorageReport"
import { NewsroomService } from "../../services/newsroom/newsroomService"
import { groupStorage, splitRows, storageFileName, storageIcon } from "../../utils/storage/groups"
import { errorMessage } from "../../utils/errors"
import { formatBytes } from "../../utils/format/formatters"
import {
  STORAGE_CLEAR_FAILED, STORAGE_FEWER, STORAGE_GROUP_ICONS, STORAGE_INFO, STORAGE_LEVEL_WORDS, STORAGE_LOADING, STORAGE_NEWSROOM_ACTIONS, STORAGE_NEWSROOM_ROW, STORAGE_OTHER_NOTE, STORAGE_PEOPLE_NOTE, STORAGE_TITLE,
  storageCapLine, storageMoreLabel, storageRecordsLine, storageTotalLine,
} from "../../constants/storage"
import { dataColour } from "../../constants/dataColours"
import type { SharePart, StatusState } from "../../types/ui"
import type { StorageAction, StorageGroup, StorageRow } from "../../types/storage"

// Settings · Storage & logging · What is stored: one bar of who keeps how much, then a card for each owner (this service, one per stack, your workspaces) in
// the hue it has in the bar. A row shows a picture of its kind, its name and its size, largest first; a stack's file shows its file name under the stack's words
// for it, and a long card shows its largest rows first. What a row is, and where it can be removed, is behind its (i); a stack file's cap and record count sit beside its name. The
// files nothing describes are folded into one muted group at the end, still listed, never alarming. It reads, with one exception the owner asked for: the
// Newsroom file offers to clear its read list and its feed, through the Newsroom's own routes; every other removal stays where it already is.
const { report, error, busy, load } = useStorageReport()
const LEVEL_STATE: Record<string, StatusState> = { ok: "success", low: "warning", critical: "error", unknown: "neutral" }
const groups = computed(() => (report.value ? groupStorage(report.value) : []).map((g) => {
  const { first, rest } = splitRows(g.rows, (r) => r.id === STORAGE_NEWSROOM_ROW)
  return { ...g, first, rest, restBytes: rest.reduce((n, r) => n + r.bytes, 0) }
}))
const parts = computed<SharePart[]>(() => groups.value.map((g) => ({ id: g.id, label: g.label, value: g.bytes, colour: g.colour })))
// The groups that show all their rows: a long one shows its largest, and the files nothing describes start closed.
const open = ref(new Set<string>())
const toggle = (id: string) => {
  const next = new Set(open.value)
  if (!next.delete(id)) next.add(id)
  open.value = next
}
const rowsOf = (g: StorageGroup & { first: StorageRow[] }) => (g.other || open.value.has(g.id) ? g.rows : g.first)
const groupNote = (id: string): string => (id === "people" ? STORAGE_PEOPLE_NOTE : id === "other" ? STORAGE_OTHER_NOTE : "")
function facts(r: StorageRow): string[] {
  const parts: string[] = []
  if (r.cap_bytes) parts.push(storageCapLine(formatBytes(r.cap_bytes)))
  if (r.records) parts.push(storageRecordsLine(r.records))
  return parts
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
        <template #action><BaseButton variant="secondary" icon="refresh" @click="load">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="!report" :label="STORAGE_LOADING" />
      <template v-else>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <StatusTag :state="LEVEL_STATE[report.level] ?? 'neutral'" :label="STORAGE_LEVEL_WORDS[report.level] ?? report.level" data-test="storage-level" />
          <span class="text-[length:var(--text-small)] text-secondary" data-test="storage-total">{{ storageTotalLine(formatBytes(report.total), formatBytes(report.free), formatBytes(report.size)) }}</span>
          <BaseButton variant="ghost" size="sm" icon="refresh" class-name="ml-auto" :disabled="busy" data-test="storage-refresh" @click="load">Refresh</BaseButton>
        </div>
        <div class="flex flex-col gap-2.5">
          <ShareBar :parts="parts" />
          <ul class="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0" aria-label="Who keeps how much" data-test="storage-legend">
            <li v-for="g in groups" :key="g.id" class="flex items-center gap-1.5 text-[length:var(--text-small)] text-secondary">
              <span aria-hidden="true" :class="['h-2.5 w-2.5 flex-none rounded-full', dataColour(g.colour).fill]"></span>{{ g.label }}<span class="font-mono tabular-nums text-muted">{{ formatBytes(g.bytes) }}</span>
            </li>
          </ul>
        </div>
        <!-- Columns, not a grid: the cards differ much in height, and a grid would leave holes beside the long ones. -->
        <div class="-mb-3 gap-3 lg:columns-2">
          <section
            v-for="g in groups" :key="g.id" :data-test="`storage-group-${g.id}`"
            :class="['mb-3 flex min-w-0 break-inside-avoid flex-col rounded-[var(--radius-md)] border border-hairline bg-canvas px-3 py-2', g.other ? '[column-span:all] lg:mt-3' : '']"
          >
            <component
              :is="g.other ? 'button' : 'div'"
              :type="g.other ? 'button' : undefined"
              :aria-expanded="g.other ? open.has(g.id) : undefined"
              :class="['flex min-h-9 items-center gap-2 text-left', g.other ? 'max-sm:min-h-11 hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring' : '']"
              @click="g.other && toggle(g.id)"
            >
              <Icon v-if="g.other" name="chevron-right" size="xs" :class-name="['flex-none text-muted transition-transform', open.has(g.id) ? 'rotate-90' : ''].join(' ')" />
              <Icon v-else :name="STORAGE_GROUP_ICONS[g.id] ?? 'nav-stacks'" size="sm" class-name="flex-none text-muted" />
              <span :class="['font-medium', g.other ? 'text-muted' : 'text-primary']">{{ g.label }}<template v-if="g.other"> ({{ g.rows.length }})</template></span>
              <InfoTip v-if="groupNote(g.id) && !g.other" :text="groupNote(g.id)" :label="`About ${g.label}`" />
              <span class="ml-auto flex-none whitespace-nowrap font-mono text-[length:var(--text-small)] font-medium tabular-nums text-primary">{{ formatBytes(g.bytes) }}</span>
            </component>
            <p v-if="g.other && open.has(g.id)" class="m-0 py-2 text-[length:var(--text-small)] text-muted">{{ groupNote(g.id) }}</p>
            <ul v-if="!g.other || open.has(g.id)" class="m-0 flex list-none flex-col divide-y divide-hairline/60 p-0">
              <ItemRow
                v-for="r in rowsOf(g)" :key="r.id" :title="r.title" :subtitle="storageFileName(r)" :icon="storageIcon(r)" :colour="g.colour" :trailing="formatBytes(r.bytes)" :quiet="g.other"
                :data-test="`storage-row-${r.id}`"
              >
                <template #facts>
                  <FactChip v-for="f in facts(r)" :key="f" :label="f" />
                  <InfoTip v-if="r.clean" :text="r.clean" :label="`Where to remove ${r.title}`" data-test="storage-clean" />
                </template>
                <template v-if="r.id === STORAGE_NEWSROOM_ROW" #below>
              <span class="flex flex-col items-start gap-1.5">
                <span class="flex flex-wrap gap-2">
                  <BaseButton
                    v-for="a in STORAGE_NEWSROOM_ACTIONS" :key="a.id" variant="ghost" size="sm" :disabled="clearing"
                    :data-test="`storage-clear-${a.id}`" @click="asking = a.id"
                  >{{ a.label }}</BaseButton>
                </span>
                <span v-if="askingAction" class="flex flex-col items-start gap-1.5">
                  <span class="text-[length:var(--text-small)] text-secondary">{{ askingAction.ask }}</span>
                  <span class="flex gap-2">
                    <BaseButton variant="danger" size="sm" :disabled="clearing" :data-test="`storage-clear-${askingAction.id}-confirm`" @click="runAction(askingAction)">{{ askingAction.confirm }}</BaseButton>
                    <BaseButton variant="ghost" size="sm" :disabled="clearing" @click="asking = null">Cancel</BaseButton>
                  </span>
                </span>
                <template v-for="a in STORAGE_NEWSROOM_ACTIONS" :key="a.id">
                  <span v-if="cleared[a.id] !== undefined && asking !== a.id" role="status" class="text-[length:var(--text-small)] text-secondary" :data-test="`storage-clear-${a.id}-done`">{{ a.done(cleared[a.id] ?? 0) }}</span>
                </template>
                <span v-if="clearError" role="alert" class="text-[length:var(--text-small)] text-state-error">{{ clearError }}</span>
              </span>
                </template>
              </ItemRow>
            </ul>
            <BaseButton v-if="!g.other && g.rest.length" variant="ghost" size="sm" class-name="self-start" :aria-expanded="open.has(g.id)" :data-test="`storage-more-${g.id}`" @click="toggle(g.id)">
              {{ open.has(g.id) ? STORAGE_FEWER : storageMoreLabel(g.rest.length, formatBytes(g.restBytes)) }}
            </BaseButton>
          </section>
        </div>
        <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
      </template>
    </div>
  </Panel>
</template>
