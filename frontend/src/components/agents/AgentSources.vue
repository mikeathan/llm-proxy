<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SourceForm from "./SourceForm.vue"
import SourceTestResult from "./SourceTestResult.vue"
import { blankSourceForm, formOf, useHttpSources } from "../../composables/agents/useHttpSources"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useToast } from "../../composables/useToast"
import {
  SOURCE_ADD, SOURCE_EDIT, SOURCE_EMPTY, SOURCE_REMOVE, SOURCE_REMOVE_MESSAGE, SOURCE_TEST, SOURCES_INTRO, SOURCES_OFF_BODY, SOURCES_OFF_TITLE, SOURCES_TITLE,
  sourceRemoveTitle,
} from "../../constants/panels"
import { toAgents } from "../../router/routes"
import type { HttpSource, SourceForm as Form } from "../../types/panels"

// Agents · Tools · HTTP sources: addresses the assistant and panels can read (plan sources-and-panels). Every change and test needs the passphrase.
const m = useHttpSources()
const { confirm } = useConfirm()
const toast = useToast()
onMounted(m.load)

const ADD = "add" as const
const editing = ref<string | typeof ADD | null>(null)
const form = ref<Form>(blankSourceForm())
// The saved source whose test answer is shown on its row.
const testedRow = ref("")
const list = computed(() => m.answer.value?.sources ?? [])
const current = computed(() => list.value.find((s) => s.name === editing.value))

function open(source?: HttpSource) {
  m.actionError.value = ""
  m.clearTest()
  testedRow.value = ""
  form.value = source ? formOf(source) : blankSourceForm()
  editing.value = source ? source.name : ADD
}
function close() {
  m.clearTest()
  editing.value = null
}
async function submit() {
  const adding = editing.value === ADD
  const ok = adding ? await m.add(form.value) : current.value ? await m.save(form.value, current.value) : false
  if (!ok) return
  toast.success(`${form.value.name} is ${adding ? "added" : "saved"}`)
  close()
}
async function askRemove(s: HttpSource) {
  if (!(await confirm({ title: sourceRemoveTitle(s.name), message: SOURCE_REMOVE_MESSAGE, type: "warning", confirmText: SOURCE_REMOVE }))) return
  if (await m.remove(s.name)) toast.success(`${s.name} is removed`)
  else toast.error(m.actionError.value)
}
async function testRow(s: HttpSource) {
  testedRow.value = s.name
  await m.testSaved(s.name)
}
async function toggle(s: HttpSource) {
  if (!(await m.setEnabled(s, !s.enabled))) toast.error(m.actionError.value)
}
</script>

<template>
  <section class="flex flex-col gap-3" data-test="agent-sources" aria-labelledby="sources-heading">
    <h2 id="sources-heading" class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ SOURCES_TITLE }}</h2>
    <p class="m-0 max-w-[68ch] text-muted">{{ SOURCES_INTRO }}</p>
    <Callout v-if="m.answer.value && !m.answer.value.enabled" tone="warning" :title="SOURCES_OFF_TITLE" data-test="sources-off">
      {{ SOURCES_OFF_BODY }}
      <template #actions><RouterLink :to="toAgents('modules')" class="text-[length:var(--text-small)] text-accent-info-text underline">Open Modules</RouterLink></template>
    </Callout>

    <LoadingState v-if="m.loading.value" label="Reading the HTTP sources" :rows="1" />
    <ErrorState v-else-if="m.error.value" title="The HTTP sources could not be read" :cause="m.error.value" next="Reload the page." />
    <Panel v-else :title="SOURCES_TITLE">
      <template #actions>
        <BaseButton size="sm" icon="plus" :disabled="editing === ADD" data-test="source-add" @click="open()">{{ SOURCE_ADD }}</BaseButton>
      </template>
      <SourceForm
        v-if="editing === ADD"
        v-model="form" :saving="m.saving.value" :testing="m.testing.value" :test="m.test.value" :error="m.actionError.value"
        class="mb-4" @save="submit" @cancel="close" @test="m.testForm(form)"
      />
      <p v-if="!list.length && editing !== ADD" class="m-0 text-muted" data-test="sources-empty">{{ SOURCE_EMPTY }}</p>
      <ul v-else-if="list.length" class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="HTTP sources">
        <li v-for="s in list" :key="s.name" class="py-4 first:pt-0 last:pb-0" data-test="source-row">
          <SourceForm
            v-if="editing === s.name"
            v-model="form" :current="s" :saving="m.saving.value" :testing="m.testing.value" :test="m.test.value" :error="m.actionError.value"
            @save="submit" @cancel="close" @test="m.testForm(form)"
          />
          <div v-else class="flex flex-col gap-2">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <p class="m-0 flex flex-wrap items-baseline gap-2">
                <span class="font-mono font-semibold text-primary">{{ s.name }}</span>
                <span class="text-muted">{{ s.host }}</span>
                <span v-if="!s.enabled" class="text-[length:var(--text-small)] text-state-running">off</span>
              </p>
              <div class="flex flex-wrap gap-1">
                <BaseButton variant="ghost" size="sm" :loading="m.testing.value && testedRow === s.name" :disabled="m.testing.value" @click="testRow(s)">{{ SOURCE_TEST }}</BaseButton>
                <BaseButton variant="ghost" size="sm" :disabled="m.saving.value" @click="toggle(s)">{{ s.enabled ? "Turn off" : "Turn on" }}</BaseButton>
                <BaseButton variant="ghost" size="sm" @click="open(s)">{{ SOURCE_EDIT }}</BaseButton>
                <BaseButton variant="ghost" size="sm" @click="askRemove(s)">{{ SOURCE_REMOVE }}</BaseButton>
              </div>
            </div>
            <p v-if="s.about" class="m-0 text-secondary break-words">{{ s.about }}</p>
            <p class="m-0 text-[length:var(--text-small)] text-muted">
              Tool <span class="font-mono">{{ s.tool }}</span><template v-if="s.fields.length"> · picks {{ s.fields.map((f) => f.label || f.path).join(", ") }}</template>
            </p>
            <SourceTestResult v-if="testedRow === s.name && m.test.value" :test="m.test.value" />
          </div>
        </li>
      </ul>
    </Panel>
  </section>
</template>
