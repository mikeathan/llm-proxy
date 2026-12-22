<script setup lang="ts">
import { computed, nextTick, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import Icon from "../icons/Icon.vue"
import PanelDraftCard from "../AgentIde/assistant/PanelDraftCard.vue"
import ScriptDraftCardView from "../AgentIde/assistant/ScriptDraftCard.vue"
import ChoiceValues from "../panels/ChoiceValues.vue"
import ScriptCodeBlock from "./ScriptCodeBlock.vue"
import { SCRIPT_CHANGE, SCRIPT_CHANGE_BUILD, SCRIPT_CHANGE_HINT, SCRIPT_CHANGE_LABEL, SCRIPT_CHANGE_MAX, SCRIPT_ON_NO_PANEL, SCRIPT_SHOW_PANEL, SCRIPT_STANDING_WORDS, SCRIPTS_NO_DATE, scriptShownBy } from "../../constants/scripts"
import { goneWords, scriptReads, scriptStanding } from "../../domain/scripts"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import type { ScriptDraftCard, ScriptStanding, ScriptView } from "../../types/agentHousekeeping"
import type { PanelDraftCard as PanelDraft } from "../../types/panels"
import type { OverflowMenuItem } from "../../types/ui"

// One saved script, drawn as the Panels page draws a panel's row: a dot for how it stands (words only when it needs a look), its name, which opens the rest
// under the row, what it reads, which panels show it, Change, and a menu (neither while
// rows are being ticked). Open, it says what it was asked, how its last run went and shows its code as text.
// Change asks here for what should change and follows that build here; the code is never edited by hand.
const props = defineProps<{
  script: ScriptView; busy: boolean; drafting: boolean; problem?: string; draft?: PanelDraft; change?: ScriptDraftCard
  selecting: boolean; ticked: boolean
  /** Starts the change; answers whether it started, so the words stay when it did not. */
  startChange: (words: string) => Promise<boolean>
  rename: (title: string) => Promise<boolean>
}>()
const emit = defineEmits<{ tick: [on: boolean]; toggle: []; remove: []; panel: []; "close-draft": []; "close-change": []; changed: [savedAs: string, replaced: boolean] }>()

const DOT: Record<ScriptStanding, string> = { ok: "bg-state-success", idle: "bg-surface-active", off: "bg-surface-active", failing: "bg-state-error", gone: "bg-state-error" }
const TONE: Record<ScriptStanding, string> = { ok: "", idle: "", off: "bg-surface-hover text-secondary", failing: "bg-state-error/15 text-state-error", gone: "bg-state-error/15 text-state-error" }
const TOUCH = "min-h-11 sm:min-h-0"
const standing = computed(() => scriptStanding(props.script))
const open = ref(false)
const asking = ref(false)
const words = ref("")
const starting = ref(false)
const box = ref<HTMLTextAreaElement | null>(null)
const renaming = ref(false)
const title = ref("")
const titleBox = ref<HTMLInputElement | null>(null)

const menu = computed<OverflowMenuItem[]>(() => [
  { id: "panel", label: SCRIPT_SHOW_PANEL, disabled: props.drafting || !!props.script.gone || !!props.script.off, dataTest: "saved-script-panel-menu" },
  { id: "rename", label: "Rename", dataTest: "saved-script-rename" },
  { id: "toggle", label: props.script.off ? "Switch on" : "Switch off", disabled: props.busy, dataTest: "saved-script-toggle" },
  { id: "remove", label: "Remove", danger: true, separated: true, disabled: props.busy, dataTest: "saved-script-remove" },
])
function pick(id: string) {
  if (id === "rename") void startRename()
  else if (id === "panel") emit("panel")
  else if (id === "toggle") emit("toggle")
  else if (id === "remove") emit("remove")
}

async function startRename() {
  title.value = props.script.title
  renaming.value = true
  await nextTick()
  titleBox.value?.focus()
}
async function saveRename() {
  const next = title.value.trim()
  if (!next || next === props.script.title || (await props.rename(next))) renaming.value = false
}

async function askChange() {
  asking.value = !asking.value
  await nextTick()
  box.value?.focus()
}
async function sendChange() {
  starting.value = true
  try {
    if (!(await props.startChange(words.value.trim()))) return
    asking.value = false
    words.value = ""
  } finally {
    starting.value = false
  }
}
</script>

<template>
  <li class="flex min-w-0 flex-col gap-2 px-3 py-2 text-[length:var(--text-small)]" :data-standing="standing" data-test="saved-script-row">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 sm:grid sm:grid-cols-[minmax(0,5fr)_minmax(0,4fr)_minmax(0,4fr)_auto]">
      <span class="order-1 flex min-w-0 flex-1 items-center gap-1">
        <label v-if="selecting" class="flex flex-none cursor-pointer items-center justify-center max-sm:min-h-11 max-sm:min-w-11">
          <input type="checkbox" class="h-4 w-4 cursor-pointer focus-visible:outline-none focus-visible:ring-2" :checked="ticked" :aria-label="`Select ${script.title}`" data-test="saved-script-tick" @change="emit('tick', ($event.target as HTMLInputElement).checked)" />
        </label>
        <button
          type="button" class="flex min-h-8 min-w-0 flex-1 items-center gap-2 rounded-[var(--radius-sm)] text-left focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
          :aria-expanded="open" data-test="saved-script-show" @click="open = !open"
        >
          <Icon name="chevron-right" size="sm" :class-name="['flex-none text-faint transition-transform duration-fast', open ? 'rotate-90' : ''].join(' ')" />
          <span :class="['h-2 w-2 flex-none rounded-full', DOT[standing]]" :title="SCRIPT_STANDING_WORDS[standing]" aria-hidden="true" />
          <span :class="['min-w-0 text-[length:var(--text-body)] font-semibold text-primary', open ? 'break-words' : 'truncate']" :title="script.title" data-test="saved-script-title">{{ script.title }}</span>
          <span class="sr-only">, {{ SCRIPT_STANDING_WORDS[standing] }}</span>
          <span v-if="TONE[standing]" :class="['flex-none max-sm:hidden rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[length:var(--text-micro)]', TONE[standing]]" :data-test="standing === 'off' ? 'saved-script-off' : 'saved-script-standing'">{{ SCRIPT_STANDING_WORDS[standing] }}</span>
        </button>
      </span>
      <span class="order-3 flex min-w-0 basis-full flex-wrap items-center gap-x-2 gap-y-1 max-sm:pl-6 sm:contents">
        <!-- On a phone how it stands is said here, so that the name keeps its line. -->
        <span v-if="TONE[standing]" :class="['flex-none rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[length:var(--text-micro)] sm:hidden', TONE[standing]]" aria-hidden="true">{{ SCRIPT_STANDING_WORDS[standing] }}</span>
        <span class="flex min-w-0 items-center sm:order-2">
          <span class="min-w-0 truncate rounded-[var(--radius-sm)] bg-surface-hover px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] text-secondary" :title="scriptReads(script)" data-test="saved-script-reads">{{ scriptReads(script) }}</span>
        </span>
        <span class="flex min-w-0 flex-wrap items-center gap-x-1 text-[length:var(--text-micro)] text-faint sm:order-2">
          <span class="min-w-0 truncate" :title="script.panels?.join(', ')" data-test="saved-script-panels">{{ script.panels?.length ? scriptShownBy(script.panels) : SCRIPT_ON_NO_PANEL }}</span>
          <span class="flex-none" :title="script.saved_at ? formatAbsoluteTime(script.saved_at) : undefined" data-test="saved-script-when">· {{ script.saved_at ? `Built ${formatRelativeTime(script.saved_at)}` : SCRIPTS_NO_DATE }}</span>
        </span>
      </span>
      <span v-if="!selecting" class="order-2 ml-auto flex flex-none items-center gap-1 sm:order-3">
        <BaseButton variant="ghost" size="sm" :class-name="TOUCH" :aria-expanded="asking" :disabled="!!script.gone || !!change" data-test="saved-script-change" @click="askChange">{{ SCRIPT_CHANGE }}</BaseButton>
        <OverflowMenu :label="`More for ${script.title}`" :items="menu" data-test="saved-script-menu" @select="pick" />
      </span>
    </div>

    <form v-if="renaming" class="flex flex-wrap items-center gap-2" data-test="saved-script-rename-form" @submit.prevent="saveRename" @keydown.esc="renaming = false">
      <input ref="titleBox" v-model="title" type="text" maxlength="60" class="form-control min-h-11 min-w-0 flex-1 sm:min-h-9" :aria-label="`New title for ${script.title}`" data-test="saved-script-title-input" />
      <BaseButton type="submit" variant="primary" size="sm" :class-name="TOUCH" :disabled="busy" data-test="saved-script-title-save">Save</BaseButton>
      <BaseButton variant="ghost" size="sm" :class-name="TOUCH" :disabled="busy" @click="renaming = false">Cancel</BaseButton>
    </form>

    <form v-if="asking && !change" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-surface-raised p-3" data-test="saved-script-change-form" @submit.prevent="sendChange">
      <label class="flex flex-col gap-1 text-secondary">{{ SCRIPT_CHANGE_LABEL }}
        <textarea ref="box" v-model="words" rows="2" :maxlength="SCRIPT_CHANGE_MAX" class="rounded-[var(--radius-sm)] border border-strong bg-surface px-2 py-1 text-[length:var(--text-body)] text-primary" data-test="saved-script-change-words" />
      </label>
      <p class="m-0 text-muted">{{ SCRIPT_CHANGE_HINT }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton type="submit" variant="primary" size="sm" :class-name="TOUCH" :disabled="starting || !words.trim()" data-test="saved-script-change-build">{{ starting ? "Starting…" : SCRIPT_CHANGE_BUILD }}</BaseButton>
        <BaseButton variant="ghost" size="sm" :class-name="TOUCH" @click="asking = false">Cancel</BaseButton>
      </div>
    </form>

    <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="saved-script-panel-error">{{ problem }}</p>
    <ScriptDraftCardView v-if="change" :key="change.key" :card="change" @dismiss="emit('close-change')" @replaced="(id) => emit('changed', id, true)" @added="(id) => emit('changed', id, false)" />
    <PanelDraftCard v-if="draft" :card="draft" @dismiss="emit('close-draft')" />

    <div v-if="open" class="flex min-w-0 flex-col gap-2 rounded-[var(--radius-md)] bg-surface-raised p-3" data-test="saved-script-details">
      <p v-if="script.gone" class="m-0 text-state-error" data-test="saved-script-gone">{{ goneWords(script) }}</p>
      <p v-else-if="script.problem" class="m-0 break-words text-state-error" data-test="saved-script-problem">{{ script.problem }}</p>
      <p v-if="script.request !== script.title" class="m-0 break-words text-secondary" data-test="saved-script-request">{{ script.request }}</p>
      <ChoiceValues v-if="script.choices?.length" :choices="script.choices" />
      <ScriptCodeBlock :code="script.code" test-id="saved-script-code" />
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <BaseButton :variant="script.panels?.length ? 'secondary' : 'primary'" size="sm" :class-name="TOUCH" :disabled="drafting || !!script.gone || !!script.off" data-test="saved-script-panel" @click="emit('panel')">{{ drafting ? "Drafting…" : SCRIPT_SHOW_PANEL }}</BaseButton>
        <span class="break-all font-mono text-[length:var(--text-micro)] text-muted">{{ script.tool }}</span>
      </div>
    </div>
  </li>
</template>
