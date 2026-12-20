<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { useMcpServers } from "../../../composables/agents/useMcpServers"
import { stageDraft } from "../../../composables/assistant/useComposerDraft"
import {
  MCP_READ_DRAFT_BUILD, MCP_READ_DRAFT_CLOSE, MCP_READ_DRAFT_GONE, MCP_READ_DRAFT_NOT_NOW, MCP_READ_DRAFT_NOTE, MCP_READ_DRAFT_SAVE, MCP_READ_DRAFT_SAVE_FAILED,
  MCP_READ_DRAFT_SAVED_NEXT, MCP_READ_DRAFT_SAVED_TITLE, MCP_READ_DRAFT_SENTENCE, MCP_READ_DRAFT_TAKEN, MCP_READ_DRAFT_TITLE,
} from "../../../constants/mcp"
import type { McpReadDraftCard } from "../../../types/agentHousekeeping"

// An MCP read the assistant drafted for a script to be built over. The tool and the arguments shown are the call the tool already tried once, as plain
// text (never the model's words about it): saving them is the owner's step-up approval of exactly this call, and the assistant cannot press it. The
// server's reads are read again just before saving, so a list that changed meanwhile is never overwritten.
const props = defineProps<{ card: McpReadDraftCard }>()
const emit = defineEmits<{ dismiss: []; saved: [] }>()

const { answer, load, saveReads, actionError, saving } = useMcpServers()
const failure = ref("")
const savedHere = ref(false)
// Covers the reload before the save too, which `saving` does not, so a double press sends one write.
const busy = ref(false)

const read = computed(() => props.card.read)
const argsText = computed(() => JSON.stringify(read.value.args ?? {}, null, 2))
const stored = computed(() => answer.value?.servers.find((s) => s.name === props.card.server)?.reads?.find((r) => r.name === read.value.name))
// The same call already saved (also after a reload) is this read saved, so Save is never offered twice.
const alreadySaved = computed(() => !!stored.value && stored.value.tool === read.value.tool && JSON.stringify(stored.value.args ?? {}) === JSON.stringify(read.value.args ?? {}))
const saved = computed(() => savedHere.value || !!props.card.saved || alreadySaved.value)
const title = computed(() => (saved.value ? MCP_READ_DRAFT_SAVED_TITLE : MCP_READ_DRAFT_TITLE))

async function save() {
  if (busy.value) return
  busy.value = true
  failure.value = ""
  try {
    await saveOnce()
  } finally {
    busy.value = false
  }
}

async function saveOnce() {
  await load()
  const server = answer.value?.servers.find((s) => s.name === props.card.server)
  if (!server) {
    failure.value = MCP_READ_DRAFT_GONE
    return
  }
  const reads = server.reads ?? []
  if (reads.some((r) => r.name === read.value.name)) {
    failure.value = MCP_READ_DRAFT_TAKEN(read.value.name)
    return
  }
  if (await saveReads(server, [...reads, read.value])) {
    savedHere.value = true
    emit("saved")
  } else failure.value = actionError.value || MCP_READ_DRAFT_SAVE_FAILED
}

function build() {
  stageDraft(props.card.workspace_id, MCP_READ_DRAFT_SENTENCE(props.card.server, read.value.name), "propose_script_source")
}
</script>

<template>
  <section class="mcp-read-draft" :class="{ 'is-saved': saved }" role="group" :aria-label="title" data-test="mcp-read-draft-card">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="saved ? 'text-state-success' : 'text-state-running'">{{ title }}</p>
    <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="mcp-read-draft-about">{{ read.about || read.name }}</p>
    <p class="m-0 break-all font-mono text-[length:var(--text-micro)] text-muted" data-test="mcp-read-draft-call">{{ card.server }} · {{ read.name }} · {{ read.tool }}</p>
    <pre class="m-0 max-h-40 overflow-auto whitespace-pre-wrap break-all rounded-[var(--radius-sm)] bg-canvas p-2 font-mono text-[length:var(--text-small)] text-secondary" data-test="mcp-read-draft-args">{{ argsText }}</pre>

    <template v-if="saved">
      <p class="m-0 text-secondary" data-test="mcp-read-draft-saved">{{ MCP_READ_DRAFT_SAVED_NEXT }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="mcp-read-draft-build" @click="build">{{ MCP_READ_DRAFT_BUILD }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">{{ MCP_READ_DRAFT_CLOSE }}</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-secondary">{{ MCP_READ_DRAFT_NOTE }}</p>
      <p v-if="failure" class="m-0 text-state-error" role="alert" data-test="mcp-read-draft-error">{{ failure }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="saving || busy" data-test="mcp-read-draft-save" @click="save">{{ MCP_READ_DRAFT_SAVE }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="saving" data-test="mcp-read-draft-dismiss" @click="emit('dismiss')">{{ MCP_READ_DRAFT_NOT_NOW }}</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.mcp-read-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.mcp-read-draft.is-saved { border-left-color: rgb(var(--state-success)); }
</style>
