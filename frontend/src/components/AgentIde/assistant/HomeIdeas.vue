<script setup lang="ts">
import { computed } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import Icon from '../../icons/Icon.vue'
import { CAPABILITY_AREA_ICON_FALLBACK, CAPABILITY_HOME_IDEAS, CAPABILITY_HOME_IDEAS_PHONE, CAPABILITY_IDEA_ICON, CAPABILITY_SEE_ALL } from '../../../constants/capabilities'
import { homeIdeas, ideaPick } from '../../../utils/capabilities'
import type { CapabilityPanel } from '../../../types/capabilities'

// The new chat's examples, one for each purpose, as small buttons by the message box, and the way to all of them (ADR-0101, ADR-0168). One puts its
// sentence in the box; nothing is sent. The whole sentence is the button's tooltip and its description for a screen reader.
const props = defineProps<{ panel: CapabilityPanel | null; compact: boolean }>()
const emit = defineEmits<{ open: []; use: [text: string, tool?: string] }>()
// The ideas may be missing from a reply the screen did not expect; only the button to the full list shows then.
const ideas = computed(() => homeIdeas(props.panel?.ideas ?? [], props.compact ? CAPABILITY_HOME_IDEAS_PHONE : CAPABILITY_HOME_IDEAS))
</script>

<template>
  <div class="flex flex-col items-center gap-3">
    <ul v-if="ideas.length" class="m-0 flex list-none flex-wrap justify-center gap-2 p-0" data-test="home-ideas">
      <li v-for="i in ideas" :key="i.title">
        <button type="button" class="idea" :title="i.say.trim()" data-test="capability-idea" @click="emit('use', ...ideaPick(i))">
          <Icon :name="CAPABILITY_IDEA_ICON[i.group] ?? CAPABILITY_AREA_ICON_FALLBACK" size="sm" class-name="flex-none text-faint" />{{ i.title }}
        </button>
      </li>
    </ul>
    <BaseButton variant="ghost" size="lg" class-name="!font-sans !text-[length:var(--text-body)] !text-primary" data-test="home-open" @click="emit('open')">{{ CAPABILITY_SEE_ALL }}<Icon name="chevron-right" size="sm" class-name="text-faint" /></BaseButton>
  </div>
</template>

<style scoped>
.idea { @apply inline-flex min-h-9 items-center gap-2 rounded-full border border-strong bg-transparent px-3.5 text-[length:var(--text-body)] text-secondary transition-colors duration-fast hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11; }
</style>
