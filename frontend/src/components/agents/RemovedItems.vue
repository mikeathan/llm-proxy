<script setup lang="ts">
import { computed, onMounted, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useAgentChanges } from "../../composables/agents/useAgentChanges"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useUndoOffer } from "../../composables/agents/useUndoOffer"
import { REMOVED_RESTORE, REMOVED_TITLE } from "../../constants/agentHousekeeping"
import type { ChangeEntry } from "../../types/agentHousekeeping"

// At the end of the sources or panels list: what was removed and can still be brought back. It is the list's own undo, for a removed item has no
// row left to hang a button on. An item that was changed again (or saved anew under that name) cannot come back, and is not listed.
const props = defineProps<{ kind: ChangeEntry["kind"]; label: string }>()
const store = useAgentChanges()
const undo = useUndoOffer()
const refresh = useAgentsRefresh()
const removed = computed(() => store.removedOf(props.kind).value)
onMounted(() => void store.load())
watch(refresh.tick, () => void store.load())
</script>

<template>
  <section v-if="removed.length" class="flex flex-col gap-1 border-t border-hairline pt-3" data-test="removed-items" :aria-label="`${REMOVED_TITLE} ${label}`">
    <p class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ REMOVED_TITLE }}</p>
    <ul class="m-0 flex list-none flex-col gap-0.5 p-0">
      <li v-for="c in removed" :key="c.at" class="flex flex-wrap items-center gap-2 text-[length:var(--text-small)]" data-test="removed-row">
        <span class="font-mono text-secondary">{{ c.name }}</span>
        <span class="text-faint">{{ new Date(c.at).toLocaleString() }}</span>
        <BaseButton variant="ghost" size="sm" data-test="removed-restore" @click="undo.revert(c)">{{ REMOVED_RESTORE }}</BaseButton>
      </li>
    </ul>
  </section>
</template>
