<script setup lang="ts">
import { onMounted, ref, watch } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { PanelsService } from "../../services/agents/panelsService"
import { placeOnHome } from "../../composables/panels/usePanelDraftActions"
import { useUndoOffer } from "../../composables/agents/useUndoOffer"
import IdleNote from "./IdleNote.vue"
import RemovedItems from "./RemovedItems.vue"
import { useToast } from "../../composables/useToast"
import { errorMessage } from "../../utils/errors"
import { argsText } from "../../domain/panels"
import { PANELS_EMPTY, PANELS_INTRO, PANELS_OFF_BODY, PANELS_OFF_TITLE, PANELS_TITLE, panelPieceCount } from "../../constants/panels"
import { toAgents } from "../../router/routes"
import type { PanelDef, PanelsAnswer } from "../../types/panels"

// Agents · Tools · Panels: the dashboard panels the owner saved (from a chat draft). Panels are made by asking the assistant; here they are listed,
// put back on Home, and removed (with the passphrase).
const answer = ref<PanelsAnswer | null>(null)
const loading = ref(true)
const error = ref("")
const busy = ref("")
const undo = useUndoOffer()
const toast = useToast()

async function load() {
  try {
    answer.value = await PanelsService.list()
    error.value = ""
  } catch (e) {
    error.value = errorMessage(e, "The panels could not be read.")
  } finally {
    loading.value = false
  }
}
onMounted(load)
const refresh = useAgentsRefresh()
// A change made elsewhere on the page (an undo) reloads this list.
watch(refresh.tick, load)

async function run(p: PanelDef, work: () => Promise<unknown>, done: string) {
  busy.value = p.id
  try {
    await work()
    toast.success(done)
    await load()
    refresh.bump()
  } catch (e) {
    toast.error(errorMessage(e, "That did not work."))
  } finally {
    busy.value = ""
  }
}
const pin = (p: PanelDef) => run(p, () => placeOnHome(p), `${p.title} is on Home`)
// Removing is undone from the notice that says so (or from "Recently removed" below the list), so it asks nothing first.
async function remove(p: PanelDef) {
  busy.value = p.id
  try {
    await undo.around("panel", p.id, async () => {
      try {
        await PanelsService.remove(p.id)
        await load()
        refresh.bump()
        return true
      } catch (e) {
        toast.error(errorMessage(e, "That did not work."))
        return false
      }
    }, `${p.title} is removed`)
  } finally {
    busy.value = ""
  }
}
</script>

<template>
  <section class="flex flex-col gap-3" data-test="agent-panels" aria-labelledby="panels-heading">
    <h2 id="panels-heading" class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ PANELS_TITLE }}</h2>
    <p class="m-0 max-w-[68ch] text-muted">{{ PANELS_INTRO }}</p>
    <Callout v-if="answer && !answer.enabled" tone="warning" :title="PANELS_OFF_TITLE" data-test="panels-off">
      {{ PANELS_OFF_BODY }}
      <template #actions><RouterLink :to="toAgents('modules')" class="text-[length:var(--text-small)] text-accent-info-text underline">Open Modules</RouterLink></template>
    </Callout>
    <LoadingState v-if="loading" label="Reading the panels" :rows="1" />
    <ErrorState v-else-if="error" title="The panels could not be read" :cause="error" next="Reload the page." />
    <Panel v-else :title="PANELS_TITLE">
      <p v-if="!answer?.panels?.length" class="m-0 text-muted" data-test="panels-empty">{{ PANELS_EMPTY }}</p>
      <ul v-else class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Panels">
        <li v-for="p in answer.panels" :key="p.id" class="flex flex-wrap items-center justify-between gap-2 py-3 first:pt-0 last:pb-0" data-test="panel-row">
          <p class="m-0 flex min-w-0 flex-col">
            <span class="font-semibold text-primary break-words">{{ p.title }}</span>
            <span class="text-[length:var(--text-small)] text-muted">{{ panelPieceCount(p.pieces.length) }}</span>
            <span v-for="(x, i) in p.pieces" :key="i" class="font-mono text-[length:var(--text-small)] text-secondary break-all" data-test="panel-row-call">{{ x.tool }}<template v-if="argsText(x.args)"> {{ argsText(x.args) }}</template></span>
            <IdleNote kind="panel" :name="p.id" />
          </p>
          <div class="flex flex-wrap gap-1">
            <BaseButton variant="ghost" size="sm" :disabled="busy === p.id" @click="pin(p)">Put on Home</BaseButton>
            <BaseButton variant="ghost" size="sm" :disabled="busy === p.id" @click="remove(p)">Remove</BaseButton>
          </div>
        </li>
      </ul>
      <RemovedItems kind="panel" label="panels" class="mt-3" />
    </Panel>
  </section>
</template>
