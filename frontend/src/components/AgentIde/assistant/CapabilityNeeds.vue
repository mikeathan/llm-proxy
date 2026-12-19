<script setup lang="ts">
import { ref, useId } from 'vue'
import CapabilityItems from './CapabilityItems.vue'
import { CAPABILITY_LOOK_HIDE, CAPABILITY_LOOK_SHOW, capabilityNeedsLine } from '../../../constants/capabilities'
import type { CapabilityItem } from '../../../types/capabilities'

// The one quiet line "N needs you · Show" and, when opened, the lines that wait on the owner from every area, each with the link to
// where it is fixed. It is the same pattern as the "worth a look" line (ADR-0101): minimal until asked. It only reads; a link opens the
// place where the owner decides, and nothing here turns anything on.
defineProps<{ items: CapabilityItem[]; workspaceId: string }>()
const emit = defineEmits<{ navigate: []; use: [text: string, tool?: string] }>()

const open = ref(false)
const regionId = useId()
</script>

<template>
  <div v-if="items.length" class="flex flex-col gap-1" data-test="capability-needs">
    <p class="m-0 flex items-center gap-2 text-[length:var(--text-small)] text-muted">
      <span aria-hidden="true" class="h-2 w-2 flex-none rounded-full bg-state-running"></span>
      <span>{{ capabilityNeedsLine(items.length) }}</span>
      <button
        type="button"
        class="inline-flex min-h-6 items-center text-secondary underline decoration-dotted underline-offset-4 hover:text-primary focus-visible:outline-none focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11"
        :aria-expanded="open"
        :aria-controls="regionId"
        data-test="capability-needs-toggle"
        @click="open = !open"
      >{{ open ? CAPABILITY_LOOK_HIDE : CAPABILITY_LOOK_SHOW }}</button>
    </p>
    <div v-if="open" :id="regionId" data-test="capability-needs-list">
      <CapabilityItems :items="items" :workspace-id="workspaceId" @navigate="emit('navigate')" @use="(...a) => emit('use', ...a)" />
    </div>
  </div>
</template>
