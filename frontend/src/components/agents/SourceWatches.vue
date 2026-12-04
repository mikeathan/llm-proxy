<script setup lang="ts">
import { computed, onMounted, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useWatches } from "../../composables/agents/useWatches"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { unitKind } from "../../domain/units"
import { watchPhrase } from "../../domain/watches"
import { WATCH_LAST, WATCH_STOP, WATCH_STOPPED } from "../../constants/agentHousekeeping"
import { SOURCE_WATCHING } from "../../constants/panels"
import type { HttpSource } from "../../types/panels"

// The numbers of this source that are watched, each with how its last look went and Stop. A watch is made from the number on a dashboard card
// (Watch this); here it is only listed, so a watch whose card was deleted can still be found and stopped.
const props = defineProps<{ source: HttpSource }>()
const w = useWatches()
const toast = useToast()
const refresh = useAgentsRefresh()
onMounted(() => void w.load())
watch(refresh.tick, () => void w.load())
const mine = computed(() => w.ofSource(props.source.name))
const fieldOf = (x: { read: string; field: string }) => props.source.reads.find((r) => r.name === x.read)?.fields?.find((f) => f.path === x.field)
const labelOf = (x: { read: string; field: string }) => fieldOf(x)?.label ?? x.field

async function stop(id: string, label: string) {
  if (await w.remove(id)) toast.success(WATCH_STOPPED(label))
  else toast.error(w.error.value)
}
</script>

<template>
  <section v-if="mine.length" class="flex flex-col gap-1" data-test="source-watches" :aria-label="SOURCE_WATCHING">
    <p class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_WATCHING }}</p>
    <ul class="m-0 flex list-none flex-col gap-0.5 p-0">
      <li v-for="x in mine" :key="x.id" class="flex flex-wrap items-center gap-x-2 text-[length:var(--text-small)] text-muted" data-test="source-watch-row">
        <span class="text-primary">{{ x.label }}</span>
        <span>{{ labelOf(x) }} {{ watchPhrase(x, unitKind(fieldOf(x)?.unit)) }}</span>
        <span v-if="x.problem" class="text-state-error">{{ x.problem }}</span>
        <span v-else-if="x.shown" class="font-mono">{{ WATCH_LAST(x.shown) }}</span>
        <BaseButton variant="ghost" size="sm" :disabled="w.busy.value" data-test="source-watch-stop" @click="stop(x.id, x.label)">{{ WATCH_STOP }}</BaseButton>
      </li>
    </ul>
  </section>
</template>
