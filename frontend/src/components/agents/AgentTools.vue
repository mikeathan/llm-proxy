<script setup lang="ts">
import { computed } from "vue"
import { useRoute, useRouter } from "vue-router"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import AgentMcp from "./AgentMcp.vue"
import AgentSources from "./AgentSources.vue"
import AgentPanels from "./AgentPanels.vue"
import SavedScripts from "./SavedScripts.vue"
import { AGENTS_TOOLS_LABEL, AGENTS_TOOLS_OPTIONS } from "../../constants/agentTools"
import { toAgentsTools } from "../../router/routes"
import { AGENTS_TOOLS_SECTIONS } from "../../types/routes"
import type { AgentsToolsSection } from "../../types/routes"

// Agents · Tools: what the agents can reach, one part at a time so a long list never pushes the next one out of sight: the MCP servers (ADR-0069),
// the HTTP sources, the scripts the assistant built over them, and the dashboard panels made from all three. The open part is in the address (`?section=`), so a link and the back button work.
// The page only controls; what the agents did with a tool is in the run's steps and the Agent activity card. An MCP server change and a panel save need
// the passphrase (the shared client asks); a source change or test needs only the sign-in (ADR-0150). Each says so in a notice that carries Undo.
const route = useRoute()
const router = useRouter()
const section = computed<AgentsToolsSection>(() => {
  const s = route.query.section
  return typeof s === "string" && (AGENTS_TOOLS_SECTIONS as readonly string[]).includes(s) ? (s as AgentsToolsSection) : "servers"
})
const open = (value: string) => void router.push(toAgentsTools(value as AgentsToolsSection))
</script>

<template>
  <div class="flex flex-col gap-4" data-test="agent-tools">
    <SegmentedControl :model-value="section" :options="AGENTS_TOOLS_OPTIONS" :label="AGENTS_TOOLS_LABEL" variant="compact" @update:model-value="open" />
    <AgentSources v-if="section === 'sources'" />
    <SavedScripts v-else-if="section === 'scripts'" />
    <AgentPanels v-else-if="section === 'panels'" />
    <AgentMcp v-else />
  </div>
</template>
