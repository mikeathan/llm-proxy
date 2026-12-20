<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import McpReadEditor from "./McpReadEditor.vue"
import { blankReadForm, formOfRead, readOfForm } from "../../domain/mcpReads"
import { MCP_READ_ADD, MCP_READ_REMOVE, MCP_READS_HINT, MCP_READS_NEED_ALLOW, MCP_READS_NONE, MCP_READS_TITLE } from "../../constants/mcp"
import type { McpReadForm, McpSavedRead, McpServer } from "../../types/mcp"
import type { SourceTestAnswer } from "../../types/panels"

// The reads saved on one MCP server for scripts: each is a tool call with fixed arguments that a script can be built over. A server not set to Allow
// keeps them but a script cannot use them, and the card says so. The card only reports what the person did; the page saves and tests.
const props = defineProps<{ server: McpServer; busy: boolean; testing: boolean; test: SourceTestAnswer | null }>()
const emit = defineEmits<{ (e: "save", reads: McpSavedRead[]): void; (e: "try", read: McpSavedRead): void; (e: "clear"): void }>()

const reads = computed(() => props.server.reads ?? [])
const allowed = computed(() => props.server.trust === "allow")
const open = ref<number | "new" | null>(null)
const form = ref<McpReadForm>(blankReadForm())
const others = computed(() => reads.value.filter((_, i) => i !== open.value).map((r) => r.name))

function openNew() {
  form.value = blankReadForm()
  emit("clear")
  open.value = "new"
}
function openEdit(i: number) {
  form.value = formOfRead(reads.value[i]!)
  emit("clear")
  open.value = i
}
function close() {
  emit("clear")
  open.value = null
}
function tryIt() {
  const got = readOfForm(form.value, false)
  if ("read" in got) emit("try", got.read)
}
function save() {
  const got = readOfForm(form.value)
  if (!("read" in got)) return
  const next = open.value === "new" ? [...reads.value, got.read] : reads.value.map((r, i) => (i === open.value ? got.read : r))
  emit("save", next)
  open.value = null
}
const remove = (i: number) => emit("save", reads.value.filter((_, j) => j !== i))
</script>

<template>
  <section class="flex flex-col gap-2" :aria-label="MCP_READS_TITLE + ' (' + server.name + ')'" data-test="mcp-reads">
    <div class="flex flex-wrap items-center gap-2">
      <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ MCP_READS_TITLE }}</span>
      <BaseButton v-if="allowed && open === null" variant="ghost" size="sm" icon="plus" class-name="max-sm:!h-11" :disabled="busy || !server.tools.length" data-test="mcp-read-add" @click="openNew">{{ MCP_READ_ADD }}</BaseButton>
    </div>
    <p class="m-0 text-[length:var(--text-small)] text-faint" data-test="mcp-reads-hint">{{ allowed ? MCP_READS_HINT : MCP_READS_NEED_ALLOW }}</p>

    <ul v-if="reads.length" class="m-0 flex list-none flex-col divide-y divide-hairline p-0">
      <li v-for="(r, i) in reads" :key="r.name" class="flex flex-wrap items-center gap-x-3 gap-y-1 py-2" :data-test="'mcp-read-' + r.name">
        <span class="font-mono text-[length:var(--text-small)] text-primary">{{ r.name }}</span>
        <span class="font-mono text-[length:var(--text-micro)] text-faint">{{ r.tool }}</span>
        <span v-if="r.about" class="min-w-0 flex-1 truncate text-[length:var(--text-small)] text-muted">{{ r.about }}</span>
        <span class="ml-auto flex gap-1">
          <BaseButton variant="ghost" size="sm" icon="edit" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="'Edit read ' + r.name" :disabled="busy || !allowed" @click="openEdit(i)" />
          <BaseButton variant="ghost" size="sm" icon="trash" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="MCP_READ_REMOVE + ' ' + r.name" :disabled="busy" data-test="mcp-read-remove" @click="remove(i)" />
        </span>
      </li>
    </ul>
    <p v-else-if="allowed && open === null" class="m-0 text-[length:var(--text-small)] text-muted" data-test="mcp-reads-none">{{ MCP_READS_NONE }}</p>

    <McpReadEditor
      v-if="open !== null" v-model="form" :tools="server.tools" :testing="testing" :saving="busy" :test="test" :others="others"
      @test="tryIt" @save="save" @cancel="close"
    />
  </section>
</template>
