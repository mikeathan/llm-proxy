<script setup lang="ts">
import { onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import ScriptCodeBlock from "./ScriptCodeBlock.vue"
import PanelDraftCard from "../AgentIde/assistant/PanelDraftCard.vue"
import { ScriptsService } from "../../services/agents/scriptsService"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import type { ScriptView } from "../../types/agentHousekeeping"
import type { PanelDef, PanelDraftCard as PanelDraft } from "../../types/panels"

// The scripts the owner added from a chat card (ADR-0152), listed with how the last run went, the script itself as text, and Remove. A panel reads a script
// by its tool name; a script whose source is gone or switched off says so, and a panel on it shows that problem instead of a reading. Nothing here
// edits a script: a changed script is a new build, asked for in the chat.
const scripts = ref<ScriptView[]>([])
const open = ref("")
const confirming = ref("")
const busy = ref(false)
// The panel drafted over a script, drawn by the same card the chat uses (preview, then Add with the passphrase); nothing is saved by drafting.
const drafts = ref<Record<string, PanelDraft>>({})
const drafting = ref("")
const draftProblem = ref<Record<string, string>>({})
const toast = useToast()
const refresh = useAgentsRefresh()

async function load() {
  try {
    scripts.value = (await ScriptsService.list()).scripts ?? []
  } catch {
    scripts.value = []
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

async function remove(s: ScriptView) {
  busy.value = true
  try {
    await ScriptsService.remove(s.id)
    toast.success(`Removed the script ${s.title}, and the panels that showed only it.`)
    confirming.value = ""
    // The panels that read only this script went with it: every list on the page (this one, Panels, Recent changes) reads itself again.
    refresh.bump()
  } catch (e) {
    toast.error(errorMessage(e, "The script was not removed."))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section v-if="scripts.length" class="flex flex-col gap-1 rounded-[var(--radius-md)] bg-surface-raised p-3" data-test="saved-scripts" aria-label="Scripts">
    <p class="m-0 text-[length:var(--text-small)] font-medium text-secondary">Scripts · a panel reads each by its name</p>
    <ul class="m-0 flex list-none flex-col gap-2 p-0">
      <li v-for="s in scripts" :key="s.id" class="flex flex-col gap-1 text-[length:var(--text-small)]" data-test="saved-script-row">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span class="font-medium text-primary">{{ s.title }}</span>
          <span class="font-mono text-[length:var(--text-micro)] text-muted">{{ s.tool }} · {{ s.source }} · {{ s.read }}<template v-if="s.source_kind === 'mcp'"> (MCP)</template></span>
          <span v-if="s.gone" class="text-state-error" data-test="saved-script-gone">{{ s.source_kind === 'mcp' ? 'Its server is off, not set to Allow, or its read is gone.' : 'Its source is gone or switched off.' }}</span>
          <span v-else-if="s.problem" class="text-state-error" data-test="saved-script-problem">{{ s.problem }}</span>
          <span v-else-if="s.last_run" class="text-muted" data-test="saved-script-ok">Last run worked</span>
          <span v-else class="text-muted">Not run yet</span>
        </div>
        <p class="m-0 text-muted break-words">{{ s.request }}</p>
        <div class="flex flex-wrap gap-2">
          <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="saved-script-show" :aria-expanded="open === s.id" @click="open = open === s.id ? '' : s.id">{{ open === s.id ? "Hide the script" : "Show the script" }}</BaseButton>
          <BaseButton variant="primary" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="drafting === s.id || !!s.gone" data-test="saved-script-panel" @click="showPanel(s)">{{ drafting === s.id ? "Drafting…" : "Show it in a panel" }}</BaseButton>
          <BaseButton v-if="confirming !== s.id" variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" data-test="saved-script-remove" @click="confirming = s.id">Remove</BaseButton>
          <template v-else>
            <BaseButton variant="danger" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="busy" data-test="saved-script-confirm" @click="remove(s)">Remove it</BaseButton>
            <BaseButton variant="ghost" size="sm" class-name="min-h-11 sm:min-h-0" :disabled="busy" @click="confirming = ''">Keep it</BaseButton>
            <span class="self-center text-muted" data-test="saved-script-confirm-note">Panels that show only this script are removed with it.</span>
          </template>
        </div>
        <p v-if="draftProblem[s.id]" class="m-0 text-state-error" role="alert" data-test="saved-script-panel-error">{{ draftProblem[s.id] }}</p>
        <PanelDraftCard v-if="drafts[s.id]" :card="drafts[s.id]!" @dismiss="closeDraft(s.id)" />
        <ScriptCodeBlock v-if="open === s.id" :code="s.code" test-id="saved-script-code" />
      </li>
    </ul>
  </section>
</template>
