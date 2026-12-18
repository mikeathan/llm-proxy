<script setup lang="ts">
import { computed, onMounted, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useWatches } from "../../composables/agents/useWatches"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { watchPhrase } from "../../domain/watches"
import { CORE_WATCH_SOURCE, CORE_WATCHING, WATCH_LAST, WATCH_STOP, WATCH_STOPPED } from "../../constants/agentHousekeeping"

// The watches on this computer's own numbers (CPU, memory, the disks), which no saved source owns: listed here with how the last look went and Stop,
// so a watch whose panel was deleted, or that was started from a chat, can always be found and stopped. A watch on a source is listed on its source.
const w = useWatches()
const toast = useToast()
const refresh = useAgentsRefresh()
onMounted(() => void w.load())
watch(refresh.tick, () => void w.load())
const mine = computed(() => w.ofSource(CORE_WATCH_SOURCE))

async function stop(id: string, label: string) {
  if (await w.remove(id)) toast.success(WATCH_STOPPED(label))
  else toast.error(w.error.value)
}
</script>

<template>
  <section v-if="mine.length" class="flex flex-col gap-1 rounded-[var(--radius-md)] bg-surface-raised p-3" data-test="core-watches" :aria-label="CORE_WATCHING">
    <p class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ CORE_WATCHING }}</p>
    <ul class="m-0 flex list-none flex-col gap-0.5 p-0">
      <li v-for="x in mine" :key="x.id" class="flex flex-wrap items-center gap-x-2 text-[length:var(--text-small)] text-muted" data-test="core-watch-row">
        <span class="text-primary">{{ x.label }}</span>
        <span :class="x.crossed ? 'text-state-running' : ''">{{ watchPhrase(x) }}</span>
        <span v-if="x.problem" class="text-state-error">{{ x.problem }}</span>
        <span v-else-if="x.shown" class="font-mono">{{ WATCH_LAST(x.shown) }}</span>
        <BaseButton variant="ghost" size="sm" :disabled="w.busy.value" data-test="core-watch-stop" @click="stop(x.id, x.label)">{{ WATCH_STOP }}</BaseButton>
      </li>
    </ul>
  </section>
</template>
