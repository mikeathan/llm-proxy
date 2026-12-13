<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import { useRoute, useRouter } from "vue-router"
import Panel from "../common/layout/Panel.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import GoalForm from "./GoalForm.vue"
import GoalRow from "./GoalRow.vue"
import { useGoals } from "../../composables/reminders/useGoals"
import { useActiveWorkspace } from "../../composables/ui/useActiveWorkspace"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useToast } from "../../composables/useToast"
import { takeGoalSeed } from "../../composables/reminders/goalHandoff"
import { GOAL_ABANDON_CONFIRM, GOAL_FINISHED_TITLE, GOAL_NEW, GOAL_NEW_TITLE, GOALS_EMPTY, GOALS_HINT, GOALS_TITLE } from "../../constants/goals"
import { RELOAD_HINT } from "../../constants/reminders"
import type { GoalAction, GoalDraft, GoalItem } from "../../types/goals"

// Goals on the Reminders page: what the owner wants done over days, what the assistant found, and what waits on the owner. The section is left out
// while the goals service is off. The assistant can only suggest a goal in a chat; it starts when the owner presses Start goal here.
const goals = useGoals()
const { workspaces, active } = useActiveWorkspace()
const { confirm } = useConfirm()
const toast = useToast()

const route = useRoute()
const router = useRouter()
const creating = ref(false)
// A goal a chat handed over ("make this a goal"): its first words and workspace fill the form. The key leaves the address once taken, so a reload does not look for it.
const seed = ref(takeGoalSeed(route.query.goal))
onMounted(() => {
  if (route.query.goal === undefined) return
  if (seed.value) creating.value = true
  const { goal: _taken, ...rest } = route.query
  void router.replace({ query: rest })
})
const showFinished = ref(false)
const choices = computed(() => workspaces.value.map((w) => ({ value: w.id, label: w.id })))
const empty = computed(() => !goals.live.value.length && !goals.finished.value.length)

function openForm() {
  seed.value = undefined
  goals.actionError.value = ""
  creating.value = true
}

async function start(draft: GoalDraft) {
  if (!(await goals.create(draft))) return
  creating.value = false
  toast.success("Goal started")
}

async function act(g: GoalItem, action: GoalAction) {
  if (action === "abandon") {
    const sure = await confirm({ title: GOAL_ABANDON_CONFIRM.title, message: `“${g.title}” will stop. Its notes stay for a while.`, type: "warning", confirmText: GOAL_ABANDON_CONFIRM.confirmText })
    if (!sure) return
  }
  await goals.act(g.id, action)
}
</script>

<template>
  <Panel v-if="goals.available.value" :title="GOALS_TITLE" data-test="goals">
    <template #actions>
      <BaseButton v-if="!creating" size="sm" icon="plus" class-name="max-sm:!h-11" data-test="goal-new" @click="openForm">{{ GOAL_NEW }}</BaseButton>
    </template>

    <div class="flex flex-col gap-4">
      <p class="m-0 max-w-[72ch] text-[length:var(--text-small)] text-muted">{{ GOALS_HINT }}</p>

      <section v-if="creating" aria-label="New goal" class="flex flex-col gap-3 rounded-[var(--radius-md)] bg-canvas p-3">
        <h3 class="m-0 text-[length:var(--text-body)] font-medium text-primary">{{ GOAL_NEW_TITLE }}</h3>
        <GoalForm :workspaces="choices" :workspace="seed?.workspace ?? active ?? ''" :outcome="seed?.outcome" :saving="goals.saving.value" :error="goals.actionError.value" @save="start" @cancel="creating = false" />
      </section>

      <LoadingState v-if="goals.loading.value" label="Loading goals" :rows="2" />
      <ErrorState v-else-if="goals.error.value" title="Goals unavailable" :cause="goals.error.value" :next="RELOAD_HINT" />
      <template v-else>
        <p v-if="goals.actionError.value && !creating" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ goals.actionError.value }}</p>
        <p v-if="empty && !creating" class="m-0 text-[length:var(--text-small)] text-faint" data-test="goals-empty">{{ GOALS_EMPTY }}</p>

        <ul v-if="goals.live.value.length" class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Goals in progress">
          <li v-for="g in goals.live.value" :key="g.id" class="py-3 first:pt-0 last:pb-0">
            <GoalRow :item="g" :detail="goals.details.value[g.id]" :busy="goals.saving.value" @act="act(g, $event)" @steer="goals.steer(g.id, $event)" @open="goals.openDetail(g.id)" />
          </li>
        </ul>

        <Disclosure v-if="goals.finished.value.length" v-model:open="showFinished" :title="GOAL_FINISHED_TITLE" :summary="`${goals.finished.value.length} ${goals.finished.value.length === 1 ? 'goal' : 'goals'}`" quiet>
          <ul class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Finished goals">
            <li v-for="g in goals.finished.value" :key="g.id" class="py-3 first:pt-0 last:pb-0">
              <GoalRow :item="g" :detail="goals.details.value[g.id]" :busy="goals.saving.value" @act="act(g, $event)" @steer="goals.steer(g.id, $event)" @open="goals.openDetail(g.id)" />
            </li>
          </ul>
        </Disclosure>
      </template>
    </div>
  </Panel>
</template>
