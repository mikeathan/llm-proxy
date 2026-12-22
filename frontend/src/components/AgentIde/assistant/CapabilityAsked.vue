<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { CAPABILITY_ASKED_HINT, CAPABILITY_ASKED_TITLE } from '../../../constants/capabilities'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute } from '../../../utils/capabilities'
import type { CapabilityAsked } from '../../../types/capabilities'

// What the owner asked the assistant to set up that it could not, with a link where the tool behind it is turned on.
defineProps<{ asked: CapabilityAsked[]; workspaceId: string }>()
const emit = defineEmits<{ navigate: [] }>()
</script>

<template>
  <section class="flex flex-col gap-2" data-test="capability-asked">
    <h3 class="m-0 text-[length:var(--text-small)] font-semibold text-secondary">{{ CAPABILITY_ASKED_TITLE }}</h3>
    <p class="m-0 text-[length:var(--text-small)] text-muted">{{ CAPABILITY_ASKED_HINT }}</p>
    <ul class="m-0 flex list-none flex-col gap-1 p-0">
      <li v-for="a in asked" :key="a.text" class="flex flex-wrap items-baseline justify-between gap-x-3 text-[length:var(--text-small)]">
        <span class="text-secondary">{{ a.text }}</span><span class="font-mono text-muted">×{{ a.count }}</span>
        <RouterLink v-if="a.fix_to" :to="capabilityFixRoute(a.fix_to, workspaceId)" class="inline-flex min-h-11 w-full items-center text-accent-info-text underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2" data-test="capability-asked-link" @click="emit('navigate')">{{ CAPABILITY_FIX_LABEL[a.fix_to] }}</RouterLink>
      </li>
    </ul>
  </section>
</template>
