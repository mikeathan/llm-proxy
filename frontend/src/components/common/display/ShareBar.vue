<script setup lang="ts">
import { computed } from "vue"
import { dataColour } from "../../../constants/dataColours"
import type { SharePart } from "../../../types/ui"

// One bar cut into its parts, each in a hue of its own, for "what is this made of". The list beside or below names every part with its number (use
// the same `colour` there), so the bar is a picture of those words and is hidden from a screen reader.
const props = defineProps<{ parts: readonly SharePart[] }>()
const total = computed(() => props.parts.reduce((n, p) => n + Math.max(0, p.value), 0))
const shown = computed(() => (total.value ? props.parts.filter((p) => p.value > 0) : []))
</script>

<template>
  <div aria-hidden="true" class="flex h-3 w-full gap-0.5 overflow-hidden rounded-full bg-surface-hover" data-test="share-bar">
    <!-- A sliver stays visible: 3 px at least, however small the part is. -->
    <span v-for="p in shown" :key="p.id" :title="p.label" :class="['h-full min-w-[3px]', dataColour(p.colour).fill]" :style="{ flex: `${p.value / total} 1 0%` }" data-test="share-part"></span>
  </div>
</template>
