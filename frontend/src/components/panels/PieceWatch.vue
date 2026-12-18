<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useSourceReads } from "../../composables/agents/useSourceReads"
import { useWatches } from "../../composables/agents/useWatches"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { useToast } from "../../composables/useToast"
import { LINE_UNITS, defaultLineUnit } from "../../domain/units"
import { lineUnit, watchId, watchOf, watchPhrase, watchTarget } from "../../domain/watches"
import {
  CORE_WATCH_SOURCE, watchButton, WATCH_CANCEL, WATCH_EVERY, WATCH_EVERY_CHOICES, WATCH_FULL, WATCH_LAST, WATCH_LINE, WATCH_LINE_VALUE, WATCH_MORE, WATCH_NAME, WATCH_NO_CHANNEL, WATCH_NOW,
  WATCH_OP_WORDS, WATCH_SAVE, WATCH_STARTED, WATCH_STOP, WATCH_STOPPED,
} from "../../constants/agentHousekeeping"
import type { PanelPiece, PieceView } from "../../types/panels"
import type { UnitChoice, WatchOp } from "../../types/agentHousekeeping"

// Under a number of a dashboard panel: Watch this, or what already watches it. A number can be watched when an HTTP source's read picks it out
// (watchTarget); any other number shows nothing here. One question in plain words: tell me when it goes above or below a line, or changes.
// `face` is the card's face: only what already watches the number (information, so it stays). `settings` is where a watch is started, in the
// card's Settings beside Fix and Delete, so the face of a narrow card stays as it is.
const props = defineProps<{ piece: PanelPiece | undefined; view: PieceView; placement: "face" | "settings" }>()

const { sources, load: loadSources } = useSourceReads()
const w = useWatches()
const toast = useToast()
const refresh = useAgentsRefresh()
const open = ref(false)
// The line is text so a time or a size can start empty (the card shows it as 1h 29m, so there is no plain number to start from).
const form = reactive({ op: "above" as WatchOp, line: "", name: "", every: 3600, unit: LINE_UNITS.duration[2]! as UnitChoice })

onMounted(() => {
  void loadSources()
  if (!w.answer.value) void w.load()
})
// A source saved or removed elsewhere on the page changes what can be watched; a card that reads again shows how its watch last looked.
watch(refresh.tick, () => void loadSources())
watch(() => props.view, () => { if (target.value) void w.load() })
// The line a move starts from is a modest percent, not the number now shown (which is in the field's own unit).
watch(() => form.op, (op) => { if (op === "moves") form.line = "5" })

const target = computed(() => watchTarget(props.piece, sources.value))
const field = computed(() => {
  const t = target.value
  return t ? sources.value.find((s) => s.name === t.source)?.reads.find((r) => r.name === t.read)?.fields?.find((f) => f.path === t.field) : undefined
})
const watching = computed(() => (target.value ? w.ofValue(target.value.source, target.value.read, target.value.field) : []))
// A number of this computer has no source field: its unit is the card's own (%, GB).
const unit = computed(() => (target.value?.source === CORE_WATCH_SOURCE ? target.value.unit ?? "" : lineUnit(field.value)))
const kind = computed(() => target.value?.kind)
const lineNumber = computed(() => (String(form.line).trim() === "" ? NaN : Number(form.line)))
// What is sent: the line in the base unit the stack compares (seconds, bytes), or the plain number as typed.
// A move's line is a percent of the last look: it never takes the field's unit.
const moves = computed(() => form.op === "moves")
const lineBase = computed(() => (kind.value && !moves.value ? lineNumber.value * form.unit.factor : lineNumber.value))
const canStart = computed(() => form.op === "changes" || (Number.isFinite(lineNumber.value) && (!moves.value || lineNumber.value > 0)))
const showNow = computed(() => props.view.value ?? (props.view.number !== undefined ? String(props.view.number) : ""))
const disabledWhy = computed(() => (w.noChannel.value ? WATCH_NO_CHANNEL : w.full.value ? WATCH_FULL(w.answer.value?.max ?? 0) : ""))

function begin() {
  form.op = "above"
  form.line = kind.value || props.view.number === undefined ? "" : String(props.view.number)
  form.unit = kind.value ? defaultLineUnit(kind.value) : form.unit
  form.name = props.view.title || target.value?.label || ""
  form.every = 3600
  open.value = true
}
async function save() {
  const t = target.value
  if (!t) return
  const label = form.name.trim() || props.view.title || t.label
  const id = watchId(label, w.list.value.map((x) => x.id))
  if (!(await w.add(watchOf({ id, label, source: t.source, read: t.read, field: t.field, op: form.op, value: form.op === "changes" ? 0 : lineBase.value, every: form.every })))) return toast.error(w.error.value)
  toast.success(WATCH_STARTED(label))
  open.value = false
}
async function stop(id: string, label: string) {
  if (await w.remove(id)) toast.success(WATCH_STOPPED(label))
  else toast.error(w.error.value)
}
</script>

<template>
  <div v-if="target && (placement === 'settings' || watching.length)" class="flex flex-col gap-1.5" data-test="piece-watch">
    <ul v-if="placement === 'face' && watching.length" class="m-0 flex list-none flex-col gap-0.5 p-0" aria-label="Watches on this number">
      <li v-for="x in watching" :key="x.id" class="flex flex-wrap items-center gap-x-2 text-[length:var(--text-micro)] text-muted" data-test="piece-watch-row">
        <span :class="x.problem ? 'text-state-error' : x.crossed ? 'text-state-running' : ''">Watching · {{ watchPhrase(x, kind) }}</span>
        <span v-if="x.problem" class="text-state-error">{{ x.problem }}</span>
        <span v-else-if="x.shown" class="font-mono">{{ WATCH_LAST(x.shown) }}</span>
        <BaseButton variant="ghost" size="sm" :disabled="w.busy.value" data-test="piece-watch-stop" @click="stop(x.id, x.label)">{{ WATCH_STOP }}</BaseButton>
      </li>
    </ul>
    <div v-if="placement === 'settings' && !open">
      <BaseButton variant="secondary" size="sm" :disabled="!!disabledWhy" :title="disabledWhy || undefined" data-test="piece-watch-open" @click="begin">{{ watchButton(view.title) }}</BaseButton>
      <span v-if="disabledWhy" class="ml-1 text-[length:var(--text-micro)] text-faint" data-test="piece-watch-why">{{ disabledWhy }}</span>
    </div>
    <form v-else-if="placement === 'settings'" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-canvas p-3" data-test="piece-watch-form" @submit.prevent="save">
      <div class="flex flex-wrap items-center gap-2 text-[length:var(--text-small)] text-secondary">
        <span>{{ WATCH_LINE }}</span>
        <select v-model="form.op" class="form-control w-auto" :aria-label="WATCH_LINE" data-test="piece-watch-op">
          <option v-for="(words, op) in WATCH_OP_WORDS" :key="op" :value="op">{{ words }}</option>
        </select>
        <template v-if="form.op !== 'changes'">
          <input v-model="form.line" type="number" step="any" class="form-control w-28" :aria-label="WATCH_LINE_VALUE" data-test="piece-watch-value" />
          <span v-if="moves" class="text-muted">%</span>
          <select v-else-if="kind" v-model="form.unit" class="form-control w-auto" aria-label="Unit of the line" data-test="piece-watch-unit">
            <option v-for="u in LINE_UNITS[kind]" :key="u.label" :value="u">{{ u.label }}</option>
          </select>
          <span v-else-if="unit" class="text-muted">{{ unit }}</span>
        </template>
      </div>
      <p v-if="showNow" class="m-0 text-[length:var(--text-micro)] text-faint">{{ WATCH_NOW(showNow) }}</p>
      <details class="text-[length:var(--text-small)]">
        <summary class="cursor-pointer text-muted">{{ WATCH_MORE }}</summary>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <input v-model="form.name" type="text" maxlength="40" class="form-control w-48" :aria-label="WATCH_NAME" autocomplete="off" data-test="piece-watch-name" />
          <label class="flex items-center gap-2 text-secondary">{{ WATCH_EVERY }}
            <select v-model.number="form.every" class="form-control w-auto" data-test="piece-watch-every">
              <option v-for="c in WATCH_EVERY_CHOICES" :key="c.seconds" :value="c.seconds">{{ c.label }}</option>
            </select>
          </label>
        </div>
      </details>
      <div class="flex gap-2">
        <BaseButton type="submit" variant="primary" size="sm" :disabled="w.busy.value || !canStart" data-test="piece-watch-save">{{ WATCH_SAVE }}</BaseButton>
        <BaseButton variant="ghost" size="sm" @click="open = false">{{ WATCH_CANCEL }}</BaseButton>
      </div>
    </form>
  </div>
</template>
