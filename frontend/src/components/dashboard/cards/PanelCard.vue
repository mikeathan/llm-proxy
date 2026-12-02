<script setup lang="ts">
import { toRef } from "vue"
import PanelPieces from "../../panels/PanelPieces.vue"
import LoadingState from "../../common/feedback/LoadingState.vue"
import { usePanelView } from "../../../composables/panels/usePanelView"

// Dashboard card · a panel the owner saved (from the chat or the Agents page). It only reads: each piece is a tool or an HTTP source called
// with the arguments saved with the passphrase, and what comes back is shown as text.
const props = defineProps<{ panelId: string }>()
const { view, state, problem } = usePanelView(toRef(props, "panelId"))
</script>

<template>
  <div class="flex min-w-0 flex-col gap-2" data-test="panel-card" :data-state="state">
    <LoadingState v-if="state === 'loading'" label="Reading the panel" :rows="2" />
    <p v-else-if="state === 'removed'" class="m-0 text-muted">This panel was removed. Remove the card while editing the board.</p>
    <p v-else-if="state === 'failed' && !view" class="m-0 text-state-error break-words" role="alert">{{ problem }}</p>
    <template v-if="view">
      <p v-if="state === 'failed'" class="m-0 text-[length:var(--text-small)] text-state-error break-words" role="alert">{{ problem }}</p>
      <PanelPieces :pieces="view.pieces" />
    </template>
  </div>
</template>
