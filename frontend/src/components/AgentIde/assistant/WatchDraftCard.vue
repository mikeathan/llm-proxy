<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { useSourceReads } from "../../../composables/agents/useSourceReads"
import { useWatches } from "../../../composables/agents/useWatches"
import { coreUnitOf, draftSentence } from "../../../domain/watches"
import { unitKind } from "../../../domain/units"
import { CORE_WATCH_SOURCE, WATCH_FULL, WATCH_NO_CHANNEL } from "../../../constants/agentHousekeeping"
import { toAgentsTools } from "../../../router/routes"
import type { WatchDraftCard } from "../../../types/agentHousekeeping"

// A value watch the assistant proposes. Everything on it is the tool's checked watch and the number it read just now (never the model's words),
// shown as text. Nothing runs until the owner presses Start watching: that is the same signed-in save as "Watch this" on a card (no passphrase),
// and the assistant cannot press it. The server checks the watch again when it is saved.
const props = defineProps<{ card: WatchDraftCard }>()
const emit = defineEmits<{ dismiss: []; started: [] }>()

const router = useRouter()
const { sources, load: loadSources } = useSourceReads()
const w = useWatches()
const saving = ref(false)
const failure = ref("")
const startedHere = ref(false)

onMounted(() => {
  void loadSources()
  if (!w.answer.value) void w.load()
})

const watch = computed(() => props.card.watch)
// A size or a time is typed in bytes or seconds: written in words from the field's own unit. A number of this computer carries its own.
const kind = computed(() => {
  if (watch.value.source === CORE_WATCH_SOURCE) return undefined
  const field = sources.value.find((s) => s.name === watch.value.source)?.reads.find((r) => r.name === watch.value.read)?.fields?.find((f) => f.path === watch.value.field)
  return unitKind(field?.unit)
})
const sentence = computed(() => draftSentence(watch.value, kind.value))
const nowText = computed(() => props.card.now + (watch.value.source === CORE_WATCH_SOURCE ? coreUnitOf(watch.value.field) : ""))
const sendsTo = computed(() => (w.answer.value ? w.answer.value.channels : props.card.channels).join(", "))
// The same number and kind of line already watched is this watch started (also after a reload), so Start is never offered twice.
const alreadyWatched = computed(() => w.ofValue(watch.value.source, watch.value.read, watch.value.field).some((x) => x.op === watch.value.op))
const started = computed(() => startedHere.value || !!props.card.started || alreadyWatched.value)
const why = computed(() => (w.noChannel.value ? WATCH_NO_CHANNEL : w.full.value ? WATCH_FULL(w.answer.value?.max ?? 0) : ""))
const label = computed(() => (started.value ? "Watching" : "Watch draft · not started yet"))

async function start() {
  saving.value = true
  failure.value = ""
  try {
    if (await w.add(watch.value)) {
      startedHere.value = true
      emit("started")
    } else failure.value = w.error.value || "The watch was not started."
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="watch-draft" :class="{ 'is-started': started }" role="group" :aria-label="label" data-test="watch-draft-card">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="started ? 'text-state-success' : 'text-state-running'">{{ label }}</p>
    <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="watch-draft-sentence">{{ sentence }}</p>
    <p class="m-0 text-[length:var(--text-small)] text-secondary" data-test="watch-draft-now">Now {{ nowText }}<template v-if="sendsTo"> · a message goes to {{ sendsTo }}</template></p>
    <p class="m-0 break-all font-mono text-[length:var(--text-micro)] text-muted" data-test="watch-draft-source">{{ watch.source }} · {{ watch.read }} · {{ watch.field }}</p>

    <template v-if="started">
      <p class="m-0 text-secondary" data-test="watch-draft-started">Watching · it looks on its own and tells you when the line is crossed. Stop it any time under Agents, Tools, Sources.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" @click="router.push(toAgentsTools('sources'))">Open Sources</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-secondary">Nothing runs until you start it; the assistant cannot start it for you.</p>
      <p v-if="why" class="m-0 text-[length:var(--text-small)] text-muted" data-test="watch-draft-why">{{ why }}</p>
      <p v-if="failure" class="m-0 text-state-error" role="alert" data-test="watch-draft-error">{{ failure }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="saving || !!why" :title="why || undefined" data-test="watch-draft-start" @click="start">Start watching</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="saving" data-test="watch-draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.watch-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.watch-draft.is-started { border-left-color: rgb(var(--state-success)); }
</style>
