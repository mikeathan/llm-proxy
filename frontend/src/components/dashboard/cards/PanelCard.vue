<script setup lang="ts">
import { useWidgetMemory } from "../../../composables/panels/useWidgetMemory"
import { computed, inject, ref, toRef, watch } from "vue"
import PanelPieces from "../../panels/PanelPieces.vue"
import WidgetBody from "../../panels/WidgetBody.vue"
import WidgetCardFoot from "./WidgetCardFoot.vue"
import PanelChoices from "../../panels/PanelChoices.vue"
import PanelActions from "../../panels/PanelActions.vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { usePanelView } from "../../../composables/panels/usePanelView"
import { usePanelCards } from "../../../composables/panels/usePanelCards"
import { useCardSize } from "../../../composables/dashboard/useCardSize"
import { PanelsService } from "../../../services/agents/panelsService"
import { useUndoOffer } from "../../../composables/agents/useUndoOffer"
import PieceWatch from "../../panels/PieceWatch.vue"
import { useToast } from "../../../composables/useToast"
import { refreshOf, refreshLabel, withRefresh, panelCardId, isFailing, fixPanelPrompt } from "../../../domain/panels"
import { useAskPanel } from "../../../composables/ui/useAskPanel"
import { useLastWorkspace } from "../../../composables/ui/useLastWorkspace"
import { formatRelativeTime, formatAbsoluteTime } from "../../../utils/format/time"
import { errorMessage } from "../../../utils/errors"
import { DASHBOARD_CARD_ARRANGE, DASHBOARD_PANEL_ACTIONS } from "../../../constants/dashboard"
import { useConfirm } from "../../../composables/ui/useConfirm"
import {
  LAST_PIECE_CONFIRM, PANEL_DELETE, PANEL_FIX, PANEL_FIX_HINT, PANEL_REFRESH_CHOICES, PANEL_REFRESH_LABEL, PANEL_REFRESH_NOW, PANEL_SAVE_SETTINGS, PANEL_SETTINGS, PANEL_SETTINGS_HINT, PANEL_SETTINGS_SAVED, PIECE_REMOVE_FAILED, panelDeleted, pieceRemoved,
} from "../../../constants/panels"
import { WIDGET_CHANGE, WIDGET_NOTE_READS, WIDGET_SETTINGS_HINT, WIDGET_START_AGAIN, widgetChangePrompt, widgetReadingProblem } from "../../../constants/widgets"
import { readingsFor } from "../../../domain/widgets"
import { pickedPieces, withoutUnusedChoices } from "../../../domain/panelChoices"
import type { PanelRefresh } from "../../../types/panels"

// Dashboard card · a panel the owner saved (from the chat or the Agents page). It only reads: each piece is a tool or an HTTP source called
// with the arguments saved with the passphrase, and what comes back is shown as text. Its buttons, if any, run only when pressed (PanelActions). Its footer says when it was read and how often, with
// Refresh and Settings: how often it reads, and Delete, which removes the panel and its card from every board. Saving either asks for the
// passphrase, like every panel change. A narrow card (a single reading) keeps its footer to one line: when it was read, and Refresh and
// Settings as named icons.
const props = defineProps<{ panelId: string }>()
const { view, state, problem, refreshing, picks, picking, pick, load, refresh } = usePanelView(toRef(props, "panelId"))
const { panels, load: loadPanels } = usePanelCards()
const actions = inject(DASHBOARD_PANEL_ACTIONS, null)
const undo = useUndoOffer()
const toast = useToast()
const cardSize = useCardSize()
const arrange = inject(DASHBOARD_CARD_ARRANGE, ref(false))
const { confirm } = useConfirm()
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

const labelOf = (r: PanelRefresh) => PANEL_REFRESH_CHOICES.find((c) => c.value === r)?.label ?? (r === "manual" ? "" : refreshLabel(r))
const every = computed(() => (view.value ? labelOf(refreshOf(view.value)) : ""))
// The presets, plus the period the panel has now when it is none of them (the assistant may have drafted 2 minutes): saving never changes it unasked.
const choices = computed(() => {
  const now = def.value ? refreshOf(def.value) : null
  if (now === null || PANEL_REFRESH_CHOICES.some((c) => c.value === now)) return PANEL_REFRESH_CHOICES
  return [...PANEL_REFRESH_CHOICES, { value: now, label: labelOf(now) }].sort((a, b) => (a.value === "manual" ? -1 : b.value === "manual" ? 1 : Number(a.value) - Number(b.value)))
})
function toggleSettings() {
  open.value = !open.value
  if (open.value && def.value) choice.value = refreshOf(def.value)
}
// A change to the panel (its refresh, or deleting it) says so in a notice with Undo; the Undo puts the panel back as it was (the card too, where it was).
const reloadAll = async () => {
  await (actions?.reloadPanels() ?? loadPanels())
  await refresh()
}
async function saveRefresh() {
  const current = def.value
  if (!current) return
  busy.value = true
  try {
    await undo.around("panel", current.id, async () => {
      try {
        await PanelsService.change(withRefresh(current, choice.value))
        await reloadAll()
        open.value = false
        return true
      } catch (err) {
        toast.error(errorMessage(err, "The setting was not saved."))
        return false
      }
    }, PANEL_SETTINGS_SAVED, reloadAll)
  } finally {
    busy.value = false
  }
}
// Remove one part (the board in Edit): the saved panel without that piece, at once, with an Undo on the notice; no dialog. A panel needs at least one
// piece, so the last one asks before it deletes the panel. The view's piece i is the saved piece i, whatever order they are drawn in.
async function removePiece(index: number) {
  const current = def.value
  const piece = current?.pieces[index]
  if (!current || !piece || busy.value) return
  if (current.pieces.length <= 1) {
    if (await confirm({ ...LAST_PIECE_CONFIRM, type: "warning" })) await deletePanel()
    return
  }
  const next = withoutUnusedChoices({ ...current, pieces: current.pieces.filter((_, k) => k !== index) })
  busy.value = true
  try {
    await undo.around("panel", current.id, async () => {
      try {
        await PanelsService.change(next)
        await reloadAll()
        return true
      } catch (err) {
        toast.error(errorMessage(err, PIECE_REMOVE_FAILED))
        return false
      }
    }, pieceRemoved(piece.title), reloadAll)
  } finally {
    busy.value = false
  }
}
// The pieces as they are read now: what is shown for the option picked is what a watch must follow.
const readPieces = computed(() => (def.value ? pickedPieces(def.value, (view.value?.choices ?? []).map((c) => c.at)) : []))
const canFix = computed(() => !!def.value && !!view.value && isFailing(view.value) && !!lastWorkspace.value)
function fix() {
  if (!def.value) return
  ask(fixPanelPrompt(def.value))
  open.value = false
}
// A widget panel (ADR-0159) runs its code instead of drawing pieces; changing it is a sentence to the assistant that the owner finishes.
// The list comes first for which code: the assistant's card reads it again after a change, and the view of a widget is read only when the card is shown.
const widget = ref<InstanceType<typeof WidgetBody> | null>(null)
const widgetId = computed(() => def.value?.widget ?? view.value?.widget ?? "")
const { forget: forgetMemory } = useWidgetMemory()
function forgetSaved() {
  forgetMemory(props.panelId)
  widget.value?.restart()
}
const changeWidget = () => ask(widgetChangePrompt(view.value?.title ?? "", props.panelId))
// One with readings (ADR-0160) keeps the panel's own foot: when it was read, Refresh, how often. It gets exactly the readings it is saved with, so a change
// of either its code or its readings is read again at once.
const readings = computed(() => (def.value ? readingsFor(def.value.pieces, view.value?.pieces ?? []) : view.value?.pieces ?? []))
const unread = computed(() => (view.value?.widget ? view.value.pieces.filter((p) => p.problem) : []))
watch(() => (def.value?.widget ? JSON.stringify([def.value.widget, def.value.pieces]) : ""), (now, before) => { if (now && before) void load() })
async function deletePanel() {
  const title = def.value?.title ?? view.value?.title ?? props.panelId
  busy.value = true
  let putCardBack: (() => void) | undefined
  try {
    await undo.around("panel", props.panelId, async () => {
      try {
        await PanelsService.remove(props.panelId)
        putCardBack = actions?.removeEverywhere(panelCardId(props.panelId))
        await (actions?.reloadPanels() ?? loadPanels())
        return true
      } catch (err) {
        toast.error(errorMessage(err, "The panel was not deleted."))
        return false
      }
    }, panelDeleted(title), async () => {
      putCardBack?.()
      await (actions?.reloadPanels() ?? loadPanels())
    })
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
    <template v-if="view?.widget && !readings.length && state !== 'removed'">
      <WidgetBody ref="widget" :widget="widgetId" :title="def?.title ?? view.title" :keep-as="panelId" />
      <WidgetCardFoot :narrow="narrow" :busy="busy" :can-change="!!lastWorkspace" @restart="widget?.restart()" @forget="forgetSaved" @change="changeWidget" @delete="deletePanel" />
    </template>
    <template v-else-if="view">
      <p v-if="state === 'failed'" class="m-0 text-[length:var(--text-small)] text-state-error break-words" role="alert">{{ problem }}</p>
      <template v-if="view.widget">
        <WidgetBody ref="widget" :widget="widgetId" :title="def?.title ?? view.title" :readings="readings" :panel="def" />
        <p v-for="p in unread" :key="p.title" class="m-0 break-words text-[length:var(--text-small)] text-state-error" data-test="widget-reading-problem">{{ widgetReadingProblem(p.title, p.problem ?? "") }}</p>
      </template>
      <PanelChoices v-if="view.choices?.length" :choices="view.choices" :picks="picks" :busy="picking" @pick="pick" />
      <PanelPieces v-if="!view.widget" :class="{ 'opacity-50': picking }" :aria-busy="picking" :pieces="view.pieces" :heading="view.title" :removable="arrange && !!def" @remove="removePiece">
        <template #piece-extra="{ piece, index }"><PieceWatch v-if="def && !piece.problem" placement="face" :piece="readPieces[index]" :view="piece" /></template>
      </PanelPieces>
      <PanelActions v-if="view.actions?.length" :panel-id="panelId" :actions="view.actions" @pressed="refresh" />
      <div class="mt-auto flex flex-wrap items-center gap-x-2 gap-y-1 border-t border-hairline pt-2 text-[length:var(--text-small)] text-muted" data-test="panel-card-footer">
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
            <option v-for="c in choices" :key="choiceKey(c.value)" :value="c.value">{{ c.label }}</option>
          </select>
        </label>
        <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ PANEL_SETTINGS_HINT }}</p>
        <p v-if="view.widget" class="m-0 text-[length:var(--text-micro)] text-faint">{{ WIDGET_NOTE_READS }} {{ WIDGET_SETTINGS_HINT }}</p>
        <p v-if="canFix" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="panel-card-fix-hint">{{ PANEL_FIX_HINT }}</p>
        <div class="flex flex-wrap gap-2">
          <BaseButton type="submit" variant="primary" size="sm" :loading="busy" data-test="panel-card-save">{{ PANEL_SAVE_SETTINGS }}</BaseButton>
          <BaseButton v-if="canFix" variant="secondary" size="sm" :disabled="busy" data-test="panel-card-fix" @click="fix">{{ PANEL_FIX }}</BaseButton>
          <template v-if="view.widget">
            <BaseButton v-if="lastWorkspace" variant="secondary" size="sm" :disabled="busy" data-test="widget-card-change" @click="open = false; changeWidget()">{{ WIDGET_CHANGE }}</BaseButton>
            <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="widget-card-restart" @click="widget?.restart()">{{ WIDGET_START_AGAIN }}</BaseButton>
          </template>
          <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="panel-card-delete" @click="deletePanel">{{ PANEL_DELETE }}</BaseButton>
        </div>
      </form>
      <div v-if="open && def" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-canvas p-3 empty:hidden" data-test="panel-card-watches">
        <template v-for="(piece, index) in view.pieces" :key="index"><PieceWatch v-if="!piece.problem" placement="settings" :piece="readPieces[index]" :view="piece" /></template>
      </div>
    </template>
  </div>
</template>
