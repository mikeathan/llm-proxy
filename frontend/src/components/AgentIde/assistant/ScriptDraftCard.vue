<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import Icon from "../../icons/Icon.vue"
import { ScriptsService } from "../../../services/agents/scriptsService"
import { PanelsService } from "../../../services/agents/panelsService"
import PanelPieces from "../../panels/PanelPieces.vue"
import ChoiceValues from "../../panels/ChoiceValues.vue"
import { SCRIPT_DRAFT_CHOICES } from "../../../constants/panels"
import ScriptCodeBlock from "../../agents/ScriptCodeBlock.vue"
import ScriptCodeToggle from "../../agents/ScriptCodeToggle.vue"
import { placeOnHome } from "../../../composables/panels/usePanelDraftActions"
import { HttpError } from "../../../services/httpClient"
import { markBuilding } from "../../../utils/assistant/buildingSessions"
import { clearScriptTarget, nameFromRequest, scriptTargetFor } from "../../../utils/assistant/scriptChange"
import { errorMessage } from "../../../utils/errors"
import { toAgentsTools, toDashboard } from "../../../router/routes"
import { HOME_BOARD_ID } from "../../../constants/dashboard"
import type { ScriptBuildView, ScriptDraftCard, ScriptView } from "../../../types/agentHousekeeping"
import type { PanelDef } from "../../../types/panels"

// A script the assistant asked the core to build (ADR-0152). The build runs in the core and takes minutes, so the card follows it by id: it is an
// expander in the chat (like a tool call) that logs each step as it happens, survives a reload, and can be stopped. The assistant never writes the
// code and never sees the data. Everything shown from the build (the script, its dry-run result, the failure) is the core's own words, drawn as
// text. One press of "Add to dashboard" saves the script and puts a panel for it on Home; the assistant cannot press it.
const props = defineProps<{ card: ScriptDraftCard }>()
const emit = defineEmits<{ dismiss: []; added: [scriptId: string]; placed: []; replaced: [scriptId: string] }>()

const POLL_MS = 3000
const router = useRouter()
const build = ref<ScriptBuildView | null>(null)
const problem = ref("")
const gone = ref(false)
const offeredName = props.card.title || nameFromRequest(props.card.request)
const title = ref(offeredName)
const saving = ref(false)
const addedHere = ref(false)
const removed = ref(false)
const scriptId = ref(props.card.scriptId ?? "")
const placedHere = ref(false)
const showCode = ref(false)
const open = ref(true)
const showLog = ref(false)
const log = ref<{ at: number; text: string }[]>([])
let lastStep = ""
let timer: ReturnType<typeof setTimeout> | undefined
let stopped = false

const state = computed(() => (gone.value ? "gone" : (build.value?.state ?? "waiting")))
const added = computed(() => addedHere.value || !!props.card.added)
const replacedHere = ref(false)
const replaced = computed(() => replacedHere.value || !!props.card.replaced)
// What a ready build may do with the owner's saved scripts: be added as a new one, or take the place of one over the same source (its id, switch and
// name stay, so any panel on it keeps reading it). The owner chooses; "Change it" on the Scripts page only preselects. A full list allows only a replace,
// so it preselects one (one no panel shows, when there is one) and the card says the list is full and which script the build would replace.
// A script replaced by another request's is a new thing in an old place: it takes the new name, and a panel that showed only it is drawn again, so
// neither keeps the old title or the old pieces. "Change it" keeps both, because it is the same script.
const saved = ref<ScriptView[]>([])
const limit = ref(0)
const target = ref("")
const blankPanels = ref("")
const shown = (x: ScriptView) => (x.panels?.length ? 1 : 0)
const candidates = computed(() => saved.value.filter((x) => x.source === props.card.source && x.source_kind === props.card.source_kind).sort((a, b) => shown(a) - shown(b)))
const unused = computed(() => saved.value.filter((x) => !x.panels?.length).length)
const changing = ref("")
const isChange = computed(() => !!target.value && target.value === changing.value)
const savedPanels = ref<PanelDef[]>([])
// The panels that read the script to replace, and of those the ones that show nothing else.
const readers = computed(() => { const tool = toolOf(target.value); return tool ? savedPanels.value.filter((p) => p.pieces.some((x) => x.tool === tool)) : [] })
const ownPanels = computed(() => { const tool = toolOf(target.value); return readers.value.filter((p) => p.pieces.every((x) => x.tool === tool)) })
const redrawn = ref(false)
// A build over MCP calls (ADR-0156) saves through its own route, with the passphrase: saving approves these exact calls.
const overCalls = computed(() => props.card.source_kind === "mcp-calls")
// Every argument is shown, by name: a text as it is, anything else as JSON, so the list reads as words and leaves nothing out.
const argText = (v: unknown) => (typeof v === "string" ? v : Array.isArray(v) && v.length && v.every((x) => typeof x === "string") ? v.join(", ") : JSON.stringify(v))
const callLines = computed(() => (props.card.calls ?? []).map((c) => ({
  call: `${c.name}: ${c.server}.${c.tool}`,
  args: Object.entries(c.args ?? {}).map(([k, v]) => `${k}: ${argText(v)}`).join(" · "),
  reads: c.fields.map((f) => f.label).join(", "),
})))
const full = computed(() => limit.value > 0 && saved.value.length >= limit.value)
const targetTitle = computed(() => saved.value.find((x) => x.id === target.value)?.title ?? "")
const toolOf = (id: string) => saved.value.find((x) => x.id === id)?.tool ?? ""
const placed = computed(() => placedHere.value || !!props.card.placed)
// In this session the script saved but its panel did not: the one case where the card offers the panel step again.
const savedNow = ref(false)
const panelSaved = ref(false)
// What the saved panels say of the saved script: a panel draws it (true), none does (false), or not known (null: unread, or the panels could not be read,
// so nothing is claimed). A script no panel draws is found again after a reload (or in another browser), and a replaced one may have had no panel all
// along, so the card keeps offering the panel step and never claims the script is "added" or that "its panels" read it as if that were the end: a
// script only computes, and only a panel shows what it prints.
const drawn = ref<boolean | null>(null)
const panelPending = computed(() => (savedNow.value || drawn.value === false) && !placed.value && !panelSaved.value)
const replacedText = computed(() => {
  if (placed.value) return "Replaced the script, and its panel is on your dashboard."
  if (redrawn.value) return "Replaced the script and drew its panel again."
  if (panelPending.value) return "Replaced the script. No panel shows it yet."
  return drawn.value ? "Replaced the script. Its panels read the new one from now on." : "Replaced the script."
})
const label = computed(() => {
  if (added.value && removed.value) return "Script · removed"
  if (replaced.value) return panelPending.value ? "Script replaced · no panel yet" : "Script replaced"
  if (added.value) return placed.value ? "Script added · on your dashboard" : panelPending.value ? "Script saved · no panel yet" : "Script added"
  return { waiting: "Script · waiting for the model", building: "Script · building", ready: "Script · ready, not added yet", failed: "Script · not built", gone: "Script · build closed" }[state.value]
})
const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`
const elapsed = computed(() => clock(Math.max(0, build.value?.elapsed_seconds ?? 0)))
// What the build is doing now, as the Nth step it has reached. The steps a build takes differ (a model that does not think has no thinking step), so
// a step is numbered by the order it was reached in, and no total is promised. Sending and loading are one step, and so are testing and rewriting.
const STUCK_AFTER_SECONDS = 90
const STEP_GROUP: Record<string, string> = { asking: "start", loading: "start", thinking: "think", writing: "write", testing: "test", fixing: "test" }
const STEP_TEXT: Record<string, string> = {
  asking: "Sent to the model",
  loading: "Loading the model (20 to 30 s)",
  thinking: "The model is thinking",
  writing: "The model is writing the script",
  testing: "Testing it on your data",
  fixing: "The test failed, so the model is rewriting it",
}
const seenSteps = ref<string[]>([])
const stage = computed(() => {
  const name = build.value?.stage ?? ""
  const group = STEP_GROUP[name]
  if (!group) return state.value === "waiting" ? "Waiting for the model to be free" : "Building"
  const at = seenSteps.value.indexOf(group)
  return `Step ${(at < 0 ? seenSteps.value.length + 1 : at + 1)} · ${STEP_TEXT[name]}`
})
const quiet = computed(() => state.value === "building" && (build.value?.idle_seconds ?? 0) >= STUCK_AFTER_SECONDS)
const resultText = computed(() => (build.value?.result === undefined ? "" : JSON.stringify(build.value.result, null, 2)))
const running = computed(() => state.value === "waiting" || state.value === "building")
// When the build is ready the saved scripts are read once, to offer what it can replace; a preselected target (from "Change it") is used only if it is still there.
async function loadTargets() {
  try {
    const answer = await ScriptsService.list()
    saved.value = answer.scripts ?? []
    limit.value = answer.max ?? 0
  } catch {
    saved.value = []
  }
  savedPanels.value = candidates.value.length ? ((await readPanels()) ?? []) : []
  const wanted = scriptTargetFor(props.card.source, props.card.offeredAt, props.card.key)
  if (wanted && candidates.value.some((x) => x.id === wanted.id)) target.value = changing.value = wanted.id
  else if (full.value && candidates.value.length) target.value = candidates.value[0]!.id
}
watch(state, (now) => { if (now === "ready" && !added.value) void loadTargets() }, { immediate: true })

// The session list says "Building" for this conversation for as long as the build runs (it outlives the turn that started it).
watch(() => running.value && !added.value, (on) => markBuilding(props.card.conversationId, on), { immediate: true })

// One line in the log for each change of step (and for each second try), stamped with how long the build had run.
function note(view: ScriptBuildView) {
  const step = `${view.state}|${view.stage ?? ""}|${view.try ?? 1}`
  if (step === lastStep) return
  lastStep = step
  const group = STEP_GROUP[view.stage ?? ""]
  if (group && !seenSteps.value.includes(group)) seenSteps.value.push(group)
  const text = view.state === "ready" ? "Ready: the script ran on your data" : view.state === "failed" ? (view.sentence || "The script could not be built.") : stage.value + (view.try === 2 ? " (second try)" : "")
  log.value.push({ at: Math.max(0, view.elapsed_seconds ?? 0), text })
}

// Whether a saved panel draws this script's tool: "on your dashboard" is said only then. Null when the panels could not be read, so nothing is claimed.
async function panelDraws(tool: string): Promise<boolean | null> {
  return (await readPanels())?.some((p) => p.pieces.some((piece) => piece.tool === tool)) ?? null
}

async function readPanels(): Promise<PanelDef[] | null> {
  try {
    return (await PanelsService.list()).panels
  } catch {
    return null
  }
}

// A build the core no longer holds may still have been added (from this chat or another browser): the saved scripts say so.
async function savedFromThisBuild(): Promise<{ id: string; onDashboard: boolean | null } | null> {
  try {
    const found = (await ScriptsService.list()).scripts.find((s) => s.source === props.card.source && s.read === props.card.read && s.request === props.card.request)
    if (!found) return null
    return { id: found.id, onDashboard: await panelDraws(found.tool) }
  } catch {
    return null
  }
}

async function poll() {
  if (stopped || added.value) return
  try {
    build.value = await ScriptsService.build(props.card.build)
    problem.value = ""
    note(build.value)
  } catch (e) {
    if (e instanceof HttpError && e.status === 404) {
      await closeGone()
      return
    }
    problem.value = errorMessage(e, "The build could not be read just now.")
  }
  if (!stopped && (running.value || problem.value)) timer = setTimeout(poll, POLL_MS)
}

// A build the core no longer holds was saved from this card or another tab if a saved script holds its request. Only a replace sets a target, so a saved
// script under the target's id is this build replacing it.
async function closeGone() {
  const saved = await savedFromThisBuild()
  if (!saved) {
    gone.value = true
    return
  }
  scriptId.value = saved.id
  addedHere.value = true
  if (target.value && saved.id === target.value) {
    replacedHere.value = true
    emit("replaced", saved.id)
  } else {
    emit("added", saved.id)
  }
  settlePanel(saved.onDashboard)
}

// What the panels say of a saved script: drawn, not drawn (the panel step is still to do), or unknown (nothing is claimed). An added script that a panel
// draws counts as placed. A replaced one does not: a replace puts nothing on Home, so its card keeps pointing to Panels.
function settlePanel(answer: boolean | null) {
  drawn.value = answer
  if (answer === true && !replaced.value) {
    placedHere.value = true
    emit("placed")
  }
}

// An added script the owner has since removed is shown as such, with a button that puts it back (the core keeps the last few removed ones).
async function checkStillSaved() {
  if (!scriptId.value) return
  try {
    const saved = await ScriptsService.list()
    const found = saved.scripts.find((s) => s.id === scriptId.value)
    removed.value = !found
    if (found && !placed.value) settlePanel(await panelDraws(found.tool))
  } catch {
    removed.value = false
  }
}

onMounted(() => {
  if (added.value) void checkStillSaved()
  else void poll()
})
onBeforeUnmount(() => {
  stopped = true
  clearTimeout(timer)
})

async function cancel() {
  try {
    await ScriptsService.cancel(props.card.build)
    clearTimeout(timer)
    await poll()
  } catch (e) {
    problem.value = errorMessage(e, "The build was not stopped.")
  }
}

async function addAgain() {
  saving.value = true
  problem.value = ""
  try {
    const saved = await ScriptsService.restore(scriptId.value)
    scriptId.value = saved.id
    removed.value = false
    emit("added", saved.id)
  } catch (e) {
    problem.value = e instanceof HttpError && e.status === 404 ? "This script is no longer kept: ask the assistant to build it again." : errorMessage(e, "The script was not added back.")
  } finally {
    saving.value = false
  }
}

// The panel step on its own, for a saved script no panel draws (added here, found again, or replaced): it never saves or replaces the script again.
async function addPanel() {
  saving.value = true
  problem.value = ""
  try {
    await placePanel()
  } finally {
    saving.value = false
  }
}

// The panel step: a panel is drafted by the core from what the script prints now, saved (the shared client asks for the passphrase) and put on Home.
// A script that saved but whose panel did not keeps its id, so pressing again repeats only this step and never saves the script twice.
async function placePanel() {
  try {
    const saved = await PanelsService.add(await ScriptsService.panel(scriptId.value))
    panelSaved.value = true
    try {
      await placeOnHome(saved)
    } catch {
      problem.value = "The panel is saved, but its card could not be put on Home. Add it from the dashboard: Edit, then Add card."
      return
    }
    placedHere.value = true
    emit("placed")
  } catch (e) {
    problem.value = errorMessage(e, "The panel could not be added.")
  }
}

// Draws the panels that showed only the replaced script again, from what the new one prints: same panel, same place, same refresh.
async function redraw(list: PanelDef[]) {
  if (!list.length) return
  try {
    const draft = await ScriptsService.panel(scriptId.value)
    for (const p of list) await PanelsService.change({ ...p, title: draft.title, pieces: draft.pieces, choices: draft.choices })
    redrawn.value = true
  } catch (e) {
    problem.value = `The script is replaced, but its panel could not be drawn again: ${errorMessage(e, "try it from Panels.")}`
  }
}

// A replace saves the build in place of the chosen script; a panel already on the script reads the new code. The panels are then read, because the
// script may have had none (a full list preselects a replace): then the card offers the panel step, as for a new script. A panel that would show
// nothing is asked about first, unless it is about to be drawn again.
async function replace(force = false) {
  saving.value = true
  problem.value = ""
  blankPanels.value = ""
  try {
    const again = force || !isChange.value ? ownPanels.value : []
    const sure = force || (again.length > 0 && again.length === readers.value.length)
    const change = { replaces: target.value, ...(sure ? { force: true } : {}) }
    const name = isChange.value ? "" : title.value
    const done = overCalls.value
      ? await ScriptsService.saveWithCalls({ build: props.card.build, title: name, ...change })
      : await ScriptsService.save({ build: props.card.build, title: name, source: props.card.source, read: props.card.read, ...change })
    clearScriptTarget()
    replacedHere.value = true
    addedHere.value = true
    scriptId.value = done.id
    emit("replaced", done.id)
    const tool = done.tool || toolOf(done.id)
    await redraw(again)
    settlePanel(tool ? await panelDraws(tool) : null)
  } catch (e) {
    await replaceFailed(e)
  } finally {
    saving.value = false
  }
}

async function replaceFailed(e: unknown) {
  if (!(e instanceof HttpError)) {
    problem.value = errorMessage(e, "The script was not replaced.")
    return
  }
  if (e.status === 409 && e.code === "panels_blank") {
    blankPanels.value = e.detail || "a panel on it"
    return
  }
  if (e.status !== 404) {
    problem.value = errorMessage(e, "The script was not replaced.")
    return
  }
  // Reading the list again may preselect another script (a full list does), so what is checked is the script the owner chose.
  const chosen = target.value
  await loadTargets()
  if (candidates.value.some((x) => x.id === chosen)) {
    // The build is no longer kept: if the target now holds this very request, a press (or another tab) already replaced it.
    target.value = chosen
    await closeGone()
    return
  }
  target.value = ""
  problem.value = "That script is no longer saved: this build can still be added as a new script."
}

async function add() {
  if (target.value) {
    await replace()
    return
  }
  saving.value = true
  problem.value = ""
  try {
    const saved = overCalls.value
      ? await ScriptsService.saveWithCalls({ build: props.card.build, title: title.value })
      : await ScriptsService.save({ build: props.card.build, title: title.value, source: props.card.source, read: props.card.read })
    addedHere.value = true
    savedNow.value = true
    scriptId.value = saved?.id ?? ""
    emit("added", scriptId.value)
    await placePanel()
  } catch (e) {
    if (e instanceof HttpError && e.status === 404) await closeGone()
    else problem.value = errorMessage(e, "The script was not added.")
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="script-draft" :class="{ 'is-added': added, 'is-failed': state === 'failed', 'is-gone': state === 'gone' && !added }" role="group" :aria-label="label" data-test="script-draft-card">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="added ? 'text-state-success' : state === 'gone' ? 'text-muted' : 'text-state-running'" data-test="script-draft-label">{{ label }}</p>
    <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="script-draft-request">{{ offeredName }}</p>
    <p v-if="card.request !== offeredName" class="m-0 text-[length:var(--text-small)] text-secondary break-words" data-test="script-draft-words">{{ card.request }}</p>
    <p class="m-0 break-all font-mono text-[length:var(--text-micro)] text-muted">{{ card.source }}<template v-if="card.read"> · {{ card.read }}</template></p>
    <ul v-if="callLines.length && !added" class="m-0 flex list-none flex-col gap-1 p-0" data-test="script-draft-calls" aria-label="The MCP calls this script makes; adding it approves them">
      <li v-for="line in callLines" :key="line.call" class="break-words font-mono text-[length:var(--text-micro)] text-muted"><span class="text-secondary">{{ line.call }} → {{ line.reads }}</span><template v-if="line.args"><br>{{ line.args }}</template></li>
    </ul>
    <template v-if="card.choices?.length && !added">
      <p class="m-0 text-[length:var(--text-small)] text-secondary">{{ SCRIPT_DRAFT_CHOICES }}</p>
      <ChoiceValues :choices="card.choices" />
    </template>

    <template v-if="added && removed">
      <p class="m-0 text-secondary" data-test="script-draft-removed">Removed from your scripts. You can add it back as it was.</p>
      <p v-if="problem" class="m-0 text-state-error" role="alert" data-test="script-draft-error">{{ problem }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving" data-test="script-draft-add-again" @click="addAgain">Add again</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else-if="added">
      <p v-if="replaced" class="m-0 text-secondary" data-test="script-draft-replaced">{{ replacedText }}</p>
      <p v-else-if="placed" class="sr-only" data-test="script-draft-added">Added to your scripts and shown on your dashboard.</p>
      <p v-else-if="panelPending" class="m-0 text-secondary" data-test="script-draft-added">The script is saved. Its panel is not on the dashboard yet.</p>
      <p v-else class="m-0 text-secondary" data-test="script-draft-added">Added to your scripts. A script only computes: a panel draws what it prints.</p>
      <p v-if="problem" class="m-0 text-state-error" role="alert" data-test="script-draft-error">{{ problem }}</p>
      <ScriptCodeToggle :match="(s) => scriptId ? s.id === scriptId : s.source === card.source && s.read === card.read && s.request === card.request" />
      <div class="flex flex-wrap gap-2">
        <BaseButton v-if="panelPending" variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving" data-test="script-draft-add" @click="addPanel">{{ saving ? "Adding…" : "Add panel to dashboard" }}</BaseButton>
        <BaseButton v-else-if="placed" variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-open-dashboard" @click="router.push(toDashboard(HOME_BOARD_ID))">Open the dashboard</BaseButton>
        <BaseButton v-else variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-open-panels" @click="router.push(toAgentsTools('panels'))">Open Panels</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else-if="running">
      <p class="m-0 flex items-center gap-2 text-secondary" data-test="script-draft-progress"><Icon name="spinner" size="sm" class="shrink-0 text-state-running" />{{ stage }} · {{ elapsed }}<template v-if="build?.try === 2"> · second try</template></p>
      <ol v-if="open && log.length > 1" class="script-log" data-test="script-draft-log">
        <li v-for="(line, i) in log" :key="i" class="flex gap-2"><span class="text-muted">{{ clock(line.at) }}</span><span class="break-words">{{ line.text }}</span></li>
      </ol>
      <p v-if="quiet" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="script-draft-quiet">Nothing has changed for {{ build?.idle_seconds }} s. The model may be stuck: you can stop it and ask again.</p>
      <p v-if="problem" class="m-0 text-state-error" role="alert" data-test="script-draft-error">{{ problem }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton v-if="log.length > 1" variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-log-hide" :aria-expanded="open" @click="open = !open">{{ open ? "Hide steps" : "Show steps" }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-cancel" @click="cancel">Stop</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'ready'">
      <template v-if="log.length > 1">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0 self-start" data-test="script-draft-log-toggle" :aria-expanded="showLog" @click="showLog = !showLog">{{ showLog ? "Hide the steps" : "Show the steps" }}</BaseButton>
        <ol v-if="showLog" class="script-log" data-test="script-draft-log">
          <li v-for="(line, i) in log" :key="i" class="flex gap-2"><span class="text-muted">{{ clock(line.at) }}</span><span class="break-words">{{ line.text }}</span></li>
        </ol>
      </template>
      <div v-if="build?.preview?.length" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-surface-raised p-3" data-test="script-draft-preview">
        <p class="m-0 text-[length:var(--text-small)] text-muted">How it will look, on your data now:</p>
        <PanelPieces :pieces="build.preview" heading="Result" />
      </div>
      <div v-else-if="resultText" class="flex flex-col gap-1">
        <p class="m-0 text-[length:var(--text-small)] text-muted">Result on your data:</p>
        <pre class="script-pre" data-test="script-draft-result">{{ resultText }}</pre>
      </div>
      <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0 self-start" data-test="script-draft-toggle" :aria-expanded="showCode" @click="showCode = !showCode">{{ showCode ? "Hide the script" : "Show the script" }}</BaseButton>
      <ScriptCodeBlock v-if="showCode" :code="build?.code ?? ''" test-id="script-draft-code" />
      <pre v-if="showCode && build?.preview?.length" class="script-pre" aria-label="What the script printed" data-test="script-draft-result">{{ resultText }}</pre>
      <label v-if="candidates.length" class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">What to do with it
        <select v-model="target" class="min-h-11 rounded-[var(--radius-sm)] border border-strong bg-surface px-2 sm:min-h-8 text-primary" data-test="script-draft-target" @change="blankPanels = ''">
          <option value="" :disabled="full">Add as a new script</option>
          <option v-for="c in candidates" :key="c.id" :value="c.id">Replace “{{ c.title }}”{{ c.panels?.length ? ` (shown by ${c.panels.join(", ")})` : "" }}</option>
        </select>
      </label>
      <p v-else-if="full" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="script-draft-full">Your scripts are full, and none of them reads this source: remove one first. {{ unused }} of the {{ saved.length }} are on no panel.</p>
      <label v-if="!isChange" class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">Name
        <input v-model="title" maxlength="60" class="min-h-11 rounded-[var(--radius-sm)] border border-strong bg-surface px-2 sm:min-h-8 text-primary" data-test="script-draft-title" />
      </label>
      <p v-if="full && target" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="script-draft-full-replace">Your scripts are full ({{ saved.length }} of {{ limit }}), so this cannot be added as a new script: it replaces “{{ targetTitle }}”.<template v-if="candidates.length > 1"> To replace another one, choose it in the list.</template> Every script you add is kept until you remove it; {{ unused }} of yours are on no panel.</p>
      <BaseButton v-if="full" variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0 self-start" data-test="script-draft-see-all" @click="router.push(toAgentsTools('scripts'))">See all your scripts</BaseButton>
      <p v-if="target && !isChange" class="m-0 text-[length:var(--text-small)] text-muted" data-test="script-draft-replace-note">“{{ targetTitle }}” becomes this script, under the name above.<template v-if="ownPanels.length"> Its panel is drawn again to show the new result.</template><template v-else-if="!readers.length"> No panel shows it; you can add one after.</template></p>
      <p v-else-if="target" class="m-0 text-[length:var(--text-small)] text-muted" data-test="script-draft-replace-note">Swaps the code of “{{ targetTitle }}”: its name and switch stay, and any panel on it reads the new script; if it has none, you can add one after.</p>
      <p v-else class="m-0 text-[length:var(--text-small)] text-muted">Saves the script and puts a panel for it on your Home dashboard.</p>
      <p v-if="blankPanels" class="m-0 text-state-error" role="alert" data-test="script-draft-blank">These panels would show nothing from the new script: {{ blankPanels }}. {{ ownPanels.length ? "Replace it and draw its panel again" : "Replace anyway" }}{{ full ? "." : ", or add it as a new script." }}</p>
      <p v-if="problem" class="m-0 text-state-error" role="alert" data-test="script-draft-error">{{ problem }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton v-if="blankPanels" variant="danger" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving" data-test="script-draft-force" @click="replace(true)">{{ ownPanels.length ? "Replace and draw the panel again" : "Replace anyway" }}</BaseButton>
        <BaseButton variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving || (!isChange && !title.trim()) || (!target && full)" data-test="script-draft-add" @click="add">{{ saving ? (target ? "Replacing…" : "Adding…") : target ? "Replace the script" : "Add to dashboard" }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="saving" data-test="script-draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'gone'">
      <p class="m-0 text-secondary" data-test="script-draft-gone">This build has finished and is no longer kept. If you added the script, it is under Agents, Tools, Scripts; otherwise ask the assistant again.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-open-scripts" @click="router.push(toAgentsTools('scripts'))">Open Scripts</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-dismiss" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <template v-if="log.length > 1">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0 self-start" data-test="script-draft-log-toggle" :aria-expanded="showLog" @click="showLog = !showLog">{{ showLog ? "Hide the steps" : "Show the steps" }}</BaseButton>
        <ol v-if="showLog" class="script-log" data-test="script-draft-log">
          <li v-for="(line, i) in log" :key="i" class="flex gap-2"><span class="text-muted">{{ clock(line.at) }}</span><span class="break-words">{{ line.text }}</span></li>
        </ol>
      </template>
      <p class="m-0 text-state-error" role="alert" data-test="script-draft-failed">{{ build?.sentence || "The script could not be built." }}</p>
      <p v-if="build?.detail" class="m-0 text-[length:var(--text-small)]" data-test="script-draft-detail">{{ build.detail }}<template v-if="build.try === 2"> The model was asked once more and it still failed.</template></p>
      <p v-if="build?.reason" class="m-0 text-[length:var(--text-small)]" data-test="script-draft-reason">The builder said: {{ build.reason }}</p>
      <p v-if="build?.fields?.length" class="m-0 text-[length:var(--text-small)] text-muted" data-test="script-draft-fields">The data holds only: {{ build.fields.join(', ') }}. If the field you need is missing, the source's read has to request it.</p>
      <p class="m-0 text-[length:var(--text-small)] text-muted">Ask the assistant again, in other words or for something smaller.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="script-draft-dismiss" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.script-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.script-draft.is-added { border-left-color: rgb(var(--state-success)); }
.script-draft.is-failed { border-left-color: rgb(var(--state-error)); }
.script-draft.is-gone { border-left-color: rgb(var(--border-strong)); }
.script-log { @apply m-0 flex list-none flex-col gap-1 p-0 font-mono text-[length:var(--text-micro)] text-secondary; }
.script-pre { @apply m-0 max-h-60 overflow-auto whitespace-pre-wrap break-words rounded-[var(--radius-sm)] bg-surface-hover p-2 font-mono text-[length:var(--text-small)] text-primary; }
</style>
