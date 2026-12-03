<script setup lang="ts">
import { ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { CAPABILITY_LOOK_HIDE, CAPABILITY_LOOK_SHOW, capabilityLookLine } from '../../../constants/capabilities'
import { capabilityLookRoute } from '../../../utils/capabilities'
import type { CapabilityLookItem } from '../../../types/capabilities'

// The one quiet line "N things worth a look · Show" (ADR-0101) and, when opened, the items: a sentence goes in the message box, a screen
// opens, and a note (a device's name, when) sits beside it and is never sent. Nothing shows when there is nothing to look at.
defineProps<{ items: CapabilityLookItem[] }>()
const emit = defineEmits<{ use: [text: string]; navigate: [] }>()

const open = ref(false)
const regionId = useId()
</script>

<template>
  <div v-if="items.length" class="flex flex-col gap-1" data-test="capability-look">
    <p class="m-0 flex items-center gap-2 text-[length:var(--text-small)] text-muted">
      <span aria-hidden="true" class="h-2 w-2 flex-none rounded-full bg-state-running"></span>
      <span>{{ capabilityLookLine(items.length) }}</span>
      <button
        type="button"
        class="inline-flex min-h-6 items-center text-secondary underline decoration-dotted underline-offset-4 hover:text-primary focus-visible:outline-none focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11"
        :aria-expanded="open"
        :aria-controls="regionId"
        data-test="capability-look-toggle"
        @click="open = !open"
      >{{ open ? CAPABILITY_LOOK_HIDE : CAPABILITY_LOOK_SHOW }}</button>
    </p>
    <ul v-if="open" :id="regionId" class="m-0 flex list-none flex-col p-0" data-test="capability-look-list">
      <li v-for="l in items" :key="l.text" class="flex min-h-11 items-center gap-3 border-t border-hairline first:border-t-0">
        <button
          v-if="l.say"
          type="button"
          class="min-w-0 flex-1 text-left text-primary hover:underline focus-visible:outline-none focus-visible:ring-2"
          :title="l.say"
          data-test="capability-look-use"
          @click="emit('use', l.say)"
        >{{ l.text }}</button>
        <RouterLink
          v-else-if="l.to"
          :to="capabilityLookRoute(l.to)"
          class="min-w-0 flex-1 text-primary hover:underline focus-visible:outline-none focus-visible:ring-2"
          data-test="capability-look-link"
          @click="emit('navigate')"
        >{{ l.text }}</RouterLink>
        <span v-else class="min-w-0 flex-1 text-primary">{{ l.text }}</span>
        <span v-if="l.note" class="flex-none text-[length:var(--text-small)] text-faint">{{ l.note }}</span>
      </li>
    </ul>
  </div>
</template>
