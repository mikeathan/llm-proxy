<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import { useAgentChanges } from "../../composables/agents/useAgentChanges"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useUndoOffer } from "../../composables/agents/useUndoOffer"
import { REMOVED_RESTORE, REMOVED_SHOW_FEWER, REMOVED_SHOWN, REMOVED_TITLE, removedCount, removedShowAll } from "../../constants/agentHousekeeping"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import type { ChangeEntry } from "../../types/agentHousekeeping"

// At the end of the sources or panels list: what was removed and can still be brought back. It is the list's own undo, for a removed item has no
// row left to hang a button on. An item that was changed again (or saved anew under that name) cannot come back, and is not listed.
// Folded under one line with its count, as the page's other secondary lists are, so it does not compete with the live items; open, each row says
// the name, how long ago (the exact time in its tooltip) and Restore at the row's end, and a long ledger shows the newest few until Show all.
// `stacked` puts the time under the name, for a narrow column (the Sources rail), so a long name keeps its room.
const props = defineProps<{ kind: ChangeEntry["kind"]; label: string; stacked?: boolean }>()
const store = useAgentChanges()
const undo = useUndoOffer()
const refresh = useAgentsRefresh()
const removed = computed(() => store.removedOf(props.kind).value)
const all = ref(false)
// A ledger time that does not parse is shown as written rather than break the list.
const ago = (at: string) => (Number.isNaN(Date.parse(at)) ? at : formatRelativeTime(at))
const exact = (at: string) => (Number.isNaN(Date.parse(at)) ? at : formatAbsoluteTime(at))
const shown = computed(() => (all.value ? removed.value : removed.value.slice(0, REMOVED_SHOWN)))
onMounted(() => void store.load())
watch(refresh.tick, () => void store.load())
</script>

<template>
  <details v-if="removed.length" class="group" data-test="removed-items" :aria-label="`${REMOVED_TITLE} ${label}`">
    <summary class="flex min-h-8 cursor-pointer list-none items-center gap-2 rounded-[var(--radius-sm)] text-[length:var(--text-small)] font-medium text-secondary hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 [&::-webkit-details-marker]:hidden">
      <Icon name="chevron-right" size="sm" class-name="flex-none text-faint transition-transform duration-fast group-open:rotate-90" />
      {{ removedCount(removed.length) }}
    </summary>
    <ul class="m-0 mt-2 flex list-none flex-col divide-y divide-hairline rounded-[var(--radius-md)] border border-hairline p-0">
      <li v-for="c in shown" :key="c.at" class="flex min-w-0 items-center gap-3 px-3 py-1.5 text-[length:var(--text-small)]" data-test="removed-row">
        <span :class="['flex min-w-0 flex-1', stacked ? 'flex-col' : 'items-center gap-3']">
          <span class="min-w-0 flex-1 truncate text-secondary" :title="c.name">{{ c.name }}</span>
          <span class="flex-none text-[length:var(--text-micro)] text-faint" :title="exact(c.at)" data-test="removed-when">{{ ago(c.at) }}</span>
        </span>
        <BaseButton variant="ghost" size="sm" class-name="flex-none max-sm:!h-11" data-test="removed-restore" @click="undo.revert(c)">{{ REMOVED_RESTORE }}</BaseButton>
      </li>
    </ul>
    <BaseButton v-if="removed.length > REMOVED_SHOWN" variant="ghost" size="sm" class-name="mt-1" data-test="removed-show-all" @click="all = !all">
      {{ all ? REMOVED_SHOW_FEWER : removedShowAll(removed.length) }}
    </BaseButton>
  </details>
</template>
