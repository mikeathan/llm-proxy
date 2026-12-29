<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import ChatSessionList from "../AgentIde/assistant/ChatSessionList.vue"
import LabExperiment from "./LabExperiment.vue"
import LabModels from "./LabModels.vue"
import LabStart from "./LabStart.vue"
import { useLab } from "../../composables/lab/useLab"
import { LabService } from "../../services/lab/labService"
import { useConfirm } from "../../composables/ui/useConfirm"
import { usePhoneFill } from "../../composables/ui/usePhoneFill"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import { usePersistedState } from "../../composables/ui/usePersistedState"
import { LAB_ALL, LAB_ANY, LAB_BOARD, LAB_FILTER, LAB_FILTERS, LAB_LIST_HIDE, LAB_LIST_SHOW, LAB_LIST_WORDS, LAB_NEW, LAB_NONE_IN, labDeleteAllQuestion, labDeleteQuestion } from "../../constants/lab"
import type { SessionBrief } from "../../types/assistant"

// The Lab, the dashboard's page for experiments (ADR-0188): the list beside the one that is open, or the start of a new one. On a narrow screen the list, once it
// holds something, is a short box above the start, and an open experiment has the page to itself with the way back on top: on a phone the whole screen (usePhoneFill).
const lab = useLab()
const { confirm } = useConfirm()
const { isMobile } = useResponsiveLayout()
// On a desktop the list can be put away to a narrow rail, and stays so in this browser.
const hidden = usePersistedState<boolean>("lab-list-hidden", { version: 1, parse: (v) => (typeof v === "boolean" ? v : null), fallback: false })
const folded = computed(() => !isMobile.value && hidden.value)

// The list may show one category. There is nothing to choose until an experiment has one, and then the filter is never left on what is not there.
const picked = ref<string>(LAB_ANY)
const sorted = computed(() => lab.list.value.some((e) => e.purpose))
const filter = computed({ get: () => (sorted.value ? picked.value : LAB_ANY), set: (value) => { picked.value = value } })
const listed = computed(() => lab.list.value.filter((e) => filter.value === LAB_ANY || e.purpose === filter.value))
const words = computed(() => (filter.value === LAB_ANY ? LAB_LIST_WORDS : { ...LAB_LIST_WORDS, empty: LAB_NONE_IN }))
const rows = computed<SessionBrief[]>(() => listed.value.map((e) => ({ id: e.id, snippet: e.title, updated_at: e.updated_at, running: e.state === "building", failed: e.state === "failed", ...(e.picture ? { picture: LabService.picture(e.id, e.picture) } : {}) })))
const pins = computed(() => new Set(lab.list.value.filter((e) => e.pinned).map((e) => e.id)))
const titleOf = (id: string) => lab.list.value.find((e) => e.id === id)?.title ?? ""
const isOpen = computed(() => !!lab.openId.value)
const { filled, wanted } = usePhoneFill()
watch(isOpen, (open) => { wanted.value = open }, { immediate: true })
onBeforeUnmount(() => { wanted.value = false })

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
    <aside v-if="!isMobile || !isOpen" :class="[lab.list.value.length ? '' : 'order-last lg:order-first', folded ? '' : 'lg:w-[260px]']" class="min-w-0 rounded-[var(--radius-md)] border border-default bg-surface lg:flex-none lg:self-start" data-test="lab-list">
      <div v-if="!isMobile" :class="['flex gap-1 p-1', folded ? 'flex-col' : 'justify-end']">
        <BaseButton variant="ghost" size="sm" :icon="folded ? 'chevron-right' : 'chevron-left'" icon-only :label="folded ? LAB_LIST_SHOW : LAB_LIST_HIDE" :aria-expanded="!folded" data-test="lab-list-fold" @click="hidden = !hidden" />
        <BaseButton v-if="folded && isOpen" variant="secondary" size="sm" icon="plus" icon-only :label="LAB_NEW" data-test="lab-new" @click="lab.close" />
      </div>
      <!-- Hidden and not removed, so that a search typed in it is still there. -->
      <div v-show="!folded">
        <div v-if="isOpen && !folded" class="p-2"><BaseButton variant="secondary" icon="plus" class-name="w-full" data-test="lab-new" @click="lab.close">{{ LAB_NEW }}</BaseButton></div>
        <div v-if="sorted" class="px-2 pt-2"><SegmentedControl v-model="filter" variant="compact" :options="LAB_FILTERS" :label="LAB_FILTER" data-test="lab-filter" /></div>
        <ChatSessionList class="max-h-[32vh] lg:max-h-[70vh]" :sessions="rows" :current-session-id="lab.openId.value || null" :workspace-id="LAB_BOARD" :words="words" :pins="pins" v-on="events" />
      </div>
    </aside>
    <main :class="['min-w-0 flex-1 bg-surface', filled ? '' : 'rounded-[var(--radius-md)] border border-default']">
      <div v-if="isMobile && isOpen && !(filled && lab.experiment.value)"><BaseButton variant="ghost" icon="chevron-left" data-test="lab-back" @click="lab.close">{{ LAB_ALL }}</BaseButton></div>
      <template v-if="!isOpen">
        <LabStart :busy="lab.busy.value" :problem="lab.problem.value" @create="lab.create" />
        <LabModels v-if="lab.models.value.length" :models="lab.models.value" />
      </template>
      <LabExperiment
        v-else-if="lab.experiment.value && lab.last.value" :key="lab.experiment.value.id" :experiment="lab.experiment.value" :shown="lab.shown.value" :last="lab.last.value" :code="lab.code.value" :compared="lab.compared.value" :compared-code="lab.comparedCode.value"
        :busy="lab.busy.value" :problem="lab.problem.value" @change="lab.change" @retry="lab.retry" @stop="lab.stop(lab.openId.value)" @pick="lab.pick" @compare="lab.compare" @picture="lab.keepPicture" @fault="lab.reportFault" @purpose="lab.update(lab.openId.value, { purpose: $event })"
      >
        <!-- One line with the title, so that the picture begins at once. -->
        <template v-if="filled" #back><BaseButton variant="ghost" icon="chevron-left" icon-only :label="LAB_ALL" class-name="-ml-3 flex-none" data-test="lab-back" @click="lab.close" /></template>
      </LabExperiment>
      <LoadingState v-else-if="!lab.problem.value" label="Loading the experiment" />
      <p v-else class="m-0 p-4 text-state-error" role="alert">{{ lab.problem.value }}</p>
    </main>
  </div>
</template>
