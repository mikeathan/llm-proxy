<script setup lang="ts">
import { onMounted, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import ScriptCodeBlock from "./ScriptCodeBlock.vue"
import { ScriptsService } from "../../services/agents/scriptsService"
import type { ScriptView } from "../../types/agentHousekeeping"

// The saved script behind a panel or a chat card, shown as text on request. A script is what a panel reads by its tool name, so a panel's owner can
// always see the code that makes its numbers. `match` picks the saved scripts to show; nothing renders when none matches (a panel on a plain
// source, or a build that was never saved), and nothing is edited here: a changed script is a new build, asked for in the chat.
const props = defineProps<{ match: (s: ScriptView) => boolean }>()
const found = ref<ScriptView[]>([])
const open = ref(false)

onMounted(async () => {
  try {
    found.value = ((await ScriptsService.list()).scripts ?? []).filter(props.match)
  } catch {
    found.value = []
  }
})
</script>

<template>
  <div v-if="found.length" class="flex min-w-0 flex-col gap-1" data-test="script-code">
    <BaseButton variant="ghost" size="sm" class-name="self-start" data-test="script-code-toggle" :aria-expanded="open" @click="open = !open">{{ open ? "Hide the script" : "Show the script" }}</BaseButton>
    <template v-if="open">
      <ScriptCodeBlock v-for="s in found" :key="s.id" :code="s.code" />
    </template>
  </div>
</template>
