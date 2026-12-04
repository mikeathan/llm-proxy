<script setup lang="ts">
import { computed, inject, ref, toRef } from "vue"
import { SourcesService } from "../../../services/agents/sourcesService"
import PanelPieces from "../../panels/PanelPieces.vue"
import PanelActions from "../../panels/PanelActions.vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { usePanelView } from "../../../composables/panels/usePanelView"
import { usePanelCards } from "../../../composables/panels/usePanelCards"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { PanelsService } from "../../../services/agents/panelsService"
import { useConfirm } from "../../../composables/ui/useConfirm"
import { useToast } from "../../../composables/useToast"
import { refreshOf, withRefresh, panelCardId, isFailing, fixPanelPrompt } from "../../../domain/panels"
import { useAskPanel } from "../../../composables/ui/useAskPanel"
import { useLastWorkspace } from "../../../composables/ui/useLastWorkspace"
import { formatRelativeTime, formatAbsoluteTime } from "../../../utils/format/time"
import { errorMessage } from "../../../utils/errors"
import { DASHBOARD_PANEL_ACTIONS } from "../../../constants/dashboard"
import {
  PANEL_DELETE, PANEL_FIX, PANEL_FIX_HINT, PANEL_REFRESH_CHOICES, PANEL_REFRESH_LABEL, PANEL_REFRESH_NOW, PANEL_REMOVE_MESSAGE, PANEL_SAVE_SETTINGS, PANEL_SETTINGS, PANEL_SETTINGS_HINT,
  panelRemoveTitle,
} from "../../../constants/panels"
import type { ColumnShow, PanelRefresh } from "../../../types/panels"

// Dashboard card · a panel the owner saved (from the chat or the Agents page). It only reads: each piece is a tool or an HTTP source called
// with the arguments saved with the passphrase, and what comes back is shown as text. Its buttons, if any, run only when pressed (PanelActions). Its footer says when it was read and how often, with
// Refresh and Settings: how often it reads, and Delete, which removes the panel and its card from every board. Saving either asks for the
// passphrase, like every panel change. A narrow card (a single reading) keeps its footer to one line: when it was read, and Refresh and
// Settings as named icons.
const props = defineProps<{ panelId: string }>()
const { view, state, problem, refreshing, refresh } = usePanelView(toRef(props, "panelId"))
const { panels, load: loadPanels } = usePanelCards()
const actions = inject(DASHBOARD_PANEL_ACTIONS, null)
const { confirm } = useConfirm()
const toast = useToast()
const cardSize = useCardSize()
const narrow = computed(() => cardSize.value === "xs")

// Fix is in the settings, beside Delete, so the card's face stays as it is: it appears only when a piece shows a problem, and it puts a sentence
// in the assistant's message box (the owner presses send). A reading kept for a quiet sensor is not a problem, and nothing asks without a workspace.
const { ask } = useAskPanel()
const { lastWorkspace } = useLastWorkspace()

const def = computed(() => panels.value.find((p) => p.id === props.panelId) ?? null)
const open = ref(false)
const choice = ref<PanelRefresh>("manual")
const busy = ref(false)
const choiceKey = (r: PanelRefresh) => String(r)

const every = computed(() => (view.value ? PANEL_REFRESH_CHOICES.find((c) => c.value === refreshOf(view.value!))?.label ?? "" : ""))
function toggleSettings() {
  open.value = !open.value
  if (open.value && def.value) choice.value = refreshOf(def.value)
}
async function saveRefresh() {
  if (!def.value) return
  busy.value = true
  try {
    await PanelsService.change(withRefresh(def.value, choice.value))
    await (actions?.reloadPanels() ?? loadPanels())
    await refresh()
    open.value = false
  } catch (err) {
    toast.error(errorMessage(err, "The setting was not saved."))
  } finally {
    busy.value = false
  }
}
// "Show as" on a table column saves the conversion on the source's own value (so the assistant reads it the same way), then reads the card again.
async function showAs({ show, id }: { show: ColumnShow; id: string }) {
  if (id === show.current) return
  try {
    await SourcesService.showAs({ source: show.source, read: show.read, field: show.field, show: id })
    await refresh()
  } catch (err) {
    toast.error(errorMessage(err, "The setting was not saved."))
    await refresh()
  }
}
const canFix = computed(() => !!def.value && !!view.value && isFailing(view.value) && !!lastWorkspace.value)
function fix() {
  if (!def.value) return
  ask(fixPanelPrompt(def.value))
  open.value = false
}
async function deletePanel() {
  const title = def.value?.title ?? view.value?.title ?? props.panelId
  if (!(await confirm({ title: panelRemoveTitle(title), message: PANEL_REMOVE_MESSAGE, type: "warning", confirmText: PANEL_DELETE }))) return
  busy.value = true
  try {
    await PanelsService.remove(props.panelId)
    actions?.removeEverywhere(panelCardId(props.panelId))
    await (actions?.reloadPanels() ?? loadPanels())
    toast.success(`${title} is deleted`)
  } catch (err) {
    toast.error(errorMessage(err, "The panel was not deleted."))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-2" data-test="panel-card" :data-state="state">
    <LoadingState v-if="state === 'loading'" label="Reading the panel" :rows="2" />
    <template v-else-if="state === 'removed'">
      <p class="m-0 text-muted">This panel was deleted.</p>
      <div><BaseButton v-if="actions" variant="ghost" size="sm" data-test="panel-card-drop" @click="actions.removeEverywhere(panelCardId(panelId))">Take the card off</BaseButton></div>
    </template>
    <p v-else-if="state === 'failed' && !view" class="m-0 text-state-error break-words" role="alert">{{ problem }}</p>
    <template v-if="view">
      <p v-if="state === 'failed'" class="m-0 text-[length:var(--text-small)] text-state-error break-words" role="alert">{{ problem }}</p>
      <PanelPieces :pieces="view.pieces" @show-as="showAs" />
      <PanelActions v-if="view.actions?.length" :panel-id="panelId" :actions="view.actions" @pressed="refresh" />
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1 border-t border-hairline pt-2 text-[length:var(--text-small)] text-muted" data-test="panel-card-footer">
        <span :title="formatAbsoluteTime(view.fetched_at)">Updated {{ formatRelativeTime(view.fetched_at) }}</span>
        <span v-if="every && !narrow" aria-hidden="true">·</span>
        <span v-if="every && !narrow">{{ every }}</span>
        <span class="ml-auto flex gap-1">
          <BaseButton variant="ghost" size="sm" :icon="narrow ? 'refresh' : undefined" :icon-only="narrow" :label="PANEL_REFRESH_NOW" :loading="refreshing" :disabled="busy" data-test="panel-card-refresh" @click="refresh">{{ PANEL_REFRESH_NOW }}</BaseButton>
          <BaseButton variant="ghost" size="sm" :icon="narrow ? 'nav-settings' : undefined" :icon-only="narrow" :label="PANEL_SETTINGS" :aria-expanded="open" :disabled="!def" data-test="panel-card-settings" @click="toggleSettings">{{ PANEL_SETTINGS }}</BaseButton>
        </span>
      </div>
      <form v-if="open && def" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-canvas p-3" data-test="panel-card-settings-form" @submit.prevent="saveRefresh">
        <label class="flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-secondary">
          {{ PANEL_REFRESH_LABEL }}
          <select v-model="choice" class="form-control w-auto" data-test="panel-card-refresh-choice">
            <option v-for="c in PANEL_REFRESH_CHOICES" :key="choiceKey(c.value)" :value="c.value">{{ c.label }}</option>
          </select>
        </label>
        <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ PANEL_SETTINGS_HINT }}</p>
        <p v-if="canFix" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="panel-card-fix-hint">{{ PANEL_FIX_HINT }}</p>
        <div class="flex flex-wrap gap-2">
          <BaseButton type="submit" variant="primary" size="sm" :loading="busy" data-test="panel-card-save">{{ PANEL_SAVE_SETTINGS }}</BaseButton>
          <BaseButton v-if="canFix" variant="secondary" size="sm" :disabled="busy" data-test="panel-card-fix" @click="fix">{{ PANEL_FIX }}</BaseButton>
          <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="panel-card-delete" @click="deletePanel">{{ PANEL_DELETE }}</BaseButton>
        </div>
      </form>
    </template>
  </div>
</template>
