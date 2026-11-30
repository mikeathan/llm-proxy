<script setup lang="ts">
import BaseButton from '../../common/buttons/BaseButton.vue'
import Icon from '../../icons/Icon.vue'
import { CAPABILITY_AREA_ICON, CAPABILITY_AREA_ICON_FALLBACK } from '../../../constants/capabilities'
import type { CapabilityPanel } from '../../../types/capabilities'

// The empty chat. On a roomy screen it is the capability home: what the assistant can do here, by area, each line ready, waiting on you,
// or off. On a phone nothing is listed: one heading, one line and one button, so the first screen stays calm; the list opens from the
// button, the + menu or /can. It only reads and never changes anything.
const HEADING = 'What would you like to do?'
const HEADING_COMPACT = 'Ask the assistant'
const SUBTITLE = 'Everything I can do here, by area. Green is ready. Amber needs something from you first.'
const SUBTITLE_COMPACT = 'Your workspace, your network and this computer.'

defineProps<{ panel: CapabilityPanel | null; compact: boolean }>()
const emit = defineEmits<{ open: [] }>()
</script>

<template>
  <div :class="['assistant-home', compact ? 'mt-auto' : 'my-auto']" data-test="chat-empty">
    <template v-if="compact">
      <h3 class="m-0 text-[length:var(--text-heading)] font-semibold text-primary">{{ HEADING_COMPACT }}</h3>
      <p class="m-0 text-muted">{{ SUBTITLE_COMPACT }}</p>
      <BaseButton variant="secondary" size="lg" icon="tool" data-test="home-open" class-name="self-start min-h-11" @click="emit('open')">
        What can I do here?<span v-if="panel" class="ml-2 font-mono text-[length:var(--text-micro)] text-state-success">{{ panel.ready }} ready</span>
      </BaseButton>
    </template>
    <template v-else>
      <h3 class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ HEADING }}</h3>
      <p class="m-0 max-w-[60ch] text-muted">{{ SUBTITLE }}</p>
      <div v-if="panel" class="grid grid-cols-2 gap-3 pt-2" data-test="home-areas">
        <section v-for="area in panel.areas" :key="area.id" class="rounded-[var(--radius-md)] border border-strong p-4" data-test="home-area">
          <h4 class="m-0 flex items-center gap-2 text-[length:var(--text-body)] font-semibold text-primary">
            <Icon :name="CAPABILITY_AREA_ICON[area.id] ?? CAPABILITY_AREA_ICON_FALLBACK" size="sm" class-name="text-secondary" />{{ area.title }}
          </h4>
          <p class="m-0 mb-2 text-[length:var(--text-small)] text-muted">{{ area.summary }}</p>
          <ul class="m-0 flex list-none flex-col gap-1.5 p-0 text-[length:var(--text-small)] text-secondary">
            <li v-for="item in area.items" :key="item.label" class="flex items-center gap-2">
              <span aria-hidden="true" :class="['h-2 w-2 flex-none rounded-full', item.status === 'ready' ? 'bg-state-success' : item.status === 'needs_you' ? 'bg-state-running' : 'bg-text-decorative']"></span>
              <span class="min-w-0">{{ item.label }}</span>
              <span class="sr-only">{{ item.status === 'ready' ? 'ready' : item.status === 'needs_you' ? 'needs you' : 'not available' }}</span>
            </li>
          </ul>
        </section>
      </div>
      <BaseButton v-if="panel" variant="ghost" size="sm" data-test="home-open" class-name="self-start" @click="emit('open')">See what each line needs</BaseButton>
    </template>
  </div>
</template>

<style scoped>
/* A phone's new chat sits at the bottom, by the message box, where the eye already is; a roomy screen centres it. */
.assistant-home { @apply mx-auto flex w-full max-w-[64rem] flex-col gap-3 py-6; }
</style>
