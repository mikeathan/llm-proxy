<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import ChatSessionList from "../AgentIde/assistant/ChatSessionList.vue"
import LabExperiment from "./LabExperiment.vue"
import LabStart from "./LabStart.vue"
import { useLab } from "../../composables/lab/useLab"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import { LAB_ALL, LAB_BOARD, LAB_LIST_WORDS, LAB_NEW, labDeleteAllQuestion, labDeleteQuestion } from "../../constants/lab"
import type { SessionBrief } from "../../types/assistant"

// The Lab, the dashboard's page for experiments (ADR-0188): the list beside the one that is open, or the start of a new one. On a narrow screen the list, once it
// holds something, is a short box above the start, and an open experiment has the page to itself with the way back on top.
const lab = useLab()
const { confirm } = useConfirm()
const { isMobile } = useResponsiveLayout()

const rows = computed<SessionBrief[]>(() => lab.list.value.map((e) => ({ id: e.id, snippet: e.title, updated_at: e.updated_at, running: e.state === "building", failed: e.state === "failed" })))
const pins = computed(() => new Set(lab.list.value.filter((e) => e.pinned).map((e) => e.id)))
const titleOf = (id: string) => lab.list.value.find((e) => e.id === id)?.title ?? ""
const isOpen = computed(() => !!lab.openId.value)

async function remove(id: string) {
  if (await confirm(labDeleteQuestion(titleOf(id)))) await lab.remove(id)
}
async function removeAll() {
  if (await confirm(labDeleteAllQuestion(lab.list.value.length))) await lab.removeAll()
}
const events = {
  load: lab.open,
  rename: (id: string, title: string) => lab.update(id, { title }),
  pin: (id: string) => lab.update(id, { pinned: !pins.value.has(id) }),
  cancel: lab.stop,
  delete: remove,
  "clear-all": removeAll,
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3 lg:flex-row" data-test="lab-board">
    <aside v-if="!isMobile || !isOpen" :class="rows.length ? '' : 'order-last lg:order-first'" class="min-w-0 rounded-[var(--radius-md)] border border-default bg-surface lg:w-[260px] lg:flex-none lg:self-start">
      <div v-if="isOpen" class="p-2"><BaseButton variant="secondary" icon="plus" class-name="w-full" data-test="lab-new" @click="lab.close">{{ LAB_NEW }}</BaseButton></div>
      <ChatSessionList class="max-h-[32vh] lg:max-h-[70vh]" :sessions="rows" :current-session-id="lab.openId.value || null" :workspace-id="LAB_BOARD" :words="LAB_LIST_WORDS" :pins="pins" v-on="events" />
    </aside>
    <main class="min-w-0 flex-1 rounded-[var(--radius-md)] border border-default bg-surface">
      <div v-if="isMobile && isOpen" class="p-2"><BaseButton variant="ghost" icon="chevron-left" data-test="lab-back" @click="lab.close">{{ LAB_ALL }}</BaseButton></div>
      <LabStart v-if="!isOpen" :busy="lab.busy.value" :problem="lab.problem.value" @create="lab.create" />
      <LabExperiment
        v-else-if="lab.experiment.value && lab.last.value" :key="lab.experiment.value.id" :experiment="lab.experiment.value" :shown="lab.shown.value" :last="lab.last.value" :code="lab.code.value"
        :busy="lab.busy.value" :problem="lab.problem.value" @change="lab.change" @retry="lab.retry" @stop="lab.stop(lab.openId.value)" @pick="lab.pick"
      />
      <LoadingState v-else-if="!lab.problem.value" label="Loading the experiment" />
      <p v-else class="m-0 p-4 text-state-error" role="alert">{{ lab.problem.value }}</p>
    </main>
  </div>
</template>
