<script setup lang="ts">
import { onMounted, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useIdle } from "../../composables/agents/useIdle"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { IDLE_KEEP, IDLE_UNKEEP, idleLine } from "../../constants/agentHousekeeping"
import type { IdleKind } from "../../types/agentHousekeeping"

// One line on an item that has gone unused for a month: how long, and Keep (which stops the note). An item the owner chose to keep says so and
// can stop keeping it. Nothing is removed by the system. Draws nothing for an item in use.
const props = defineProps<{ kind: IdleKind; name: string }>()
const idle = useIdle()
const toast = useToast()
const refresh = useAgentsRefresh()
onMounted(() => void idle.load())
watch(refresh.tick, () => void idle.load())

async function keep(on: boolean) {
  if (!(await idle.keep(props.kind, props.name, on))) toast.error(idle.error.value)
}
</script>

<template>
  <p v-if="idle.of(kind, name)" class="m-0 flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-muted" data-test="idle-note">
    <span v-if="idle.of(kind, name)?.idle_days" class="text-state-running">{{ idleLine(idle.of(kind, name)!.idle_days!) }}</span>
    <span v-else>Kept</span>
    <BaseButton variant="ghost" size="sm" data-test="idle-keep" @click="keep(!idle.of(kind, name)?.kept)">{{ idle.of(kind, name)?.kept ? IDLE_UNKEEP : IDLE_KEEP }}</BaseButton>
  </p>
</template>
