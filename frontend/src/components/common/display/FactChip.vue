<script setup lang="ts">
import Icon from "../../icons/Icon.vue"
import type { FactTone } from "../../../types/ui"

// One short fact about a thing ("8.2B", "41K context", "Reads images"): quieter than a StatusTag, which says how something is doing. Put
// several in a wrapping row. The tone only repeats what the words say.
withDefaults(defineProps<{ label: string; icon?: string; tone?: FactTone; title?: string }>(), { tone: "plain" })

const TONE_CLASS: Record<FactTone, string> = {
  plain: "bg-text-primary/[0.07] text-secondary",
  good: "bg-state-success/10 text-state-success",
  warn: "bg-state-running/10 text-state-running",
  bad: "bg-state-error/10 text-state-error",
  info: "bg-accent-info/10 text-accent-info-text",
}
</script>

<template>
  <span :title="title" :class="['inline-flex h-5 flex-none items-center gap-1 whitespace-nowrap rounded-[var(--radius-sm)] px-1.5 text-[length:var(--text-micro)] font-medium tabular-nums', TONE_CLASS[tone]]">
    <Icon v-if="icon" :name="icon" size="xs" class-name="flex-none opacity-80" />{{ label }}
  </span>
</template>
