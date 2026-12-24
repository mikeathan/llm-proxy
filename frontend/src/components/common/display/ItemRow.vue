<script setup lang="ts">
import Icon from "../../icons/Icon.vue"
import { dataColour } from "../../../constants/dataColours"

// One line of a list of different things: a picture of what kind it is, its name with a quieter second line, its facts, and its number at the end.
// The numbers of a list line up. `colour` is the hue of the group it belongs to (dataColours); what needs more room goes in the `below` slot.
withDefaults(defineProps<{ title: string; icon: string; colour?: number | null; subtitle?: string; trailing?: string; quiet?: boolean }>(), { colour: null, subtitle: "", trailing: "", quiet: false })
defineSlots<{ facts?(): unknown; below?(): unknown }>()
</script>

<template>
  <li class="flex min-w-0 flex-col gap-1.5 py-2">
    <span class="flex min-w-0 items-center gap-2.5">
      <span aria-hidden="true" :class="['flex h-7 w-7 flex-none items-center justify-center rounded-[var(--radius-sm)]', dataColour(colour).tile]"><Icon :name="icon" size="sm" /></span>
      <span class="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
        <span class="flex min-w-0 flex-col">
          <span :class="['break-words text-[length:var(--text-small)]', quiet ? 'text-muted' : 'text-primary']">{{ title }}</span>
          <span v-if="subtitle" class="break-all font-mono text-[length:var(--text-micro)] text-muted" data-test="item-subtitle">{{ subtitle }}</span>
        </span>
        <slot name="facts" />
      </span>
      <span v-if="trailing" class="flex-none whitespace-nowrap font-mono text-[length:var(--text-small)] tabular-nums text-secondary">{{ trailing }}</span>
    </span>
    <span v-if="$slots.below" class="pl-[38px]"><slot name="below" /></span>
  </li>
</template>
