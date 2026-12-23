<script setup lang="ts">
import Icon from '../../icons/Icon.vue'
import CapabilityIdea from './CapabilityIdea.vue'
import { CAPABILITY_AREA_ICON_FALLBACK, CAPABILITY_IDEA_ICON } from '../../../constants/capabilities'
import type { CapabilityIdeaGroup } from '../../../types/capabilities'

// The examples, by what they are for: two beside each other where there is room, one under another on a phone.
defineProps<{ groups: CapabilityIdeaGroup[] }>()
const emit = defineEmits<{ use: [text: string, tool?: string] }>()
</script>

<template>
  <section v-for="g in groups" :key="g.id" class="flex flex-col gap-1" :aria-label="g.title" data-test="capability-ideas">
    <h3 class="m-0 flex items-center gap-2 font-sans text-[length:var(--text-body)] font-semibold text-primary">
      <Icon :name="CAPABILITY_IDEA_ICON[g.id] ?? CAPABILITY_AREA_ICON_FALLBACK" size="sm" class-name="flex-none text-faint" />{{ g.title }}
    </h3>
    <ul class="-mx-2 m-0 grid list-none grid-cols-1 gap-x-4 p-0 sm:grid-cols-2">
      <li v-for="i in g.ideas" :key="i.title" class="min-w-0"><CapabilityIdea :idea="i" @use="(...a) => emit('use', ...a)" /></li>
    </ul>
  </section>
</template>
