<script setup lang="ts">
import { RouterLink } from 'vue-router'
import BaseButton from '../../common/buttons/BaseButton.vue'
import Icon from '../../icons/Icon.vue'
import { CAPABILITY_AREA_ICON, CAPABILITY_AREA_ICON_FALLBACK } from '../../../constants/capabilities'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute } from '../../../utils/capabilities'
import type { CapabilityPanel } from '../../../types/capabilities'

// The empty chat. On a roomy screen it is the capability home: what the assistant can do here, by area, each line ready, waiting on you,
// or off. On a phone nothing is listed: one heading, one line and one button, so the first screen stays calm; the list opens from the
// button, the + menu or /can. It only reads and never changes anything.
const HEADING = 'What would you like to do?'
const HEADING_COMPACT = 'Ask the assistant'
const SUBTITLE = 'Tap a green line to put it in the message box, then press Enter. Amber needs something from you first: tap it to go and set it up.'
const SUBTITLE_COMPACT = 'Your workspace, your network and this computer.'

defineProps<{ panel: CapabilityPanel | null; compact: boolean; workspaceId?: string }>()
const emit = defineEmits<{ open: []; use: [text: string] }>()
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
      <p class="m-0 text-muted">{{ SUBTITLE }}</p>
      <div v-if="panel" class="mt-1 grid grid-cols-2 gap-2" data-test="home-areas">
        <section v-for="area in panel.areas" :key="area.id" class="rounded-[var(--radius-md)] border border-strong px-4 py-2" data-test="home-area">
          <header class="mb-0.5 flex flex-wrap items-baseline gap-x-3">
            <h4 class="m-0 flex items-center gap-2 text-[length:var(--text-body)] font-semibold text-primary">
              <Icon :name="CAPABILITY_AREA_ICON[area.id] ?? CAPABILITY_AREA_ICON_FALLBACK" size="sm" class-name="text-secondary" />{{ area.title }}
            </h4>
            <p class="m-0 min-w-0 text-[length:var(--text-small)] text-muted">{{ area.summary }}</p>
          </header>
          <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)] text-secondary">
            <li v-for="item in area.items" :key="item.label" class="flex items-center gap-2">
              <span aria-hidden="true" :class="['h-2 w-2 flex-none rounded-full', item.status === 'ready' ? 'bg-state-success' : item.status === 'needs_you' ? 'bg-state-running' : 'bg-text-decorative']"></span>
              <button v-if="item.try" type="button" class="home-line min-h-6 min-w-0 text-left" data-test="home-use" :title="item.try.trim()" @click="emit('use', item.try)">{{ item.label }}</button>
              <RouterLink v-else-if="item.fix_to && workspaceId" :to="capabilityFixRoute(item.fix_to, workspaceId)" class="home-line min-w-0" data-test="home-fix" :title="item.fix">{{ item.label }} · {{ CAPABILITY_FIX_LABEL[item.fix_to] }}</RouterLink>
              <span v-else class="min-w-0">{{ item.label }}</span>
              <span class="sr-only">{{ item.status === 'ready' ? 'ready' : item.status === 'needs_you' ? 'needs you' : 'not available' }}</span>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
/* A phone's new chat sits at the bottom, by the message box, where the eye already is; a roomy screen centres it. The roomy home must
   fit a 1280x720 laptop without scrolling (e2e/assistant-capabilities.visual.spec.ts): the chat area already pads it, so it adds no
   padding of its own, an area's summary sits beside its title, and its lines are 24px tall (a phone never shows them; it has the 44px button). */
.home-line { @apply text-secondary underline decoration-dotted underline-offset-4 hover:text-primary hover:decoration-solid focus-visible:outline-none focus-visible:ring-2; }
.assistant-home { @apply mx-auto flex w-full max-w-[64rem] flex-col gap-2; }
</style>
