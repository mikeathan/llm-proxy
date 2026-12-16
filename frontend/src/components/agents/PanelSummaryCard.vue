<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import PanelPieces from "../panels/PanelPieces.vue"
import IdleNote from "./IdleNote.vue"
import { argsText } from "../../domain/panels"
import { originsOf, panelHealth } from "../../domain/panelBuilder"
import { PANEL_DETAILS, PANEL_DUPLICATE, PANEL_EDIT, PANEL_HEALTH_WORDS, PANEL_ON_HOME, PANEL_PUT_ON_HOME, PANEL_REMOVE, panelEvery } from "../../constants/panels"
import { toPanelBuilder } from "../../router/routes"
import type { OverflowMenuItem } from "../../types/ui"
import type { PanelDef, PanelHealth, PanelView } from "../../types/panels"

// One saved panel on the Panels page, drawn as Home draws it (PanelPieces) from one reading, with how it stands (reading, ok, an older reading
// kept, failing), what it reads, how often, whether it is on Home, and its actions: Edit opens the builder; Duplicate, Details (its exact calls)
// and Remove are in the menu. `view` is null while its reading is on its way.
const props = defineProps<{ panel: PanelDef; view: PanelView | null; atHome: boolean; busy: boolean }>()
const emit = defineEmits<{ "put-on-home": []; duplicate: []; remove: [] }>()

const health = computed<PanelHealth>(() => panelHealth(props.view))
const TONE: Record<PanelHealth, string> = {
  loading: "bg-surface-hover text-muted",
  ok: "bg-state-success/15 text-state-success",
  kept: "bg-state-running/15 text-state-running",
  failing: "bg-state-error/15 text-state-error",
}
const origins = computed(() => originsOf(props.panel))
const details = ref(false)
const MENU: readonly OverflowMenuItem[] = [
  { id: "duplicate", label: PANEL_DUPLICATE },
  { id: "details", label: PANEL_DETAILS },
  { id: "remove", label: PANEL_REMOVE, danger: true, separated: true },
]
function select(id: string) {
  if (id === "duplicate") emit("duplicate")
  else if (id === "remove") emit("remove")
  else details.value = !details.value
}
</script>

<template>
  <article class="flex min-w-0 flex-col gap-3 rounded-[var(--radius-md)] bg-surface-raised p-4" :data-health="health" data-test="panel-card" :aria-label="panel.title">
    <header class="flex flex-wrap items-center gap-2">
      <h3 class="m-0 min-w-0 flex-1 truncate text-[length:var(--text-body)] font-semibold text-primary">{{ panel.title }}</h3>
      <span :class="['rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[length:var(--text-micro)]', TONE[health]]" data-test="panel-health">{{ PANEL_HEALTH_WORDS[health] }}</span>
      <span v-if="atHome" class="rounded-[var(--radius-sm)] bg-surface-hover px-1.5 py-0.5 text-[length:var(--text-micro)] text-secondary" data-test="panel-on-home">{{ PANEL_ON_HOME }}</span>
    </header>
    <div class="min-h-12" :aria-busy="!view">
      <PanelPieces v-if="view" :pieces="view.pieces" />
    </div>
    <ul v-if="details" class="m-0 flex list-none flex-col gap-0.5 p-0" data-test="panel-details">
      <li v-for="(x, i) in panel.pieces" :key="i" class="break-all font-mono text-[length:var(--text-micro)] text-secondary">{{ x.title }}: {{ x.tool }}<template v-if="argsText(x.args)"> {{ argsText(x.args) }}</template><template v-if="x.path"> → {{ x.path }}</template></li>
    </ul>
    <IdleNote kind="panel" :name="panel.id" />
    <footer class="flex flex-wrap items-center gap-2 border-t border-hairline pt-2">
      <span v-for="o in origins" :key="o.label" class="rounded-[var(--radius-sm)] bg-surface-hover px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] text-secondary" data-test="panel-origin">{{ o.label }}</span>
      <span class="text-[length:var(--text-micro)] text-faint">{{ panelEvery(panel.every ?? 60, panel.manual) }}</span>
      <span class="flex-1" />
      <BaseButton v-if="!atHome" variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="busy" data-test="panel-put-on-home" @click="emit('put-on-home')">{{ PANEL_PUT_ON_HOME }}</BaseButton>
      <RouterLink :to="toPanelBuilder(panel.id)" class="inline-flex min-h-8 items-center rounded-[var(--radius-sm)] px-2 text-[length:var(--text-small)] text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" data-test="panel-edit">{{ PANEL_EDIT }}</RouterLink>
      <OverflowMenu :label="`More for ${panel.title}`" :items="MENU" data-test="panel-menu" @select="select" />
    </footer>
  </article>
</template>
