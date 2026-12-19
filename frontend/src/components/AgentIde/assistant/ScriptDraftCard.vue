<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { ScriptsService } from "../../../services/agents/scriptsService"
import { HttpError } from "../../../services/httpClient"
import { errorMessage } from "../../../utils/errors"
import { toAgentsTools } from "../../../router/routes"
import type { ScriptBuildView, ScriptDraftCard } from "../../../types/agentHousekeeping"

// A script the assistant asked the core to build (ADR-0152). The build runs in the core and takes minutes, so the card follows it by id: it shows how
// long it has run, survives a reload, and can be stopped. The assistant never writes the code and never sees the data. Everything shown from the
// build (the script, its dry-run result, the failure) is the core's own words, drawn as text. Adding it is the owner's press; the assistant cannot.
const props = defineProps<{ card: ScriptDraftCard }>()
const emit = defineEmits<{ dismiss: []; added: [scriptId: string] }>()

const POLL_MS = 3000
const GONE = "This build is no longer kept: ask the assistant again."
const router = useRouter()
const build = ref<ScriptBuildView | null>(null)
const problem = ref("")
const gone = ref(false)
const title = ref(props.card.request.slice(0, 60))
const saving = ref(false)
const addedHere = ref(false)
const removed = ref(false)
const scriptId = ref(props.card.scriptId ?? "")
const showCode = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
let stopped = false

const state = computed(() => (gone.value ? "gone" : (build.value?.state ?? "waiting")))
const added = computed(() => addedHere.value || !!props.card.added)
const label = computed(() => {
  if (added.value && removed.value) return "Script · removed"
  if (added.value) return "Script added"
  return { waiting: "Script · waiting for the model", building: "Script · building", ready: "Script · ready, not added yet", failed: "Script · not built", gone: "Script · build forgotten" }[state.value]
})
const elapsed = computed(() => {
  const seconds = Math.max(0, build.value?.elapsed_seconds ?? 0)
  return seconds >= 60 ? `${Math.floor(seconds / 60)} min so far` : `${seconds} s so far`
})
// What the build is doing now, in the core's stages. The counts are characters the model has written, so a long think still shows as movement.
const STUCK_AFTER_SECONDS = 90
const stage = computed(() => {
  const b = build.value
  const chars = (b?.chars ?? 0).toLocaleString("en-GB")
  switch (b?.stage) {
    case "asking": return "Sent to the model; waiting for its first words"
    case "loading": return "The model is being loaded, which takes 20 to 30 seconds"
    case "thinking": return `The model is thinking it through: ${chars} characters so far`
    case "writing": return `The model is writing the script: ${chars} characters so far`
    case "testing": return "Testing the script on your data now"
    case "fixing": return "The first script crashed on your data, so the model is writing it again, told where"
    default: return state.value === "waiting" ? "Waiting for the model to be free" : "Building"
  }
})
const quiet = computed(() => state.value === "building" && (build.value?.idle_seconds ?? 0) >= STUCK_AFTER_SECONDS)
const resultText = computed(() => (build.value?.result === undefined ? "" : JSON.stringify(build.value.result, null, 2)))
const running = computed(() => state.value === "waiting" || state.value === "building")

async function poll() {
  if (stopped || added.value) return
  try {
    build.value = await ScriptsService.build(props.card.build)
    problem.value = ""
  } catch (e) {
    if (e instanceof HttpError && e.status === 404) {
      gone.value = true
      return
    }
    problem.value = errorMessage(e, "The build could not be read just now.")
  }
  if (!stopped && (running.value || problem.value)) timer = setTimeout(poll, POLL_MS)
}

// An added script the owner has since removed is shown as such, with a button that puts it back (the core keeps the last few removed ones).
async function checkStillSaved() {
  if (!scriptId.value) return
  try {
    const saved = await ScriptsService.list()
    removed.value = !saved.scripts.some((s) => s.id === scriptId.value)
  } catch {
    removed.value = false
  }
}

onMounted(() => {
  if (added.value) void checkStillSaved()
  else void poll()
})
onBeforeUnmount(() => {
  stopped = true
  clearTimeout(timer)
})

async function cancel() {
  try {
    await ScriptsService.cancel(props.card.build)
    clearTimeout(timer)
    await poll()
  } catch (e) {
    problem.value = errorMessage(e, "The build was not stopped.")
  }
}

async function addAgain() {
  saving.value = true
  problem.value = ""
  try {
    const saved = await ScriptsService.restore(scriptId.value)
    scriptId.value = saved.id
    removed.value = false
    emit("added", saved.id)
  } catch (e) {
    problem.value = e instanceof HttpError && e.status === 404 ? "This script is no longer kept: ask the assistant to build it again." : errorMessage(e, "The script was not added back.")
  } finally {
    saving.value = false
  }
}

async function add() {
  saving.value = true
  problem.value = ""
  try {
    const saved = await ScriptsService.save({ build: props.card.build, title: title.value, source: props.card.source, read: props.card.read })
    addedHere.value = true
    scriptId.value = saved?.id ?? ""
    emit("added", scriptId.value)
  } catch (e) {
    if (e instanceof HttpError && e.status === 404) gone.value = true
    else problem.value = errorMessage(e, "The script was not added.")
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="script-draft" :class="{ 'is-added': added, 'is-failed': state === 'failed' || state === 'gone' }" role="group" :aria-label="label" data-test="script-draft-card">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="added ? 'text-state-success' : 'text-state-running'" data-test="script-draft-label">{{ label }}</p>
    <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="script-draft-request">{{ card.request }}</p>
    <p class="m-0 break-all font-mono text-[length:var(--text-micro)] text-muted">{{ card.source }} · {{ card.read }}</p>

    <template v-if="added && removed">
      <p class="m-0 text-secondary" data-test="script-draft-removed">Removed from your scripts. You can add it back as it was.</p>
      <p v-if="problem" class="m-0 text-state-error" role="alert" data-test="script-draft-error">{{ problem }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="saving" data-test="script-draft-add-again" @click="addAgain">Add again</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else-if="added">
      <p class="m-0 text-secondary" data-test="script-draft-added">Added. Ask the assistant to show it in a panel, or manage it under Agents, Tools, Panels.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" @click="router.push(toAgentsTools('panels'))">Open Panels</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else-if="running">
      <p class="m-0 text-secondary" data-test="script-draft-progress">
        {{ stage }}<template v-if="build"> · {{ elapsed }}<template v-if="build.try === 2"> · second try</template></template>.
      </p>
      <p v-if="quiet" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="script-draft-quiet">Nothing has changed for {{ build?.idle_seconds }} s. The model may be stuck: you can stop it and ask again.</p>
      <p v-else class="m-0 text-[length:var(--text-small)] text-muted" data-test="script-draft-why">A local model thinks before it writes, and is loaded first if another model had the computer. It usually takes 1 to 4 minutes; you can keep chatting or reload.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" data-test="script-draft-cancel" @click="cancel">Stop</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'ready'">
      <p class="m-0 text-[length:var(--text-small)] text-secondary" data-test="script-draft-chips">No internet · No files · No secrets · Sees only the shape of the data</p>
      <div v-if="resultText" class="flex flex-col gap-1">
        <p class="m-0 text-[length:var(--text-small)] text-muted">What it gives on your data now:</p>
        <pre class="script-pre" data-test="script-draft-result">{{ resultText }}</pre>
      </div>
      <button type="button" class="self-start text-left text-[length:var(--text-small)] text-accent underline" data-test="script-draft-toggle" :aria-expanded="showCode" @click="showCode = !showCode">{{ showCode ? "Hide the script" : "Show the script" }}</button>
      <pre v-if="showCode" class="script-pre" data-test="script-draft-code">{{ build?.code }}</pre>
      <label class="flex flex-col gap-1 text-[length:var(--text-small)] text-secondary">Name
        <input v-model="title" maxlength="60" class="min-h-11 rounded-[var(--radius-sm)] border border-strong bg-surface px-2 text-primary" data-test="script-draft-title" />
      </label>
      <p v-if="problem" class="m-0 text-state-error" role="alert" data-test="script-draft-error">{{ problem }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="saving || !title.trim()" data-test="script-draft-add" @click="add">Add script</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="saving" data-test="script-draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-state-error" role="alert" data-test="script-draft-failed">{{ state === "gone" ? GONE : (build?.sentence || "The script could not be built.") }}</p>
      <p v-if="state === 'failed' && build?.detail" class="m-0 text-[length:var(--text-small)]" data-test="script-draft-detail">{{ build.detail }}<template v-if="build.try === 2"> The model was asked once more and it still failed.</template></p>
      <p v-if="state === 'failed' && build?.reason" class="m-0 text-[length:var(--text-small)]" data-test="script-draft-reason">The builder said: {{ build.reason }}</p>
      <p v-if="state === 'failed' && build?.fields?.length" class="m-0 text-[length:var(--text-small)] text-muted" data-test="script-draft-fields">The data holds only: {{ build.fields.join(', ') }}. If the field you need is missing, the source's read has to request it.</p>
      <p v-if="state === 'failed'" class="m-0 text-[length:var(--text-small)] text-muted">Ask the assistant again, in other words or for something smaller.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" data-test="script-draft-dismiss" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.script-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.script-draft.is-added { border-left-color: rgb(var(--state-success)); }
.script-draft.is-failed { border-left-color: rgb(var(--state-error)); }
.script-pre { @apply m-0 max-h-60 overflow-auto whitespace-pre-wrap break-words rounded-[var(--radius-sm)] bg-surface-hover p-2 font-mono text-[length:var(--text-small)] text-primary; }
</style>
