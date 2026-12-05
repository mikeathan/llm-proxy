<script setup lang="ts">
import { computed, nextTick, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { SourcesService } from "../../services/agents/sourcesService"
import { isPassphraseRefused } from "../../services/httpClient"
import { bodyOf } from "../../domain/sources"
import { errorMessage } from "../../utils/errors"
import {
  SOURCE_DISCOVER, SOURCE_DISCOVER_AGAIN, SOURCE_MOVED_TITLE, sourceMovedWhy, SOURCE_DISCOVER_RUN, SOURCE_DISCOVER_FILTER, SOURCE_DISCOVER_HINT, SOURCE_DISCOVER_PATH, sourceDiscoverAdd, sourceDiscoverFound, sourceDiscoverMore,
  sourceDiscoverNeed,
} from "../../constants/panels"
import SourceUntrusted from "./SourceUntrusted.vue"
import TrustFindings from "./TrustFindings.vue"
import type { SourceCandidate, SourceCertificate, SourceDiscoverAnswer, SourceForm } from "../../types/panels"

// Finds a service's reads in its own API description (ADR-0099). The server fetches the description with the form's address and key (the
// passphrase is asked, as for Test) and lists the GET operations that need no value; the owner ticks the ones to add. Nothing is saved here.
// `moved` names the reads that answered before and now get a 404 (ADR-0113): the panel opens on its own and the button says to look again.
const props = defineProps<{ form: SourceForm; canRun: boolean; room: number; moved?: string[] }>()
const emit = defineEmits<{ add: [reads: SourceCandidate[]]; trust: [certificate: SourceCertificate] }>()

const open = ref(!!props.moved?.length)
const specPath = ref("")
const running = ref(false)
const answer = ref<SourceDiscoverAnswer | null>(null)
const filter = ref("")
const picked = ref<Set<string>>(new Set())

const found = computed(() => answer.value?.found ?? null)
const shown = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const all = found.value?.reads ?? []
  return q ? all.filter((c) => c.path.toLowerCase().includes(q) || (c.about ?? "").toLowerCase().includes(q)) : all
})

async function run() {
  running.value = true
  answer.value = null
  picked.value = new Set()
  try {
    answer.value = await SourcesService.discover({ ...bodyOf(props.form), ...(specPath.value.trim() ? { spec_path: specPath.value.trim() } : {}) })
  } catch (err) {
    if (!isPassphraseRefused(err)) answer.value = { ok: false, problem: errorMessage(err, "The description could not be read.") }
  } finally {
    running.value = false
  }
}

// Trusting the certificate puts it in the form (the detail does that); once the form has it, the search is made again.
async function trust(certificate: SourceCertificate) {
  emit("trust", certificate)
  await nextTick()
  await run()
}

function toggle(path: string, on: boolean) {
  const next = new Set(picked.value)
  if (on && next.size < props.room) next.add(path)
  else next.delete(path)
  picked.value = next
}

function addPicked() {
  emit("add", (found.value?.reads ?? []).filter((c) => picked.value.has(c.path)))
  answer.value = null
  picked.value = new Set()
  open.value = false
}
</script>

<template>
  <div class="flex flex-col gap-2" data-test="source-discover">
    <div v-if="moved?.length" class="flex flex-col gap-0.5 border-l-2 border-state-running px-3 py-1" data-test="source-moved">
      <p class="m-0 text-[length:var(--text-small)] font-semibold text-primary">{{ SOURCE_MOVED_TITLE }}</p>
      <p class="m-0 text-[length:var(--text-small)] text-secondary">{{ sourceMovedWhy(moved) }}</p>
    </div>
    <div><BaseButton variant="ghost" size="sm" :aria-expanded="open" data-test="source-discover-toggle" @click="open = !open">{{ moved?.length ? SOURCE_DISCOVER_AGAIN : SOURCE_DISCOVER }}</BaseButton></div>
    <div v-if="open" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-canvas p-3" data-test="source-discover-panel">
    <div class="flex flex-wrap items-end gap-2">
      <label class="flex min-w-[12rem] flex-1 flex-col gap-1 text-[length:var(--text-small)] text-secondary">
        {{ SOURCE_DISCOVER_PATH }}
        <input v-model="specPath" type="text" class="form-control font-mono" placeholder="/openapi.json" autocomplete="off" spellcheck="false" data-test="source-discover-path" />
      </label>
      <BaseButton variant="secondary" size="sm" class-name="min-h-11" :loading="running" :disabled="!canRun || running" data-test="source-discover-run" @click="run">{{ SOURCE_DISCOVER_RUN }}</BaseButton>
    </div>
    <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_DISCOVER_HINT }}</p>
    <SourceUntrusted v-if="answer?.untrusted" :untrusted="answer.untrusted" @trust="trust" />
    <p v-if="answer && !answer.ok" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error break-words" data-test="source-discover-problem">{{ answer.problem }}</p>
    <template v-if="found">
      <p class="m-0 text-[length:var(--text-small)] text-secondary" data-test="source-discover-found">{{ sourceDiscoverFound(found.reads.length, found.title, found.version) }}</p>
      <TrustFindings :findings="found.findings" />
      <p v-if="found.need_values" class="m-0 text-[length:var(--text-micro)] text-faint">{{ sourceDiscoverNeed(found.need_values) }}</p>
      <p v-if="found.more" class="m-0 text-[length:var(--text-micro)] text-faint">{{ sourceDiscoverMore(found.more) }}</p>
      <input v-if="found.reads.length > 8" v-model="filter" type="search" class="form-control" :placeholder="SOURCE_DISCOVER_FILTER" :aria-label="SOURCE_DISCOVER_FILTER" data-test="source-discover-filter" />
      <ul class="m-0 flex max-h-64 list-none flex-col divide-y divide-hairline overflow-auto p-0">
        <li v-for="c in shown" :key="c.path">
          <label class="flex min-h-11 items-start gap-2 py-1.5 text-[length:var(--text-small)]">
            <input type="checkbox" class="mt-1" :checked="picked.has(c.path)" :disabled="!picked.has(c.path) && picked.size >= room" data-test="source-discover-pick" @change="toggle(c.path, ($event.target as HTMLInputElement).checked)" />
            <span class="flex min-w-0 flex-col">
              <span class="break-all font-mono text-primary">{{ c.path }}</span>
              <span v-if="c.about" class="text-muted break-words">{{ c.about }}</span>
            </span>
          </label>
        </li>
      </ul>
      <div><BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="picked.size === 0" data-test="source-discover-add" @click="addPicked">{{ sourceDiscoverAdd(picked.size) }}</BaseButton></div>
    </template>
    </div>
  </div>
</template>
