<script setup lang="ts">
import { computed } from "vue";
import { formatBytes } from "../../../utils/format/formatters";
import type { ModelFit, ModelMemory } from "../../../types/modelHub";

// How much of this computer's memory a file takes when it runs. The whole bar is all the memory a model can have here; the mark is where the
// graphics memory ends, so a bar that stops before it runs at full speed.
const props = defineProps<{ need: number; memory: ModelMemory; fit?: ModelFit }>();
const share = (bytes: number) => `${Math.min(100, (bytes / props.memory.shared_bytes) * 100)}%`;
const split = computed(() => props.memory.gpu_bytes > 0 && props.memory.gpu_bytes < props.memory.shared_bytes);
const fill = computed(() => (props.fit === "too_big" ? "bg-state-error" : props.fit === "shared" && split.value ? "bg-state-running" : "bg-state-success"));
</script>

<template>
  <span role="img" :aria-label="`Needs about ${formatBytes(need)} of memory`" :title="`Needs about ${formatBytes(need)} of memory`" class="relative block h-1.5 overflow-hidden rounded-full bg-surface-active" data-test="memory-bar">
    <span :class="['block h-full rounded-full', fill]" :style="{ width: share(need) }"></span>
    <span v-if="split" class="absolute inset-y-0 w-0.5 bg-text-primary" :style="{ left: share(memory.gpu_bytes) }"></span>
  </span>
</template>
