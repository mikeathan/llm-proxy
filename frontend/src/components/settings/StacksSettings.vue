<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import { StacksService } from "../../services/stacks/stacksService"
import { useEnabledStacks } from "../../composables/stacks/useEnabledStacks"
import { errorMessage } from "../../utils/errors"
import { toAgents, toNetwork, toNewsroom, toPlaces, toRadio, toReminders } from "../../router/routes"
import { STACK_LOAD_FAILED, STACKS_GROUP_LABEL, STACKS_INFO, STACKS_MODULES_LINK, stackStateLine } from "../../constants/stacks"
import type { StackId, StackSummary } from "../../types/stacks"

// Settings · Stacks: the one list of every stack and whether anything of it is on. A stack with no module on has no entry in the menu and no board on
// the dashboard; its Modules page is where it is switched on, and this list is the way there (it is the only way back to a stack switched fully off,
// so it is a Settings section and not a menu entry nobody needs while every stack is on).
const stacks = ref<StackSummary[] | null>(null)
const error = ref("")
const enabled = useEnabledStacks()
const MODULES_PAGE: Record<StackId, () => ReturnType<typeof toNetwork>> = {
  network: () => toNetwork("modules"),
  agents: () => toAgents("modules"),
  radio: () => toRadio("modules"),
  reminders: () => toReminders("modules"),
  newsroom: () => toNewsroom("settings"),
  places: () => toPlaces("modules"),
}
const rows = computed(() => (stacks.value ?? []).map((s) => ({ ...s, to: MODULES_PAGE[s.id]() })))

onMounted(async () => {
  try {
    stacks.value = await StacksService.list()
  } catch (err) {
    error.value = errorMessage(err, STACK_LOAD_FAILED)
  }
  void enabled.load()
})
</script>

<template>
  <Panel :title="STACKS_GROUP_LABEL" :info="STACKS_INFO">
    <p v-if="error" role="alert" class="m-0 text-state-error">{{ error }}</p>
    <LoadingState v-else-if="!stacks" label="Reading the stacks" :rows="3" />
    <ul v-else class="m-0 flex list-none flex-col divide-y divide-hairline p-0">
      <li v-for="s in rows" :key="s.id" class="flex flex-col gap-0.5 py-2.5" :data-test="`stack-${s.id}`">
        <span class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
          <span class="text-primary">{{ s.title }}</span>
          <RouterLink :to="s.to" class="text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 max-sm:inline-flex max-sm:min-h-11 max-sm:items-center">{{ STACKS_MODULES_LINK }} →</RouterLink>
        </span>
        <span class="text-[length:var(--text-small)] text-muted">{{ s.purpose }}</span>
        <span class="text-[length:var(--text-small)]" :class="s.on === 0 ? 'text-state-running' : 'text-secondary'">{{ stackStateLine(s.on, s.total) }}</span>
      </li>
    </ul>
  </Panel>
</template>
