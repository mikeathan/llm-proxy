<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue"
import Panel from "../common/layout/Panel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import { useAgentHousekeeping } from "../../composables/agents/useAgentHousekeeping"
import { useSourceReads } from "../../composables/agents/useSourceReads"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { fieldsOf, watchId, watchOf } from "../../domain/watches"
import {
  CHANGES_EMPTY, CHANGES_NOT_UNDOABLE, CHANGES_TITLE, CHANGES_UNDO, CHANGES_UNDO_DONE, IDLE_BODY, IDLE_KEEP, IDLE_TITLE, IDLE_UNKEEP, WATCH_EVERY, WATCH_EVERY_CHOICES,
  WATCH_FIELD, WATCH_LABEL, WATCH_LINE, WATCH_LINE_VALUE, WATCH_OP_WORDS, WATCH_READ, WATCH_REMOVE, WATCH_SAVE, WATCH_SOURCE, WATCHES_ADD, WATCHES_EMPTY, WATCHES_INTRO,
  WATCHES_NO_CHANNEL_BODY, WATCHES_NO_CHANNEL_TITLE, WATCHES_NO_SOURCES, WATCHES_TITLE, idleDays,
} from "../../constants/agentHousekeeping"
import type { WatchOp } from "../../types/agentHousekeeping"

// Agents · Tools · Housekeeping (ADR-0110): the recent changes with one-step undo, the items not used for a month, and the value watches. Every
// change needs the passphrase; the shared client asks. Nothing here calls a model.
const h = useAgentHousekeeping()
const src = useSourceReads()
const toast = useToast()
const refresh = useAgentsRefresh()
const adding = ref(false)
const form = reactive({ label: "", source: "", read: "", field: "", op: "above" as WatchOp, value: 0, every: 3600 })

async function reload() {
  await Promise.all([h.load(), src.load()])
}
onMounted(reload)
// A save or removal made in the sources or panels above changes the list of recent changes and what Undo would do.
watch(refresh.tick, reload)

const sources = computed(() => src.sources.value)
const reads = computed(() => sources.value.find((s) => s.name === form.source)?.reads ?? [])
const fields = computed(() => fieldsOf(reads.value, form.read))
const noChannel = computed(() => !!h.watches.value && h.watches.value.channels.length === 0)
const canSave = computed(() => form.label.trim() !== "" && form.source !== "" && form.read !== "" && form.field !== "" && Number.isFinite(form.value))
const watchList = computed(() => h.watches.value?.watches ?? [])

function pickSource() {
  form.read = ""
  form.field = ""
}
async function undo() {
  const out = await h.undo()
  if (!out) return toast.error(h.error.value)
  toast.success(CHANGES_UNDO_DONE(out.undone))
  if (out.note) toast.info(out.note)
  refresh.bump()
}
async function save() {
  const id = watchId(form.label, watchList.value.map((w) => w.id))
  if (!(await h.addWatch(watchOf({ ...form, id })))) return toast.error(h.error.value)
  toast.success(`${form.label.trim()} is watched`)
  adding.value = false
  form.label = ""
}
async function remove(id: string, label: string) {
  if (await h.removeWatch(id)) toast.success(`${label} is no longer watched`)
  else toast.error(h.error.value)
}
async function keep(kind: "source" | "panel" | "server", name: string, on: boolean) {
  if (!(await h.keep(kind, name, on))) toast.error(h.error.value)
}
</script>

<template>
  <section class="flex flex-col gap-3" data-test="agent-housekeeping" aria-labelledby="housekeeping-heading">
    <h2 id="housekeeping-heading" class="sr-only">Housekeeping</h2>

    <Panel :title="CHANGES_TITLE">
      <template #actions>
        <BaseButton size="sm" variant="secondary" :disabled="h.busy.value || !h.newest.value?.undoable" data-test="changes-undo" @click="undo">{{ CHANGES_UNDO }}</BaseButton>
      </template>
      <p v-if="!h.changes.value.length" class="m-0 text-muted" data-test="changes-empty">{{ CHANGES_EMPTY }}</p>
      <ul v-else class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]" aria-label="Recent changes">
        <li v-for="(c, i) in h.changes.value" :key="c.at + c.name" class="flex flex-wrap items-baseline gap-2" data-test="change-row">
          <span class="text-muted">{{ new Date(c.at).toLocaleString() }}</span>
          <span class="text-secondary">{{ c.kind }}</span>
          <span class="font-mono text-primary">{{ c.name }}</span>
          <span class="text-secondary">{{ c.action }}</span>
          <span v-if="i === 0 && !c.undoable" class="text-faint">{{ CHANGES_NOT_UNDOABLE }}</span>
        </li>
      </ul>
    </Panel>

    <Panel v-if="h.idle.value.length" :title="IDLE_TITLE">
      <p class="m-0 mb-2 text-muted">{{ IDLE_BODY(h.idleAfter.value) }}</p>
      <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]" aria-label="Idle items">
        <li v-for="i in h.idle.value" :key="i.kind + i.name" class="flex flex-wrap items-center gap-2" data-test="idle-row">
          <span class="text-secondary">{{ i.kind }}</span>
          <span class="font-mono text-primary">{{ i.name }}</span>
          <span v-if="i.idle_days" class="text-state-running">{{ idleDays(i.idle_days) }}</span>
          <BaseButton variant="ghost" size="sm" :disabled="h.busy.value" data-test="idle-keep" @click="keep(i.kind, i.name, !i.kept)">{{ i.kept ? IDLE_UNKEEP : IDLE_KEEP }}</BaseButton>
        </li>
      </ul>
    </Panel>

    <Panel :title="WATCHES_TITLE">
      <template #actions>
        <BaseButton size="sm" icon="plus" :disabled="adding || (h.watches.value?.watches.length ?? 0) >= (h.watches.value?.max ?? 0)" data-test="watch-add" @click="adding = true">{{ WATCHES_ADD }}</BaseButton>
      </template>
      <p class="m-0 mb-2 max-w-[68ch] text-muted">{{ WATCHES_INTRO }}</p>
      <Callout v-if="noChannel" tone="warning" :title="WATCHES_NO_CHANNEL_TITLE" class="mb-2" data-test="watch-no-channel">{{ WATCHES_NO_CHANNEL_BODY }}</Callout>

      <form v-if="adding" class="mb-3 flex flex-col gap-2" data-test="watch-form" @submit.prevent="save">
        <p v-if="!sources.length" class="m-0 text-muted">{{ WATCHES_NO_SOURCES }}</p>
        <template v-else>
          <input v-model="form.label" type="text" maxlength="40" class="form-control" :placeholder="WATCH_LABEL" :aria-label="WATCH_LABEL" autocomplete="off" data-test="watch-label" />
          <div class="grid gap-2 md:grid-cols-3">
            <select v-model="form.source" class="form-control" :aria-label="WATCH_SOURCE" data-test="watch-source" @change="pickSource">
              <option value="" disabled>{{ WATCH_SOURCE }}</option>
              <option v-for="s in sources" :key="s.name" :value="s.name">{{ s.name }}</option>
            </select>
            <select v-model="form.read" class="form-control" :aria-label="WATCH_READ" data-test="watch-read" @change="form.field = ''">
              <option value="" disabled>{{ WATCH_READ }}</option>
              <option v-for="r in reads" :key="r.name" :value="r.name">{{ r.name }}</option>
            </select>
            <select v-model="form.field" class="form-control" :aria-label="WATCH_FIELD" data-test="watch-field">
              <option value="" disabled>{{ WATCH_FIELD }}</option>
              <option v-for="f in fields" :key="f.path" :value="f.path">{{ f.label || f.path }}</option>
            </select>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[length:var(--text-small)] text-secondary">{{ WATCH_LINE }}</span>
            <select v-model="form.op" class="form-control w-auto" :aria-label="WATCH_LINE" data-test="watch-op">
              <option v-for="(words, op) in WATCH_OP_WORDS" :key="op" :value="op">{{ words }}</option>
            </select>
            <input v-if="form.op !== 'changes'" v-model.number="form.value" type="number" step="any" class="form-control w-32" :aria-label="WATCH_LINE_VALUE" data-test="watch-value" />
            <span class="text-[length:var(--text-small)] text-secondary">{{ WATCH_EVERY }}</span>
            <select v-model.number="form.every" class="form-control w-auto" :aria-label="WATCH_EVERY" data-test="watch-every">
              <option v-for="c in WATCH_EVERY_CHOICES" :key="c.seconds" :value="c.seconds">{{ c.label }}</option>
            </select>
          </div>
          <div class="flex gap-2">
            <BaseButton type="submit" size="sm" :disabled="!canSave || h.busy.value" data-test="watch-save">{{ WATCH_SAVE }}</BaseButton>
            <BaseButton variant="ghost" size="sm" @click="adding = false">Cancel</BaseButton>
          </div>
        </template>
      </form>

      <p v-if="!watchList.length && !adding" class="m-0 text-muted" data-test="watches-empty">{{ WATCHES_EMPTY }}</p>
      <ul v-else-if="watchList.length" class="m-0 flex list-none flex-col divide-y divide-hairline p-0" aria-label="Value watches">
        <li v-for="w in watchList" :key="w.id" class="flex flex-wrap items-baseline justify-between gap-2 py-2 text-[length:var(--text-small)]" data-test="watch-row">
          <span class="flex flex-wrap items-baseline gap-2">
            <span class="font-semibold text-primary">{{ w.label }}</span>
            <span class="text-secondary">{{ w.source }} · {{ w.read }} {{ WATCH_OP_WORDS[w.op] }}<template v-if="w.op !== 'changes'"> {{ w.value }}</template></span>
            <span v-if="w.problem" class="text-state-error">{{ w.problem }}</span>
            <span v-else-if="w.shown" class="font-mono" :class="w.crossed ? 'text-state-running' : 'text-muted'">{{ w.shown }}</span>
          </span>
          <BaseButton variant="ghost" size="sm" :disabled="h.busy.value" data-test="watch-remove" @click="remove(w.id, w.label)">{{ WATCH_REMOVE }}</BaseButton>
        </li>
      </ul>
    </Panel>
  </section>
</template>
