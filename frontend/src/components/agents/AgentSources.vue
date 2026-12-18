<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import InfoTip from "../common/display/InfoTip.vue"
import CoreWatches from "./CoreWatches.vue"
import RemovedItems from "./RemovedItems.vue"
import SourceDetail from "./SourceDetail.vue"
import SourceRail from "./SourceRail.vue"
import { useHttpSources } from "../../composables/agents/useHttpSources"
import { useSourceDraftHandoff } from "../../composables/agents/useSourceDraftHandoff"
import { useUndoOffer } from "../../composables/agents/useUndoOffer"
import { useAskPanel } from "../../composables/ui/useAskPanel"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import { useLastWorkspace } from "../../composables/ui/useLastWorkspace"
import { useUnsavedChangesGuard } from "../../composables/ui/useUnsavedChangesGuard"
import { useConfirm } from "../../composables/ui/useConfirm"
import { blankSourceForm, formOf, groupSources } from "../../domain/sources"
import { addressOfBase, formOfAddress } from "../../domain/foundServices"
import { fixSourcePrompt } from "../../domain/panels"
import {
  PANEL_FIX, SOURCE_BACK, SOURCE_FIX_HINT, SOURCE_PICK, SOURCE_REMOVE, SOURCE_REMOVE_MESSAGE, SOURCE_EMPTY, SOURCES_INTRO, SOURCES_LINE, SOURCES_OFF_BODY, SOURCES_OFF_TITLE, SOURCES_TITLE, sourceRemoveTitle,
} from "../../constants/panels"
import { toAgents, toAgentsTools } from "../../router/routes"
import type { SourceForm } from "../../types/panels"

// Agents · Tools · Sources: services the assistant and panels can read, each with its reads (ADR-0098). A list of every source at the side
// and the one that is open beside it, so ten sources are ten lines and not ten forms (the open one is in the address: `?source=name`, or `new`).
// A change and a test need only the sign-in, not the passphrase again (ADR-0150); each change says so in a notice with Undo. A source the assistant drafted in a chat opens here filled in.
const route = useRoute()
const router = useRouter()
const m = useHttpSources()
const undo = useUndoOffer()
const { confirm } = useConfirm()
const handoff = useSourceDraftHandoff()
// Fix shows when the test of the open source just failed (the only health a source has here) and puts a sentence in the assistant's box.
const { ask } = useAskPanel()
const { lastWorkspace } = useLastWorkspace()

// From `md` the list and the open source sit side by side, so one is open, as in Models and the Traffic devices: the first source on load, unless the
// address names one, and again when the open one is removed. A phone starts on the list.
const { breakpoint } = useResponsiveLayout()
const sideBySide = computed(() => breakpoint.value !== "base" && breakpoint.value !== "sm")

const NEW = "new"
const selected = computed(() => (typeof route.query.source === "string" ? route.query.source : ""))
const adding = computed(() => selected.value === NEW)
const list = computed(() => m.answer.value?.sources ?? [])
// The sources in the rail's order (by category heading), so the one opened first, or after leaving one, is the one at the top of the rail.
const inRailOrder = computed(() => groupSources(list.value).flatMap((g) => g.items))
const current = computed(() => (adding.value ? undefined : list.value.find((s) => s.name === selected.value)))
const open = computed(() => adding.value || !!current.value)

const form = ref<SourceForm>(blankSourceForm())
const baseline = ref(JSON.stringify(form.value))
const dirty = computed(() => JSON.stringify(form.value) !== baseline.value)
useUnsavedChangesGuard(dirty)

// `start` opens a form afresh (another source: its tests are cleared); `reset` only follows the saved list (a toggle, an undo) and keeps them.
function reset(next: SourceForm) {
  form.value = next
  baseline.value = JSON.stringify(next)
  m.actionError.value = ""
}
function start(next: SourceForm) {
  reset(next)
  m.clearTest()
}
// A new source opened from the Network page carries the device's address (`?base=`, checked to be a plain http or https base): the form starts on
// it and looks for its endpoints at once. The address is taken once; a later new source starts blank.
const startBase = ref(adding.value ? addressOfBase(route.query.base) : "")
const fresh = (): SourceForm => (current.value ? formOf(current.value) : startBase.value ? formOfAddress(startBase.value) : blankSourceForm())
// The form follows what is open. A change from elsewhere (an Undo) reaches an open source only while nothing is half typed.
watch(selected, () => {
  startBase.value = adding.value ? addressOfBase(route.query.base) : ""
  start(fresh())
})
watch(list, () => { if (!dirty.value) reset(fresh()) })

onMounted(async () => {
  await m.load()
  const draft = handoff.take()
  if (!draft) {
    const first = inRailOrder.value[0]
    if (sideBySide.value && !open.value && first) await router.replace(toAgentsTools("sources", first.name))
    return start(fresh())
  }
  const saved = list.value.find((s) => s.name === draft.name)
  await router.replace(toAgentsTools("sources", saved ? saved.name : NEW))
  await nextTick()
  start(fresh())
  form.value = { ...formOf(draft), secret: "" }
})

// Back to the list: a phone shows it alone; side by side the first source other than the one just left (removed, or a new one given up) stays open.
// Done here, not by watching the address: a watcher would also fire when the owner navigates away from Sources and pull them back.
const back = () => {
  const next = sideBySide.value ? inRailOrder.value.find((s) => s.name !== current.value?.name)?.name : undefined
  void router.push(toAgentsTools("sources", next))
}
const failedFix = computed(() => !!current.value && m.tested.value?.source === current.value.name && !!m.test.value && !m.test.value.ok && !!lastWorkspace.value)

async function submit() {
  const name = form.value.name.trim()
  const isNew = adding.value
  const saved = await undo.around("source", name, () => (isNew ? m.add(form.value) : current.value ? m.save(form.value, current.value) : Promise.resolve(false)), `${name} is ${isNew ? "added" : "saved"}`)
  if (!saved) return
  // The form is saved now: it is the baseline, so moving to the new source's address is not "leaving unsaved changes".
  baseline.value = JSON.stringify(form.value)
  if (isNew) await router.replace(toAgentsTools("sources", name))
  await nextTick()
  start(fresh())
}
// Removing a source takes its key with it for good (an Undo asks for the key again), so this one asks first.
async function askRemove() {
  const s = current.value
  if (!s || !(await confirm({ title: sourceRemoveTitle(s.name), message: SOURCE_REMOVE_MESSAGE, type: "warning", confirmText: SOURCE_REMOVE }))) return
  const done = await undo.around("source", s.name, () => m.remove(s.name), `${s.name} is removed`)
  if (done) back()
}
async function toggle() {
  const s = current.value
  if (!s) return
  await undo.around("source", s.name, () => m.setEnabled(s, !s.enabled), `${s.name} is turned ${s.enabled ? "off" : "on"}`)
}
const discard = () => start(fresh())
const fix = () => current.value && ask(fixSourcePrompt(current.value, m.tested.value?.read ?? ""))
</script>

<template>
  <section class="flex flex-col gap-3" data-test="agent-sources" aria-labelledby="sources-heading">
    <h2 id="sources-heading" class="sr-only">{{ SOURCES_TITLE }}</h2>
    <p v-if="!list.length" class="m-0 flex items-center gap-1 text-muted" data-test="sources-line">{{ SOURCES_LINE }}<InfoTip :text="SOURCES_INTRO" :label="`About ${SOURCES_TITLE}`" /></p>
    <Callout v-if="m.answer.value && !m.answer.value.enabled" tone="warning" :title="SOURCES_OFF_TITLE" data-test="sources-off">
      {{ SOURCES_OFF_BODY }}
      <template #actions><RouterLink :to="toAgents('modules')" class="text-[length:var(--text-small)] text-accent-info-text underline">Open Modules</RouterLink></template>
    </Callout>

    <CoreWatches />
    <LoadingState v-if="m.loading.value" label="Reading the sources" :rows="1" />
    <ErrorState v-else-if="m.error.value" title="The sources could not be read" :cause="m.error.value" next="Reload the page." />
    <div v-else class="grid items-start gap-4 md:grid-cols-[240px_minmax(0,1fr)]">
      <div :class="['flex flex-col gap-3', open ? 'max-md:hidden' : '']">
        <SourceRail :sources="list" :selected="selected" :adding="adding" :failing="m.failing.value" />
        <p v-if="!list.length && !adding" class="m-0 text-muted" data-test="sources-empty">{{ SOURCE_EMPTY }}</p>
        <RemovedItems kind="source" label="sources" stacked />
      </div>
      <div :class="['flex min-w-0 flex-col gap-3', open ? '' : 'max-md:hidden']">
        <BaseButton variant="ghost" size="sm" class-name="self-start md:hidden max-sm:!h-11" data-test="source-back" @click="back">‹ {{ SOURCE_BACK }}</BaseButton>
        <div v-if="open" class="rounded-[var(--radius-md)] bg-surface-raised p-4">
          <SourceDetail
            :key="selected" v-model="form" :current="current" :dirty="dirty" :saving="m.saving.value" :testing="m.testing.value" :testing-read="m.testingRead.value" :results="m.results.value" :tested-read="m.tested.value?.read ?? ''" :error="m.actionError.value"
            @save="submit" @discard="discard" @cancel="back" @test="m.testForm(form, $event)" @test-all="m.testAllForm(form)" @remove="askRemove" @toggle="toggle"
            :presets="m.answer.value?.presets ?? []" :sources="list" :find-on-open="!!startBase"
          />
          <div v-if="failedFix" class="mt-3 flex flex-wrap items-center gap-2" data-test="source-fix-row">
            <BaseButton variant="secondary" size="sm" data-test="source-fix" @click="fix">{{ PANEL_FIX }}</BaseButton>
            <span class="text-[length:var(--text-micro)] text-faint">{{ SOURCE_FIX_HINT }}</span>
          </div>
        </div>
        <p v-else-if="list.length" class="m-0 text-muted max-md:hidden" data-test="source-pick">{{ SOURCE_PICK }}</p>
      </div>
    </div>
  </section>
</template>
