<script setup lang="ts">
import { computed, ref } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import Icon from "../../icons/Icon.vue"
import ScriptCodeBlock from "../../agents/ScriptCodeBlock.vue"
import WidgetDraftChange from "./WidgetDraftChange.vue"
import DraftNotSaved from "./DraftNotSaved.vue"
import WidgetFrame from "../../panels/WidgetFrame.vue"
import { useBuildWatch } from "../../../composables/agents/useBuildWatch"
import { useAgentsRefresh } from "../../../composables/agents/useAgentsRefresh"
import { usePanelCards } from "../../../composables/panels/usePanelCards"
import { useWidgetMemory } from "../../../composables/panels/useWidgetMemory"
import { placeOnHome } from "../../../composables/panels/usePanelDraftActions"
import { HOME_BOARD_ID } from "../../../constants/dashboard"
import { WIDGET_BACK, WIDGET_DRAFT_READS, WIDGET_NOTE, WIDGET_NOTE_READS, WIDGET_SAMPLE, WIDGET_SAMPLE_NEXT, WIDGET_SAMPLE_SHOW, WIDGET_TRY_READINGS, WIDGET_TRY_READINGS_AGAIN, widgetChanged } from "../../../constants/widgets"
import { BUILD_CANCELLED, DRAFT_RETRY, WIDGET_DRAFT_KEPT, buildKeptFor } from "../../../constants/drafts"
import { panelEvery } from "../../../constants/panels"
import { readingsFor } from "../../../domain/widgets"
import { sampleReadings } from "../../../domain/widgetSamples"
import { PanelsService } from "../../../services/agents/panelsService"
import PieceCalls from "../../panels/PieceCalls.vue"
import { toAgentsTools, toDashboard } from "../../../router/routes"
import { WidgetsService } from "../../../services/agents/widgetsService"
import { HttpError } from "../../../services/httpClient"
import { errorMessage } from "../../../utils/errors"
import type { PieceView } from "../../../types/panels"
import type { WidgetDraftCard, WidgetFault, WidgetLookFault } from "../../../types/widgets"

// A widget the assistant asked the core to build (ADR-0159). The card follows the build, then runs the widget as Home would, so the owner tries the real
// thing before adding it. The assistant never sees the code and cannot press Add; Add names the build, and the server takes the code from it.
// A widget with readings (ADR-0160) lists the exact calls; trying it with them, and adding it, each ask for the passphrase. Until then it runs with none.
// `added` says it is saved; `settled` follows once it is on Home, with what went wrong with that or nothing.
const props = defineProps<{ card: WidgetDraftCard }>()
const emit = defineEmits<{ dismiss: []; added: []; changed: [build: string, change: string]; retried: [build: string]; back: []; settled: [problem: string] }>()

const router = useRouter()
const { load: readPanels } = usePanelCards()
const { bump } = useAgentsRefresh()
const { forget: forgetMemory } = useWidgetMemory()
const added = ref(!!props.card.added)
const { build, state, running, stage, quiet, problem: readProblem, minutesLeft, poll, cancel } = useBuildWatch(
  { id: props.card.build, conversationId: props.card.conversationId, workspace: props.card.workspace_id, title: props.card.title, builds: "widget" },
  { idle: () => added.value },
)
const title = ref(props.card.title)
const saving = ref(false)
const saveProblem = ref("")
const showCode = ref(false)
const fault = ref<WidgetFault | null>(null)
const looks = ref<WidgetLookFault[]>([])
const problem = computed(() => saveProblem.value || readProblem.value)

const label = computed(() => {
  if (added.value) return props.card.replaces ? "Widget changed" : "Widget added"
  return { waiting: "Widget · waiting for the model", building: "Widget · building", ready: "Widget · ready, not added yet", failed: "Widget · not built", gone: "Widget · build closed" }[state.value]
})
const elapsed = computed(() => {
  const s = Math.max(0, build.value?.elapsed_seconds ?? 0)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`
})

const calls = computed(() => props.card.readings ?? [])
const read = ref<PieceView[]>([])
const reading = ref(false)
// Until the owner asks for their own values the widget is shown with made-up ones, which the card says; they are also all a browser that is given none can show.
const sample = ref(true)
const sampleStep = ref(0)
const readings = computed(() => {
  if (!calls.value.length) return undefined
  return sample.value ? sampleReadings(calls.value, sampleStep.value) : readingsFor(calls.value, read.value)
})
function showSample() {
  if (sample.value) sampleStep.value++
  sample.value = true
}
async function readNow() {
  reading.value = true
  saveProblem.value = ""
  try {
    read.value = (await PanelsService.preview({ id: "", title: props.card.title, every: props.card.every, pieces: calls.value })).pieces
    sample.value = false
  } catch (e) {
    saveProblem.value = errorMessage(e, "The readings could not be read.")
  } finally {
    reading.value = false
  }
}
function save() {
  const input = { build: props.card.build, title: title.value.trim(), ...(props.card.replaces ? { replaces: props.card.replaces } : {}) }
  if (!calls.value.length && !props.card.replaces_reads) return WidgetsService.save(input)
  return WidgetsService.saveWithReadings({ ...input, readings: calls.value, ...(props.card.every ? { every: props.card.every } : {}) })
}

const retrying = ref(false)
async function retry() {
  retrying.value = true
  saveProblem.value = ""
  try {
    emit("retried", (await WidgetsService.retry(props.card.build)).build)
  } catch (e) {
    saveProblem.value = errorMessage(e, "The build was not started.")
  } finally {
    retrying.value = false
  }
}

async function add() {
  saving.value = true
  saveProblem.value = ""
  try {
    const panel = await save()
    added.value = true
    emit("added")
    if (!props.card.replaces) {
      forgetMemory(panel.id) // an older widget may have had this id
      await placeOnHome(panel).catch(() => { saveProblem.value = "The widget is saved, but its card could not be put on Home. Add it from the dashboard: Edit, then Add card." })
    }
    // A board or the Panels page may be open beside this chat, with the older code running.
    await readPanels()
    emit("settled", saveProblem.value)
    bump()
  } catch (e) {
    saveProblem.value = errorMessage(e, "The widget was not saved.")
    if (e instanceof HttpError && e.status === 404) await poll() // the build may be gone: the card then says so
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="widget-draft" :class="{ 'is-added': added, 'is-failed': state === 'failed' && !added, 'is-gone': state === 'gone' && !added }" role="group" :aria-label="label" data-test="widget-draft-card">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="added ? 'text-state-success' : state === 'gone' ? 'text-muted' : 'text-state-running'" data-test="widget-draft-label">{{ label }}</p>
    <p class="m-0 break-words text-[length:var(--text-body)] font-semibold text-primary">{{ card.title }}</p>
    <p class="m-0 break-words text-[length:var(--text-small)] text-secondary">{{ card.request }}</p>
    <p v-if="card.change" class="m-0 break-words text-[length:var(--text-small)] text-secondary" data-test="widget-draft-changed">{{ widgetChanged(card.change) }}</p>

    <template v-if="added">
      <p class="m-0 text-secondary" data-test="widget-draft-added">{{ card.replaces ? "The new version is in its place on your boards." : "It is on your dashboard." }}</p>
    </template>
    <template v-else-if="running">
      <p class="m-0 flex items-center gap-2 text-secondary" role="status" data-test="widget-draft-progress"><Icon name="spinner" size="sm" class="shrink-0 text-state-running" />{{ stage }} · {{ elapsed }}</p>
      <p v-if="quiet" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="widget-draft-quiet">Nothing has changed for {{ build?.idle_seconds }} s. The model may be stuck: you can stop it and ask again.</p>
    </template>
    <template v-else-if="state === 'ready' && build?.code">
      <p v-if="calls.length && sample" class="m-0 text-[length:var(--text-small)] text-state-running" role="status" data-test="widget-draft-sample">{{ WIDGET_SAMPLE }}</p>
      <div class="rounded-[var(--radius-md)] bg-surface-raised p-3" data-test="widget-draft-preview"><WidgetFrame :code="build.code" :title="card.title" :readings="readings" :sample="sample" look @fault="fault = $event" @looks="looks = $event" /></div>
      <WidgetDraftChange :build="card.build" :readings="calls" :fault="fault" :looks="looks" :disabled="saving" @started="(build, change) => emit('changed', build, change)" />
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ calls.length ? WIDGET_NOTE_READS : WIDGET_NOTE }}</p>
      <template v-if="calls.length">
        <div class="flex flex-wrap gap-2">
          <BaseButton variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="reading || saving" data-test="widget-draft-read" @click="readNow">{{ sample ? WIDGET_TRY_READINGS : WIDGET_TRY_READINGS_AGAIN }}</BaseButton>
          <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="widget-draft-sample-show" @click="showSample">{{ sample ? WIDGET_SAMPLE_NEXT : WIDGET_SAMPLE_SHOW }}</BaseButton>
        </div>
        <p class="m-0 text-[length:var(--text-small)] text-secondary">{{ WIDGET_DRAFT_READS }}</p>
        <PieceCalls :pieces="calls" data-test="widget-draft-readings" />
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ panelEvery(card.every ?? 60, false) }}</p>
      </template>
      <p v-if="build.detail" class="m-0 break-words text-[length:var(--text-small)] text-state-running" data-test="widget-draft-detail">{{ build.detail }}</p>
      <BaseButton variant="ghost" size="sm" class-name="min-h-11 self-start sm:min-h-0" :aria-expanded="showCode" data-test="widget-draft-code-toggle" @click="showCode = !showCode">{{ showCode ? "Hide the code" : "Show the code" }}</BaseButton>
      <ScriptCodeBlock v-if="showCode" :code="build.code" test-id="widget-draft-code" />
      <label class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">Name
        <input v-model="title" maxlength="60" class="min-h-11 rounded-[var(--radius-sm)] border border-strong bg-surface px-2 text-primary sm:min-h-8" data-test="widget-draft-title" />
      </label>
    </template>
    <p v-else-if="state === 'gone'" class="m-0 text-secondary" data-test="widget-draft-gone">This build has finished and is no longer kept. If you added the widget, it is under Agents, Tools, Panels; otherwise ask the assistant again.</p>
    <template v-else>
      <p class="m-0 text-state-error" role="alert" data-test="widget-draft-failed">{{ build?.sentence || "The widget could not be built." }}</p>
      <p v-if="build?.reason" class="m-0 break-words text-[length:var(--text-small)]">The builder said: {{ build.reason }}</p>
      <p v-if="build?.detail" class="m-0 break-words text-[length:var(--text-small)] text-secondary" data-test="widget-draft-failed-detail">{{ build.detail }}</p>
    </template>

    <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="widget-draft-error">{{ problem }}</p>
    <DraftNotSaved v-if="state === 'ready' && !added" :kept="minutesLeft ? buildKeptFor(minutesLeft) : WIDGET_DRAFT_KEPT" />
    <div class="flex flex-wrap gap-2">
      <BaseButton v-if="added" variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" data-test="widget-draft-open" @click="router.push(toDashboard(HOME_BOARD_ID))">Open the dashboard</BaseButton>
      <BaseButton v-else-if="running" variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="widget-draft-cancel" @click="cancel">Stop</BaseButton>
      <BaseButton v-else-if="state === 'ready'" variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving || !title.trim()" data-test="widget-draft-add" @click="add">{{ saving ? "Saving…" : card.replaces ? `Replace “${card.replaces_title}”` : "Add to dashboard" }}</BaseButton>
      <BaseButton v-else-if="state === 'gone'" variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" @click="router.push(toAgentsTools('panels'))">Open Panels</BaseButton>
      <BaseButton v-else-if="build?.failure !== BUILD_CANCELLED" variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="retrying" data-test="widget-draft-retry" @click="retry">{{ DRAFT_RETRY }}</BaseButton>
      <BaseButton v-if="card.before && !added && !running && state !== 'gone'" variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving" data-test="widget-draft-back" @click="emit('back')">{{ WIDGET_BACK }}</BaseButton>
      <BaseButton v-if="added || !running" variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving" data-test="widget-draft-dismiss" @click="emit('dismiss')">{{ state === "ready" && !added ? "Not now" : "Close" }}</BaseButton>
    </div>
  </section>
</template>

<style scoped>
.widget-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.widget-draft.is-added { border-left-color: rgb(var(--state-success)); }
.widget-draft.is-failed { border-left-color: rgb(var(--state-error)); }
.widget-draft.is-gone { border-left-color: rgb(var(--border-strong)); }
</style>
