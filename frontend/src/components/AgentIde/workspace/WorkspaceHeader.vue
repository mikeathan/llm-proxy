<script setup lang="ts">
import { computed, onActivated, onDeactivated, onUnmounted, watchEffect } from "vue"
import type { RouteLocationNamedRaw } from "vue-router"
import { toWorkspaceAssistant, toWorkspaceFile, toWorkspaceSection } from "../../../router/routes"
import type { WorkspaceNavSection } from "../../../types/routes"
import ScrollStrip from "../../common/layout/ScrollStrip.vue"
import PageHeader from "../../common/layout/PageHeader.vue"
import StatusTag from "../../common/display/StatusTag.vue"
import { useHeaderSections } from "../../../composables/ui/useHeaderSections"

// A workspace page's header: move between its sections (real links, so each section
// is addressable and back/forward works). The page's title is the workspace; choosing another is the header chip's
// business (WorkspaceSwitcher), so there is no picker here. The chat keeps its height: there the title is for screen readers.

const props = defineProps<{
  ws: string
  section: WorkspaceNavSection
  chatRunning: boolean
  externalAccess: boolean
}>()

defineSlots<{ actions?(): unknown }>()

// On a wide screen the links move into the app header's strip (one bar, not two); on a phone they stay here.
const { target, occupied } = useHeaderSections()
const inHeader = computed(() => !!target.value)
let active = true
watchEffect(() => {
  occupied.value = active && inHeader.value
})
onActivated(() => {
  active = true
  occupied.value = inHeader.value
})
onDeactivated(() => {
  active = false
  occupied.value = false
})
onUnmounted(() => {
  occupied.value = false
})

interface SectionLink {
  id: WorkspaceNavSection
  label: string
  to: (ws: string) => RouteLocationNamedRaw
}

const SECTIONS: SectionLink[] = [
  { id: "files", label: "Files", to: (ws) => toWorkspaceFile(ws) },
  { id: "assistant", label: "Assistant", to: (ws) => toWorkspaceAssistant(ws) },
  { id: "memory", label: "Memory", to: (ws) => toWorkspaceSection(ws, "memory") },
  { id: "playbooks", label: "Playbooks", to: (ws) => toWorkspaceSection(ws, "playbooks") },
  { id: "heartbeat", label: "Heartbeat", to: (ws) => toWorkspaceSection(ws, "heartbeat") },
  { id: "settings", label: "Settings", to: (ws) => toWorkspaceSection(ws, "settings") },
]
</script>

<template>
  <div :class="props.section === 'assistant' ? 'contents' : 'flex flex-col gap-4'">
    <h1 v-if="props.section === 'assistant'" class="sr-only">{{ props.ws }}</h1>
    <PageHeader v-else eyebrow="Workspace" :title="props.ws">
      <template #actions>
        <StatusTag v-if="props.externalAccess" state="info" label="External access" />
        <slot name="actions" />
      </template>
    </PageHeader>
    <!-- The Assistant has no section links: the menu leads to the workspace, and the header strip names the chat (AssistantChat). -->
    <Teleport v-if="props.section !== 'assistant'" :to="target" :disabled="!inHeader">
    <!-- Keyed by place: moving the strip loses its scroll position, so it is made again and shows the current link. -->
    <ScrollStrip :key="inHeader ? 'header' : 'page'" label="Workspace sections" :current="props.section" class="!inline-flex max-w-full !gap-0 rounded-[var(--radius-md)] border border-control">
      <RouterLink
        v-for="(link, index) in SECTIONS"
        :key="link.id"
        :to="link.to(props.ws)"
        :aria-current="link.id === props.section ? 'page' : undefined"
        :class="[
          'inline-flex h-7 max-sm:h-11 flex-none items-center gap-1.5 whitespace-nowrap px-3 font-mono text-[length:var(--text-small)] font-medium transition-colors duration-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset',
          index > 0 ? 'border-l border-hairline' : '',
          link.id === props.section ? 'bg-surface-active text-primary' : 'text-muted hover:bg-surface-hover hover:text-primary',
        ]"
      >
        {{ link.label }}
        <span v-if="link.id === 'assistant' && props.chatRunning" class="inline-flex items-center gap-1 text-state-running">
          <span aria-hidden="true" class="h-1.5 w-1.5 rounded-full bg-state-live"></span>
          <span class="sr-only">running</span>
        </span>
      </RouterLink>
    </ScrollStrip>
    </Teleport>
  </div>
</template>
