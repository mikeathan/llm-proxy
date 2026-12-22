<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import { PANEL_DETAILS, PANEL_DUPLICATE, PANEL_EDIT, PANEL_PUT_ON_HOME, PANEL_REFRESH_NOW_MENU, PANEL_REMOVE, PANEL_RENAME } from "../../constants/panels"
import { WIDGET_CHANGE, WIDGET_CODE_HIDE, WIDGET_CODE_SHOW } from "../../constants/widgets"
import { toPanelBuilder } from "../../router/routes"
import type { PanelMenuAction } from "../../types/panels"
import type { OverflowMenuItem } from "../../types/ui"

// The actions of one saved panel on the Panels page, the same in its row and its card: Put on Home (when it is not there), Edit (the builder),
// and a menu of Refresh now (a fresh read), Rename, Duplicate, Details, a widget's code and Remove. A row (`homeInMenu`) keeps Put on Home in the menu too, so a list of many panels does not
// repeat the same button on every line. A widget is not edited in the builder, and one with no readings has no calls to list or reading to refresh: Change asks the assistant for a new version.
const props = defineProps<{ panelId: string; title: string; atHome: boolean; busy: boolean; homeInMenu?: boolean; widget?: boolean; reads?: boolean; codeShown?: boolean }>()
const emit = defineEmits<{ "put-on-home": []; change: []; select: [id: PanelMenuAction] }>()

const menu = computed<OverflowMenuItem[]>(() => [
  ...(props.homeInMenu && !props.atHome ? [{ id: "home", label: PANEL_PUT_ON_HOME, disabled: props.busy, dataTest: "panel-put-on-home" }] : []),
  ...(props.widget && !props.reads ? [] : [{ id: "refresh", label: PANEL_REFRESH_NOW_MENU, disabled: props.busy, dataTest: "panel-refresh-now" }]),
  { id: "rename", label: PANEL_RENAME, disabled: props.busy, dataTest: "panel-rename" },
  { id: "duplicate", label: PANEL_DUPLICATE },
  ...(props.widget && !props.reads ? [] : [{ id: "details", label: PANEL_DETAILS }]),
  ...(props.widget ? [{ id: "code", label: props.codeShown ? WIDGET_CODE_HIDE : WIDGET_CODE_SHOW, dataTest: "panel-widget-code" }] : []),
  { id: "remove", label: PANEL_REMOVE, danger: true, separated: true },
])
const ITEM_IDS: readonly PanelMenuAction[] = ["refresh", "rename", "duplicate", "details", "code", "remove"]
function select(id: string) {
  if (id === "home") return emit("put-on-home")
  const known = ITEM_IDS.find((x) => x === id)
  if (known) emit("select", known)
}
</script>

<template>
  <BaseButton v-if="!atHome && !homeInMenu" variant="ghost" size="sm" class-name="max-sm:!h-11" :disabled="busy" data-test="panel-put-on-home" @click="emit('put-on-home')">{{ PANEL_PUT_ON_HOME }}</BaseButton>
  <BaseButton v-if="widget" variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="panel-change-widget" @click="emit('change')">{{ WIDGET_CHANGE }}</BaseButton>
  <RouterLink v-else :to="toPanelBuilder(panelId)" class="inline-flex min-h-8 items-center rounded-[var(--radius-sm)] px-2 text-[length:var(--text-small)] text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11" data-test="panel-edit">{{ PANEL_EDIT }}</RouterLink>
  <OverflowMenu :label="`More for ${title}`" :items="menu" data-test="panel-menu" @select="select" />
</template>
