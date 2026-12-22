<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue"
import Icon from "../icons/Icon.vue"
import PanelPieces from "../panels/PanelPieces.vue"
import WidgetBody from "../panels/WidgetBody.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import ScriptCodeBlock from "./ScriptCodeBlock.vue"
import IdleNote from "./IdleNote.vue"
import ScriptCodeToggle from "./ScriptCodeToggle.vue"
import PanelSummaryActions from "./PanelSummaryActions.vue"
import ChoiceValues from "../panels/ChoiceValues.vue"
import { argsText } from "../../domain/panels"
import { originsOf, panelHealth } from "../../domain/panelBuilder"
import { PANEL_HEALTH_WORDS, PANEL_ON_HOME, PANEL_PREVIEW, panelEvery, panelUpdated } from "../../constants/panels"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { WIDGET_HIDE, WIDGET_NOTE, WIDGET_NOTE_READS, WIDGET_TRY, WIDGET_UNREADABLE, widgetChangePrompt } from "../../constants/widgets"
import { readingsFor } from "../../domain/widgets"
import { WidgetsService } from "../../services/agents/widgetsService"
import { errorMessage } from "../../utils/errors"
import { useAskPanel } from "../../composables/ui/useAskPanel"
import type { PanelMenuAction, PanelDef, PanelHealth, PanelView } from "../../types/panels"

// One saved panel on the Panels page, drawn as Home draws it (PanelPieces) from one reading, with how it stands (reading, ok, an older reading
// kept, failing), what it reads, how often, whether it is on Home, and its actions: Edit opens the builder; Duplicate, Details (its exact calls)
// Rename (done in place), a widget's code and Remove are in the menu. `view` is null while its reading is on its way.
// `compact` draws it as one row of a list instead (plan panels-page-tidy, T3), quiet so many panels read at a glance: a dot for how it stands
// (words only when it needs a look), the title, which opens its reading under the row, what it reads, how often, Edit and the menu (Put on
// Home is in the menu). On a phone what it reads and how often wrap under the title and actions. From `sm` up the row is a grid with fixed
// column shares (title | what it reads | how often | actions), so every row of the list starts each column at the same place; a flex row
// sized by content let each row's middle text start somewhere else.
const props = defineProps<{ panel: PanelDef; view: PanelView | null; atHome: boolean; busy: boolean; compact?: boolean; rename: (title: string) => Promise<boolean> }>()
const emit = defineEmits<{ "put-on-home": []; refresh: []; duplicate: []; remove: [] }>()

const health = computed<PanelHealth>(() => panelHealth(props.view))
const TONE: Record<PanelHealth, string> = {
  loading: "bg-surface-hover text-muted",
  ok: "bg-state-success/15 text-state-success",
  kept: "bg-state-running/15 text-state-running",
  failing: "bg-state-error/15 text-state-error",
}
const BADGE = "rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[length:var(--text-micro)]"
const CHIP = "rounded-[var(--radius-sm)] bg-surface-hover px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] text-secondary"
const DOT: Record<PanelHealth, string> = { loading: "bg-surface-active", ok: "bg-state-success", kept: "bg-state-running", failing: "bg-state-error" }
const needsLook = computed(() => health.value === "kept" || health.value === "failing")
const origins = computed(() => originsOf(props.panel))
const details = ref(false)
// A widget (ADR-0159) runs here only while the owner has it open, never with the page: this is where one that misbehaves on Home is removed.
const previewing = ref(false)
// One that is given readings (ADR-0160) is read, refreshed and listed as any panel is; only what draws them differs.
const reads = computed(() => !props.panel.widget || props.panel.pieces.length > 0)
const given = computed(() => (props.panel.pieces.length ? readingsFor(props.panel.pieces, props.view?.pieces ?? []) : undefined))
const { ask } = useAskPanel()
const change = () => ask(widgetChangePrompt(props.panel.title, props.panel.id))
// When the reading was made, as "updated 5 minutes ago" (the exact time in its tooltip); nothing while it is on its way.
const fetchedAt = computed(() => (reads.value ? props.view?.fetched_at ?? "" : ""))
const renaming = ref(false)
const title = ref("")
const titleBox = ref<HTMLInputElement | null>(null)
async function startRename() {
  title.value = props.panel.title
  renaming.value = true
  await nextTick()
  titleBox.value?.focus()
}
async function saveRename() {
  const next = title.value.trim()
  if (!next || next === props.panel.title || (await props.rename(next))) renaming.value = false
}
// The widget's code as text, read when it is asked for; a change of the widget gives it another id, so the code is asked for again then.
const code = ref("")
const codeProblem = ref("")
async function toggleCode() {
  if (code.value || codeProblem.value) {
    code.value = codeProblem.value = ""
    return
  }
  try {
    code.value = (await WidgetsService.code(props.panel.widget ?? "")).code
  } catch (e) {
    codeProblem.value = errorMessage(e, WIDGET_UNREADABLE)
  }
}
watch(() => props.panel.widget, () => { code.value = codeProblem.value = "" })
function select(id: PanelMenuAction) {
  if (id === "refresh") emit("refresh")
  else if (id === "rename") void startRename()
  else if (id === "duplicate") emit("duplicate")
  else if (id === "code") void toggleCode()
  else if (id === "remove") emit("remove")
  else details.value = !details.value
}
</script>

<template>
  <article v-if="compact" class="flex min-w-0 flex-col gap-2 px-3 py-2" :data-health="health" data-test="panel-row" :aria-label="panel.title">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 sm:grid sm:grid-cols-[minmax(0,5fr)_minmax(0,4fr)_minmax(0,4fr)_auto]">
      <button
        type="button" class="order-1 flex min-h-8 min-w-0 flex-1 items-center gap-2 rounded-[var(--radius-sm)] text-left focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
        :aria-expanded="previewing" data-test="panel-preview-toggle" @click="previewing = !previewing"
      >
        <Icon name="chevron-right" size="sm" :class-name="['flex-none text-faint transition-transform duration-fast', previewing ? 'rotate-90' : ''].join(' ')" />
        <span :class="['h-2 w-2 flex-none rounded-full', DOT[health]]" :title="PANEL_HEALTH_WORDS[health]" aria-hidden="true" />
        <span class="min-w-0 truncate text-[length:var(--text-body)] font-semibold text-primary">{{ panel.title }}</span>
        <span class="sr-only">{{ PANEL_PREVIEW }}, {{ PANEL_HEALTH_WORDS[health] }}</span>
        <span v-if="needsLook" :class="[BADGE, TONE[health], 'flex-none max-sm:hidden']" data-test="panel-health">{{ PANEL_HEALTH_WORDS[health] }}</span>
      </button>
      <span class="order-3 flex min-w-0 basis-full flex-wrap items-center gap-x-2 gap-y-1 max-sm:pl-6 sm:contents">
        <!-- On a phone how it stands is said here, so that the title keeps its line. -->
        <span v-if="needsLook" :class="[BADGE, TONE[health], 'flex-none sm:hidden']" aria-hidden="true">{{ PANEL_HEALTH_WORDS[health] }}</span>
        <span class="flex min-w-0 flex-wrap items-center gap-1 sm:order-2">
          <span v-for="o in origins" :key="o.label" :class="[CHIP, 'max-w-full truncate']" :title="o.label" data-test="panel-origin">{{ o.label }}</span>
        </span>
        <span class="flex min-w-0 flex-wrap items-center gap-1 sm:order-2">
          <span v-if="reads" class="text-[length:var(--text-micro)] text-faint" data-test="panel-every">{{ panelEvery(panel.every ?? 60, panel.manual) }}</span>
          <span v-if="fetchedAt" class="text-[length:var(--text-micro)] text-faint" :title="formatAbsoluteTime(fetchedAt)" data-test="panel-updated">· {{ panelUpdated(formatRelativeTime(fetchedAt)) }}</span>
          <span v-if="atHome" :class="[BADGE, 'ml-1 bg-surface-hover text-secondary']" data-test="panel-on-home">{{ PANEL_ON_HOME }}</span>
        </span>
      </span>
      <span class="order-2 ml-auto flex flex-none items-center gap-1 sm:order-3">
        <PanelSummaryActions :panel-id="panel.id" :title="panel.title" :at-home="atHome" :busy="busy" home-in-menu :widget="!!panel.widget" :reads="reads" :code-shown="!!code || !!codeProblem" @change="change" @put-on-home="emit('put-on-home')" @select="select" />
      </span>
    </div>
    <form v-if="renaming" class="flex flex-wrap items-center gap-2" data-test="panel-rename-form" @submit.prevent="saveRename" @keydown.esc="renaming = false">
      <input ref="titleBox" v-model="title" type="text" maxlength="60" class="form-control min-h-11 min-w-0 flex-1 sm:min-h-9" :aria-label="`New title for ${panel.title}`" data-test="panel-title-input" />
      <BaseButton type="submit" variant="primary" size="sm" class-name="max-sm:!h-11" :disabled="busy" data-test="panel-title-save">Save</BaseButton>
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="busy" @click="renaming = false">Cancel</BaseButton>
    </form>
    <p v-if="codeProblem" class="m-0 text-state-error" role="alert">{{ codeProblem }}</p>
    <ScriptCodeBlock v-else-if="code" :code="code" test-id="panel-widget-code-text" />
    <div v-if="previewing" class="min-h-12 rounded-[var(--radius-md)] bg-surface-raised p-3" :aria-busy="!view && reads" data-test="panel-row-preview">
      <WidgetBody v-if="panel.widget" :widget="panel.widget" :title="panel.title" :readings="given" :panel="panel" :keep-as="given ? undefined : panel.id" />
      <PanelPieces v-else-if="view" :pieces="view.pieces" :heading="panel.title" />
    </div>
    <ScriptCodeToggle v-if="previewing && reads" :match="(s) => panel.pieces.some((x) => x.tool === s.tool)" class="px-3" />
    <ul v-if="details" class="m-0 flex list-none flex-col gap-0.5 p-0" data-test="panel-details">
      <li v-for="(x, i) in panel.pieces" :key="i" class="break-all font-mono text-[length:var(--text-micro)] text-secondary">{{ x.title }}: {{ x.tool }}<template v-if="argsText(x.args)"> {{ argsText(x.args) }}</template><template v-if="x.path"> → {{ x.path }}</template></li>
    </ul>
    <ChoiceValues v-if="details && panel.choices?.length" :choices="panel.choices" />
    <IdleNote kind="panel" :name="panel.id" />
  </article>
  <article v-else class="flex min-w-0 flex-col gap-3 rounded-[var(--radius-md)] bg-surface-raised p-4" :data-health="health" data-test="panel-card" :aria-label="panel.title">
    <header class="flex flex-wrap items-center gap-2">
      <h3 class="m-0 min-w-0 flex-1 truncate text-[length:var(--text-body)] font-semibold text-primary">{{ panel.title }}</h3>
      <span :class="[BADGE, TONE[health]]" data-test="panel-health">{{ PANEL_HEALTH_WORDS[health] }}</span>
      <span v-if="atHome" :class="[BADGE, 'bg-surface-hover text-secondary']" data-test="panel-on-home">{{ PANEL_ON_HOME }}</span>
    </header>
    <form v-if="renaming" class="flex flex-wrap items-center gap-2" data-test="panel-rename-form" @submit.prevent="saveRename" @keydown.esc="renaming = false">
      <input ref="titleBox" v-model="title" type="text" maxlength="60" class="form-control min-h-11 min-w-0 flex-1 sm:min-h-9" :aria-label="`New title for ${panel.title}`" data-test="panel-title-input" />
      <BaseButton type="submit" variant="primary" size="sm" class-name="max-sm:!h-11" :disabled="busy" data-test="panel-title-save">Save</BaseButton>
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="busy" @click="renaming = false">Cancel</BaseButton>
    </form>
    <p v-if="codeProblem" class="m-0 text-state-error" role="alert">{{ codeProblem }}</p>
    <ScriptCodeBlock v-else-if="code" :code="code" test-id="panel-widget-code-text" />
    <div v-if="panel.widget" class="flex min-h-12 flex-col items-start gap-2">
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ reads ? WIDGET_NOTE_READS : WIDGET_NOTE }}</p>
      <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" :aria-expanded="previewing" data-test="panel-try-widget" @click="previewing = !previewing">{{ previewing ? WIDGET_HIDE : WIDGET_TRY }}</BaseButton>
      <WidgetBody v-if="previewing" class="w-full" :widget="panel.widget" :title="panel.title" :readings="given" :panel="panel" :keep-as="given ? undefined : panel.id" />
    </div>
    <div v-else class="min-h-12" :aria-busy="!view">
      <PanelPieces v-if="view" :pieces="view.pieces" :heading="panel.title" />
    </div>
    <ScriptCodeToggle v-if="reads" :match="(s) => panel.pieces.some((x) => x.tool === s.tool)" />
    <ul v-if="details" class="m-0 flex list-none flex-col gap-0.5 p-0" data-test="panel-details">
      <li v-for="(x, i) in panel.pieces" :key="i" class="break-all font-mono text-[length:var(--text-micro)] text-secondary">{{ x.title }}: {{ x.tool }}<template v-if="argsText(x.args)"> {{ argsText(x.args) }}</template><template v-if="x.path"> → {{ x.path }}</template></li>
    </ul>
    <ChoiceValues v-if="details && panel.choices?.length" :choices="panel.choices" />
    <IdleNote kind="panel" :name="panel.id" />
    <footer class="flex flex-wrap items-center gap-2 border-t border-hairline pt-2">
      <span v-for="o in origins" :key="o.label" :class="CHIP" data-test="panel-origin">{{ o.label }}</span>
      <span v-if="reads" class="text-[length:var(--text-micro)] text-faint">{{ panelEvery(panel.every ?? 60, panel.manual) }}</span>
      <span v-if="fetchedAt" class="text-[length:var(--text-micro)] text-faint" :title="formatAbsoluteTime(fetchedAt)" data-test="panel-updated">· {{ panelUpdated(formatRelativeTime(fetchedAt)) }}</span>
      <span class="flex-1" />
      <PanelSummaryActions :panel-id="panel.id" :title="panel.title" :at-home="atHome" :busy="busy" :widget="!!panel.widget" :reads="reads" :code-shown="!!code || !!codeProblem" @change="change" @put-on-home="emit('put-on-home')" @select="select" />
    </footer>
  </article>
</template>
