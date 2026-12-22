<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import ScriptCodeBlock from "./ScriptCodeBlock.vue"
import ChoiceValues from "../panels/ChoiceValues.vue"
import PanelDraftCard from "../AgentIde/assistant/PanelDraftCard.vue"
import RemovedItems from "./RemovedItems.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import { ScriptsService } from "../../services/agents/scriptsService"
import { PanelsService } from "../../services/agents/panelsService"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useLastWorkspace } from "../../composables/ui/useLastWorkspace"
import { stageDraft } from "../../composables/assistant/useComposerDraft"
import { useUndoOffer } from "../../composables/agents/useUndoOffer"
import { useToast } from "../../composables/useToast"
import { useConfirm } from "../../composables/ui/useConfirm"
import { newestFirst, removeScriptsQuestion, removedWords } from "../../domain/scripts"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { SCRIPTS_EMPTY, SCRIPTS_EMPTY_HINT, SCRIPTS_KEPT, SCRIPTS_NO_DATE, SCRIPTS_SELECT_ALL, scriptsRemoveSelected, scriptsSelected } from "../../constants/scripts"
import { errorMessage } from "../../utils/errors"
import { setScriptTarget } from "../../utils/assistant/scriptChange"
import { toWorkspaceAssistant, toWorkspaces } from "../../router/routes"
import type { OverflowMenuItem } from "../../types/ui"
import type { ScriptView } from "../../types/agentHousekeeping"
import type { PanelDef, PanelDraftCard as PanelDraft } from "../../types/panels"

// Agents · Tools · Scripts: the scripts the owner added from a chat card (ADR-0152), the newest first, listed with how the last run went, the script itself as text, and Remove. A panel reads a script
// by its tool name; a script whose source is gone or switched off says so, and a panel on it shows that problem instead of a reading. The owner can
// switch a script off and on and rename it (the id a panel reads by stays), and each change, a removal included, carries an Undo (ADR-0110). Its
// code is never edited here: "Change it" opens the assistant with the request filled in and the build tool named, and the build card it leads to offers to
// replace this script (same id, so its panels keep reading it) instead of adding a new one. Each row can be ticked, and the ticked ones go in one press
// with one Undo.
const scripts = ref<ScriptView[]>([])
const limit = ref(0)
// Every script added is kept until it is removed, whether or not a panel shows it, so the list says how many there are and which are on none.
const unused = computed(() => scripts.value.filter((s) => !s.panels?.length).length)
const open = ref("")
const confirming = ref("")
const busy = ref(false)
// The panel drafted over a script, drawn by the same card the chat uses (preview, then Add with the passphrase); nothing is saved by drafting.
const drafts = ref<Record<string, PanelDraft>>({})
const drafting = ref("")
const draftProblem = ref<Record<string, string>>({})
const changing = ref("")
const renaming = ref("")
const draftTitle = ref("")
const toast = useToast()
const router = useRouter()
const { lastWorkspace } = useLastWorkspace()
const undo = useUndoOffer()
const { confirm } = useConfirm()
const loading = ref(true)
const failed = ref("")
// The ticked scripts, held by id and read against the list, so one that is gone (removed elsewhere) is never counted or sent.
const ticked = ref<Set<string>>(new Set())
const selected = computed(() => scripts.value.filter((s) => ticked.value.has(s.id)))
const allSelected = computed(() => selected.value.length > 0 && selected.value.length === scripts.value.length)
const selectAll = (on: boolean) => { ticked.value = on ? new Set(scripts.value.map((s) => s.id)) : new Set() }
function tick(id: string, on: boolean) {
  const next = new Set(ticked.value)
  if (on) next.add(id)
  else next.delete(id)
  ticked.value = next
}
const refresh = useAgentsRefresh()

async function load() {
  try {
    const answer = await ScriptsService.list()
    scripts.value = newestFirst(answer.scripts ?? [])
    limit.value = answer.max ?? 0
    failed.value = ""
  } catch (e) {
    failed.value = errorMessage(e, "The scripts could not be read.")
  } finally {
    loading.value = false
  }
}
onMounted(() => void load())
watch(refresh.tick, () => void load())

async function showPanel(s: ScriptView) {
  drafting.value = s.id
  draftProblem.value = { ...draftProblem.value, [s.id]: "" }
  try {
    const panel: PanelDef = await ScriptsService.panel(s.id)
    drafts.value = { ...drafts.value, [s.id]: { key: `script|${s.id}|${panel.id}`, conversationId: "", workspace_id: "", panel } }
  } catch (e) {
    draftProblem.value = { ...draftProblem.value, [s.id]: errorMessage(e, "The panel could not be drafted.") }
  } finally {
    drafting.value = ""
  }
}

function closeDraft(id: string) {
  const { [id]: _gone, ...rest } = drafts.value
  drafts.value = rest
}

/** Removes the scripts in one save. The panels that read only them go too: every list (this one, Panels, Recently removed) reads itself again, and one Undo brings scripts and panels back. */
async function remove(list: readonly ScriptView[]) {
  busy.value = true
  try {
    await undo.aroundMany(async () => {
      try {
        const gone = await ScriptsService.remove(list.map((s) => s.id))
        confirming.value = ""
        ticked.value = new Set()
        refresh.bump()
        // Scripts first: a panel comes back onto a script that is there.
        return [...gone.scripts.map((name) => ({ kind: "script" as const, name })), ...gone.panels.map((name) => ({ kind: "panel" as const, name }))]
      } catch (e) {
        toast.error(errorMessage(e, "Nothing was removed."))
        return null
      }
    }, removedWords(list))
  } finally {
    busy.value = false
  }
}

async function removeSelected() {
  const list = selected.value
  if (list.length && (await confirm({ ...removeScriptsQuestion(list), type: "warning" }))) await remove(list)
}

/** Switches a script off or on, or renames it, as one change the notice can undo. */
async function change(s: ScriptView, what: { off?: boolean; title?: string }, message: string): Promise<boolean> {
  busy.value = true
  try {
    return await undo.around("script", s.id, async () => {
      try {
        await ScriptsService.update(s.id, what)
        refresh.bump()
        return true
      } catch (e) {
        toast.error(errorMessage(e, "The script was not changed."))
        return false
      }
    }, message)
  } finally {
    busy.value = false
  }
}

const switchOff = (s: ScriptView) => change(s, { off: !s.off }, s.off ? `${s.title} is on again.` : `${s.title} is switched off: panels on it show that until you switch it on.`)

// The sentence "Change it" puts in the assistant's box: the source and read are named, so the model needs no guess, and the old request is cut to stay
// inside what the build tool takes. The owner finishes the sentence and sends it; nothing is sent from here.
// The build takes at most 600 characters of request: with the fixed words (about 230) these two budgets leave about 200 for what the owner adds.
const CHANGE_REQUEST_RUNES = 150
const CHANGE_KEYS_RUNES = 100

/** The keys of the script's answer that panels read it by: the builder never sees the old code, so without them a rebuild would print other keys and blank those panels. */
async function panelKeys(s: ScriptView): Promise<string[]> {
  try {
    const mine = (await PanelsService.list()).panels.flatMap((p) => p.pieces).filter((pc) => pc.tool === s.tool)
    const all = mine.flatMap((pc) => [pc.path, pc.label, pc.value, pc.x, pc.time, ...(pc.columns ?? []).map((col) => col.path)])
    return [...new Set(all.filter((k): k is string => !!k))]
  } catch {
    return []
  }
}

function changeSentence(s: ScriptView, keys: string[]): string {
  const was = Array.from(s.request).slice(0, CHANGE_REQUEST_RUNES).join("")
  const list = Array.from(keys.join(", ")).slice(0, CHANGE_KEYS_RUNES).join("")
  const keep = list ? ` Keep printing these keys, so its panels keep working: ${list}.` : ""
  return `Build a script over my ${s.source} source, read ${s.read}: ${was}.${keep} Change it so that `
}

async function changeIt(s: ScriptView) {
  if (changing.value) return
  const ws = lastWorkspace.value
  if (!ws) {
    void router.push(toWorkspaces())
    toast.info("Open a workspace, then press Change it again: the assistant is opened from there.")
    return
  }
  // The panels are read first, so a second press meanwhile would stage the sentence twice (a kept-alive chat adds each one to its box).
  changing.value = s.id
  try {
    const keys = await panelKeys(s)
    setScriptTarget({ id: s.id, title: s.title, source: s.source })
    stageDraft(ws, changeSentence(s, keys), "propose_script_source")
    void router.push(toWorkspaceAssistant(ws))
  } finally {
    changing.value = ""
  }
}

// Switching a script off or on, renaming it and removing it are not what the row is for, so they sit in its ⋯ menu; Remove still asks again below the row.
const menuOf = (s: ScriptView): OverflowMenuItem[] => [
  { id: "toggle", label: s.off ? "Switch on" : "Switch off", disabled: busy.value, dataTest: "saved-script-toggle" },
  { id: "rename", label: "Rename", dataTest: "saved-script-rename" },
  { id: "remove", label: "Remove", danger: true, separated: true, dataTest: "saved-script-remove" },
]

function pickMenu(s: ScriptView, id: string) {
  if (id === "toggle") void switchOff(s)
  else if (id === "rename") startRename(s)
  else if (id === "remove") confirming.value = s.id
}

function startRename(s: ScriptView) {
  renaming.value = s.id
  draftTitle.value = s.title
}

async function saveRename(s: ScriptView) {
  const title = draftTitle.value.trim()
  if (!title || title === s.title) {
    renaming.value = ""
    return
  }
  if (await change(s, { title }, `Renamed to ${title}.`)) renaming.value = ""
}
</script>

<template>
  <div class="flex flex-col gap-3">
  <LoadingState v-if="loading" label="Reading the scripts" :rows="2" />
  <ErrorState v-else-if="failed && !scripts.length" title="The scripts could not be read" :cause="failed" next="Reload the page." data-test="saved-scripts-failed" />
  <EmptyState v-else-if="!scripts.length" :title="SCRIPTS_EMPTY" :body="SCRIPTS_EMPTY_HINT" data-test="saved-scripts-empty" />
  <section v-else class="flex flex-col gap-2" data-test="saved-scripts" aria-label="Scripts">
    <p class="m-0 text-[length:var(--text-small)] font-medium text-secondary" data-test="saved-scripts-count">Scripts · {{ scripts.length }}<template v-if="limit"> of {{ limit }}</template> saved<template v-if="unused"> · {{ unused }} on no panel</template></p>
    <p class="m-0 text-[length:var(--text-small)] text-muted">{{ SCRIPTS_KEPT }}</p>
    <div class="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 sm:min-h-8" role="toolbar" aria-label="Selected scripts" data-test="saved-scripts-toolbar">
      <label class="flex min-h-11 cursor-pointer items-center gap-3 px-3 text-[length:var(--text-small)] text-primary sm:min-h-6">
        <input type="checkbox" class="h-4 w-4 flex-none cursor-pointer focus-visible:outline-none focus-visible:ring-2" :checked="allSelected" :indeterminate="selected.length > 0 && !allSelected" data-test="saved-scripts-all" @change="selectAll(($event.target as HTMLInputElement).checked)" />
        {{ SCRIPTS_SELECT_ALL }}
      </label>
      <span role="status" class="font-mono text-[length:var(--text-small)] tabular-nums text-muted">{{ selected.length ? scriptsSelected(selected.length) : "" }}</span>
      <BaseButton v-if="selected.length" variant="danger" size="sm" icon="trash" class-name="ml-auto min-h-11 sm:min-h-0" :disabled="busy" data-test="saved-scripts-remove-selected" @click="removeSelected">{{ scriptsRemoveSelected(selected.length) }}</BaseButton>
    </div>
    <ul class="m-0 flex list-none flex-col divide-y divide-hairline rounded-[var(--radius-md)] border border-hairline p-0">
      <li v-for="s in scripts" :key="s.id" class="flex gap-3 px-3 py-3 text-[length:var(--text-small)]" data-test="saved-script-row">
        <label class="-my-2 flex flex-none cursor-pointer items-start py-2 max-sm:min-w-6">
          <input type="checkbox" class="mt-0.5 h-4 w-4 cursor-pointer focus-visible:outline-none focus-visible:ring-2" :checked="ticked.has(s.id)" :aria-label="`Select ${s.title}`" data-test="saved-script-tick" @change="tick(s.id, ($event.target as HTMLInputElement).checked)" />
        </label>
        <div class="flex min-w-0 flex-1 flex-col gap-1">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span class="font-medium text-primary break-words">{{ s.title }}</span>
          <span v-if="s.off" class="rounded-[var(--radius-sm)] bg-surface-sunken px-1.5 text-[length:var(--text-micro)] text-secondary" data-test="saved-script-off">Switched off</span>
          <span class="font-mono text-[length:var(--text-micro)] text-muted">{{ s.tool }} · {{ s.source }} · {{ s.read }}<template v-if="s.source_kind === 'mcp'"> (MCP)</template><template v-if="s.source_kind === 'mcp-calls'"> (MCP calls)</template></span>
          <span v-if="s.gone" class="text-state-error" data-test="saved-script-gone">{{ s.source_kind === 'mcp-calls' ? 'A server it calls is off or not set to Allow.' : s.source_kind === 'mcp' ? 'Its server is off, not set to Allow, or its read is gone.' : 'Its source is gone or switched off.' }}</span>
          <span v-else-if="s.problem" class="text-state-error" data-test="saved-script-problem">{{ s.problem }}</span>
          <span v-else-if="s.last_run" class="text-muted" data-test="saved-script-ok">Last run worked</span>
          <span v-else class="text-muted">Not run yet</span>
          <span class="text-[length:var(--text-micro)] text-faint sm:ml-auto" :title="s.saved_at ? formatAbsoluteTime(s.saved_at) : undefined" data-test="saved-script-when">{{ s.saved_at ? `Built ${formatRelativeTime(s.saved_at)}` : SCRIPTS_NO_DATE }}</span>
        </div>
        <p v-if="s.request !== s.title" class="m-0 text-muted break-words">{{ s.request }}</p>
        <p class="m-0 text-[length:var(--text-small)] text-secondary break-words" data-test="saved-script-panels">{{ s.panels?.length ? `Shown by ${s.panels.join(", ")}` : "On no panel" }}</p>
        <ChoiceValues v-if="s.choices?.length" :choices="s.choices" />
        <form v-if="renaming === s.id" class="flex flex-wrap items-center gap-2" data-test="saved-script-rename-form" @submit.prevent="saveRename(s)">
          <input v-model="draftTitle" type="text" maxlength="60" class="form-control min-h-11 min-w-0 flex-1 sm:min-h-9" :aria-label="`New title for ${s.title}`" data-test="saved-script-title-input" />
          <BaseButton type="submit" variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="busy" data-test="saved-script-title-save">Save</BaseButton>
          <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="busy" @click="renaming = ''">Cancel</BaseButton>
        </form>
        <div class="flex flex-wrap items-center gap-2">
          <BaseButton :variant="s.panels?.length ? 'secondary' : 'primary'" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="drafting === s.id || !!s.gone || !!s.off" data-test="saved-script-panel" @click="showPanel(s)">{{ drafting === s.id ? "Drafting…" : "Show it in a panel" }}</BaseButton>
          <BaseButton variant="secondary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="!!s.gone || !!changing" data-test="saved-script-change" @click="changeIt(s)">Change it</BaseButton>
          <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="saved-script-show" :aria-expanded="open === s.id" @click="open = open === s.id ? '' : s.id">{{ open === s.id ? "Hide the script" : "Show the script" }}</BaseButton>
          <OverflowMenu :label="`More for ${s.title}`" :items="menuOf(s)" data-test="saved-script-menu" @select="pickMenu(s, $event)" />
        </div>
        <div v-if="confirming === s.id" class="flex flex-wrap items-center gap-2">
          <BaseButton variant="danger" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="busy" data-test="saved-script-confirm" @click="remove([s])">Remove it</BaseButton>
          <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="busy" @click="confirming = ''">Keep it</BaseButton>
          <span class="text-muted" data-test="saved-script-confirm-note">Panels that show only this script are removed with it.</span>
        </div>
        <p v-if="draftProblem[s.id]" class="m-0 text-state-error" role="alert" data-test="saved-script-panel-error">{{ draftProblem[s.id] }}</p>
        <PanelDraftCard v-if="drafts[s.id]" :card="drafts[s.id]!" @dismiss="closeDraft(s.id)" />
        <ScriptCodeBlock v-if="open === s.id" :code="s.code" test-id="saved-script-code" />
        </div>
      </li>
    </ul>
  </section>
  <RemovedItems kind="script" label="scripts" />
  </div>
</template>
