<script setup lang="ts">
import { computed } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import CapabilityIdea from './CapabilityIdea.vue'
import CapabilityLook from './CapabilityLook.vue'
import { CAPABILITY_AREA_ICON_FALLBACK, CAPABILITY_HOME_IDEAS, CAPABILITY_IDEA_ICON, CAPABILITY_SEE_ALL } from '../../../constants/capabilities'
import { homeIdeas } from '../../../utils/capabilities'
import type { CapabilityPanel } from '../../../types/capabilities'

// The empty chat (ADR-0101, amended). A roomy screen shows one centred column: the heading, one quiet line when something is worth a look, a few examples
// as plain text, one for each purpose, and the way to all of them. A phone shows the heading, the quiet line and one button. Everything else is in the
// sheet, the one place to browse. It only reads and never changes anything.
const HEADING = 'What would you like to do?'
const HEADING_COMPACT = 'Ask the assistant'

const props = defineProps<{ panel: CapabilityPanel | null; compact: boolean }>()
const emit = defineEmits<{ open: []; use: [text: string, tool?: string] }>()
// The ideas may be missing from a reply the screen did not expect; the home then shows the heading and the button, and never breaks the chat.
const ideas = computed(() => homeIdeas(props.panel?.ideas ?? [], CAPABILITY_HOME_IDEAS))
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
        <ul v-if="ideas.length" class="-mx-2 m-0 mt-2 grid list-none grid-cols-2 gap-x-4 p-0" data-test="home-ideas">
          <li v-for="i in ideas" :key="i.title" class="min-w-0"><CapabilityIdea :idea="i" brief :icon="CAPABILITY_IDEA_ICON[i.group] ?? CAPABILITY_AREA_ICON_FALLBACK" @use="(...a) => emit('use', ...a)" /></li>
        </ul>
        <BaseButton variant="ghost" size="sm" icon="search" data-test="home-open" class-name="-ml-3 self-start" @click="emit('open')">{{ CAPABILITY_SEE_ALL }}</BaseButton>
      </template>
    </template>
  </div>
</template>

<style scoped>
/* A phone's new chat sits at the bottom, by the message box, where the eye already is. A roomy screen keeps one centred column whose top
   stays put (owner, 2026-12-03). */
.assistant-home { @apply mx-auto flex w-full max-w-[45rem] flex-col gap-2; }
.home-roomy { @apply mb-auto mt-[max(1.5rem,10vh)]; }
</style>
