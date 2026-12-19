<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import Icon from '../../icons/Icon.vue'
import CapabilityItems from './CapabilityItems.vue'
import CapabilityLook from './CapabilityLook.vue'
import { CAPABILITY_AREA_ICON, CAPABILITY_AREA_ICON_FALLBACK, CAPABILITY_FIND } from '../../../constants/capabilities'
import type { CapabilityArea, CapabilityPanel } from '../../../types/capabilities'

// The empty chat (ADR-0101). It opens minimal and the owner opens what they need. A roomy screen shows one centred column: the heading,
// one quiet line when something is worth a look, and one row of plain area names (the open one underlined). Pressing a name opens that
// area's lines beneath the row, one area at a time; the magnifier opens the sheet with its find box. A phone shows the heading, the quiet
// line and one button that opens the sheet. It only reads and never changes anything.
const HEADING = 'What would you like to do?'
const HEADING_COMPACT = 'Ask the assistant'

const props = defineProps<{ panel: CapabilityPanel | null; compact: boolean; workspaceId?: string }>()
const emit = defineEmits<{ open: []; use: [text: string, tool?: string] }>()

const openId = ref('')
const listId = useId()
// The areas may be missing from a reply the screen did not expect; the home then shows the heading only, and never breaks the chat.
const areas = computed<CapabilityArea[]>(() => props.panel?.areas ?? [])
const openArea = computed<CapabilityArea | undefined>(() => areas.value.find((a) => a.id === openId.value))
const waits = (a: CapabilityArea) => (a.items ?? []).some((i) => i.status === 'needs_you')
function toggle(id: string) {
  openId.value = openId.value === id ? '' : id
}
// A panel read again (another workspace) may no longer have the open area.
watch(
  () => props.panel,
  () => {
    if (openId.value && !openArea.value) openId.value = ''
  },
)
</script>

<template>
  <div :class="['assistant-home', compact ? 'mt-auto' : 'home-roomy']" data-test="chat-empty">
    <template v-if="compact">
      <h3 class="m-0 text-[length:var(--text-heading)] font-semibold text-primary">{{ HEADING_COMPACT }}</h3>
      <CapabilityLook v-if="panel" :items="panel.look ?? []" @use="emit('use', $event)" />
      <BaseButton variant="secondary" size="lg" icon="tool" data-test="home-open" class-name="self-start min-h-11" @click="emit('open')">What can I do here?</BaseButton>
    </template>
    <template v-else>
      <h3 class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ HEADING }}</h3>
      <template v-if="panel">
        <CapabilityLook :items="panel.look ?? []" @use="emit('use', $event)" />
        <div class="mt-2 flex items-end gap-x-5 border-b border-hairline" data-test="home-areas">
          <div class="flex min-w-0 flex-1 flex-wrap gap-x-5">
            <button
              v-for="area in areas"
              :key="area.id"
              type="button"
              :class="['home-area', { 'home-area--open': openId === area.id }]"
              :aria-expanded="openId === area.id"
              :aria-controls="listId"
              data-test="home-area"
              @click="toggle(area.id)"
            >
              <Icon :name="CAPABILITY_AREA_ICON[area.id] ?? CAPABILITY_AREA_ICON_FALLBACK" size="xs" class-name="flex-none text-faint" />
              {{ area.title }}
              <span v-if="waits(area)" aria-hidden="true" class="h-1.5 w-1.5 flex-none rounded-full bg-state-running" data-test="home-area-waits"></span>
              <span v-if="waits(area)" class="sr-only">, something needs you</span>
            </button>
          </div>
          <BaseButton variant="ghost" size="sm" icon="search" icon-only :label="CAPABILITY_FIND" data-test="home-find" class-name="mb-1 flex-none" @click="emit('open')" />
        </div>
        <div v-if="openArea" :id="listId" data-test="home-area-lines">
          <CapabilityItems :items="openArea.items ?? []" :workspace-id="workspaceId ?? ''" quiet @use="(...a) => emit('use', ...a)" />
        </div>
      </template>
    </template>
  </div>
</template>

<style scoped>
/* A phone's new chat sits at the bottom, by the message box, where the eye already is. A roomy screen keeps one centred column whose top
   stays put: an area opened beneath the row adds lines below it and never moves the heading (owner, 2026-12-03). */
.assistant-home { @apply mx-auto flex w-full max-w-[45rem] flex-col gap-2; }
.home-roomy { @apply mb-auto mt-[max(1.5rem,10vh)]; }
.home-area {
  @apply -mb-px inline-flex min-h-9 items-center gap-1.5 border-b-2 border-transparent pb-1.5 pt-1 text-[length:var(--text-small)] text-secondary hover:text-primary focus-visible:outline-none focus-visible:ring-2;
}
.home-area--open { @apply border-accent-brand text-primary; }
</style>
