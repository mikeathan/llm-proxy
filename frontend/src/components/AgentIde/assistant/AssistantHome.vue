<script setup lang="ts">
import CapabilityLook from './CapabilityLook.vue'
import HomeIdeas from './HomeIdeas.vue'
import type { CapabilityPanel } from '../../../types/capabilities'

// The empty chat (ADR-0101, ADR-0168): the heading and one quiet line when something is worth a look. On a roomy screen the message box follows, in the
// middle of the page, with the examples under it (AssistantChat); in a narrow chat (a phone, the ask panel) the box is at the bottom and the examples are here.
const HEADING = 'What would you like to do?'

defineProps<{ panel: CapabilityPanel | null; compact: boolean }>()
const emit = defineEmits<{ open: []; use: [text: string, tool?: string] }>()
</script>

<template>
  <div :class="['flex w-full flex-col items-center gap-3 text-center', compact ? 'my-auto' : '']" data-test="chat-empty">
    <h3 class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ HEADING }}</h3>
    <CapabilityLook v-if="panel" class="w-full max-w-[32rem] [&>p]:justify-center" :items="panel.look ?? []" @use="emit('use', $event)" />
    <HomeIdeas v-if="compact" class="mt-3" :panel="panel" compact @open="emit('open')" @use="(...a) => emit('use', ...a)" />
  </div>
</template>
