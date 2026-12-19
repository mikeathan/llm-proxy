<script setup lang="ts">
import { onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { ScriptsService } from "../../services/agents/scriptsService"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import type { ScriptView } from "../../types/agentHousekeeping"

// The scripts the owner added from a chat card (ADR-0152), listed with how the last run went, the script itself as text, and Remove. A panel reads a script
// by its tool name; a script whose source is gone or switched off says so, and a panel on it shows that problem instead of a reading. Nothing here
// edits a script: a changed script is a new build, asked for in the chat.
const scripts = ref<ScriptView[]>([])
const open = ref("")
const confirming = ref("")
const busy = ref(false)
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

async function remove(s: ScriptView) {
  busy.value = true
  try {
    await ScriptsService.remove(s.id)
    toast.success(`Removed the script ${s.title}.`)
    confirming.value = ""
    await load()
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
          <span class="font-mono text-[length:var(--text-micro)] text-muted">{{ s.tool }} · {{ s.source }} · {{ s.read }}</span>
          <span v-if="s.gone" class="text-state-error" data-test="saved-script-gone">Its source is gone or switched off.</span>
          <span v-else-if="s.problem" class="text-state-error" data-test="saved-script-problem">{{ s.problem }}</span>
          <span v-else-if="s.last_run" class="text-muted" data-test="saved-script-ok">Last run worked</span>
          <span v-else class="text-muted">Not run yet</span>
        </div>
        <p class="m-0 text-muted break-words">{{ s.request }}</p>
        <div class="flex flex-wrap gap-2">
          <BaseButton variant="ghost" size="sm" class-name="min-h-11" data-test="saved-script-show" :aria-expanded="open === s.id" @click="open = open === s.id ? '' : s.id">{{ open === s.id ? "Hide the script" : "Show the script" }}</BaseButton>
          <BaseButton v-if="confirming !== s.id" variant="ghost" size="sm" class-name="min-h-11" data-test="saved-script-remove" @click="confirming = s.id">Remove</BaseButton>
          <template v-else>
            <BaseButton variant="danger" size="sm" class-name="min-h-11" :disabled="busy" data-test="saved-script-confirm" @click="remove(s)">Remove it</BaseButton>
            <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="busy" @click="confirming = ''">Keep it</BaseButton>
          </template>
        </div>
        <pre v-if="open === s.id" class="m-0 max-h-60 overflow-auto whitespace-pre-wrap break-words rounded-[var(--radius-sm)] bg-surface-hover p-2 font-mono text-[length:var(--text-small)] text-primary" data-test="saved-script-code">{{ s.code }}</pre>
      </li>
    </ul>
  </section>
</template>
