<script setup lang="ts">
import { computed, onMounted, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import PanelBuilder from "./PanelBuilder.vue"
import PanelSourceList from "./PanelSourceList.vue"
import PanelSummaryCard from "./PanelSummaryCard.vue"
import WidgetDraftList from "./WidgetDraftList.vue"
import RemovedItems from "./RemovedItems.vue"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { usePanelsPage } from "../../composables/agents/usePanelsPage"
import {
  PANELS_ALL, PANELS_EMPTY, PANELS_FILTER, PANELS_LAYOUT, PANELS_LAYOUTS, PANELS_NEW, PANELS_NONE_MATCH, PANELS_OFF_BODY, PANELS_OFF_TITLE, PANELS_SEARCH,
  PANELS_START, PANELS_TITLE, PANELS_YOURS, SOURCE_CATEGORIES, panelsCount,
} from "../../constants/panels"
import { useAskPanel } from "../../composables/ui/useAskPanel"
import { WIDGET_BUILD, WIDGET_BUILD_PROMPT, WIDGETS_CHIP_LABEL } from "../../constants/widgets"
import { toAgents, toPanelBuilder } from "../../router/routes"
import type { ChoiceOption } from "../../types/ui"

// Agents · Tools · Panels (ADR-0147; plan panels-page-tidy): the page that makes panels. New panel opens the builder. Chips by category and a
// search narrow both lists. Your panels come first, as a list of rows (or as cards, as Home draws them), each saying how it stands; below,
// folded once there is a panel, one row per source to start a panel from, with its ready panels to add. The builder is this same part with
// `?panel=` in the address (an id, or `new`), so a link and Back work.
const route = useRoute()
const router = useRouter()
const query = (key: string) => (typeof route.query[key] === "string" ? (route.query[key] as string) : "")
const building = computed(() => query("panel"))

const page = usePanelsPage()
onMounted(() => { if (!building.value) void page.load() })
// Leaving the builder, or a change made elsewhere on the page (an undo), reads the list again.
watch(building, (now) => { if (!now) void page.load() })
const refresh = useAgentsRefresh()
watch(refresh.tick, () => { if (!building.value && page.changedElsewhere()) void page.load() })

const chipOptions = computed<ChoiceOption[]>(() => [
  { value: "all", label: PANELS_ALL },
  ...(page.hasWidgets.value ? [{ value: "widgets", label: WIDGETS_CHIP_LABEL }] : []),
  ...SOURCE_CATEGORIES.filter((c) => page.chips.value.includes(c.id)).map((c) => ({ value: c.id, label: c.label })),
])
const layoutOptions: ChoiceOption[] = [...PANELS_LAYOUTS]
function setFilter(value: string) {
  page.filter.value = value === "all" || value === "widgets" ? value : page.chips.value.find((c) => c === value) ?? "all"
}
const setLayout = (value: string) => { page.layout.value = value === "cards" ? "cards" : "list" }
const { ask } = useAskPanel()
const buildWidget = () => ask(WIDGET_BUILD_PROMPT)
const anything = computed(() => page.panels.value.length + page.rows.value.length > 0)
</script>

<template>
  <PanelBuilder v-if="building" :key="building" :panel-id="building" :source="query('source') || undefined" :read="query('read') || undefined" />
  <section v-else class="flex flex-col gap-4" data-test="agent-panels" aria-labelledby="panels-heading">
    <!-- The sub-tab already says Panels: the heading is for screen readers, and the row holds what makes one: New panel, and a widget, which the assistant builds. -->
    <header class="flex flex-wrap items-start justify-end gap-3">
      <h2 id="panels-heading" class="sr-only">{{ PANELS_TITLE }}</h2>
      <BaseButton variant="secondary" size="sm" icon="plus" class-name="max-sm:!h-11" data-test="panels-build-widget" @click="buildWidget">{{ WIDGET_BUILD }}</BaseButton>
      <BaseButton variant="primary" size="sm" icon="plus" class-name="max-sm:!h-11" data-test="panels-new" @click="router.push(toPanelBuilder())">{{ PANELS_NEW }}</BaseButton>
    </header>
    <Callout v-if="page.answer.value && !page.answer.value.enabled" tone="warning" :title="PANELS_OFF_TITLE" data-test="panels-off">
      {{ PANELS_OFF_BODY }}
      <template #actions><RouterLink :to="toAgents('modules')" class="text-[length:var(--text-small)] text-accent-info-text underline">Open Modules</RouterLink></template>
    </Callout>
    <LoadingState v-if="page.loading.value" label="Reading the panels" :rows="2" />
    <ErrorState v-else-if="page.error.value" title="The panels could not be read" :cause="page.error.value" next="Reload the page." />
    <template v-else>
      <div v-if="anything" class="flex flex-wrap items-center gap-x-3 gap-y-2" data-test="panels-toolbar">
        <!-- The chips scroll sideways on a narrow screen rather than break a category's name over two lines. -->
        <div v-if="chipOptions.length > 2" class="-mx-1 min-w-0 max-w-full overflow-x-auto px-1 sm:flex-1">
          <SegmentedControl :model-value="page.active.value" :options="chipOptions" :label="PANELS_FILTER" variant="quiet" touch class="w-max whitespace-nowrap" data-test="panels-chips" @update:model-value="setFilter" />
        </div>
        <SearchInput v-model="page.query.value" :label="PANELS_SEARCH" touch class="w-full sm:ml-auto sm:w-64" data-test="panels-search" />
      </div>

      <WidgetDraftList />

      <section class="flex flex-col gap-2" aria-labelledby="panels-yours">
        <div class="flex min-h-8 items-center gap-3">
          <h3 id="panels-yours" class="m-0 flex-1 text-[length:var(--text-small)] font-medium text-secondary">{{ panelsCount(PANELS_YOURS, page.shownPanels.value.length) }}</h3>
          <SegmentedControl v-if="page.panels.value.length" :model-value="page.layout.value" :options="layoutOptions" :label="PANELS_LAYOUT" variant="compact" data-test="panels-layout" @update:model-value="setLayout" />
        </div>
        <p v-if="!page.panels.value.length" class="m-0 text-muted" data-test="panels-empty">{{ PANELS_EMPTY }}</p>
        <p v-else-if="!page.shownPanels.value.length" class="m-0 text-muted" data-test="panels-none-match">{{ PANELS_NONE_MATCH }}</p>
        <div v-else-if="page.layout.value === 'list'" class="flex flex-col divide-y divide-hairline rounded-[var(--radius-md)] border border-hairline" data-test="panels-list">
          <PanelSummaryCard
            v-for="p in page.shownPanels.value" :key="p.id" compact :panel="p" :view="page.views.value[p.id] ?? null" :at-home="page.isOnHome(p)" :busy="page.busy.value === p.id" :rename="(title) => page.rename(p, title)"
            @put-on-home="page.putOnHome(p)" @refresh="page.refreshNow(p)" @duplicate="page.duplicate(p)" @remove="page.remove(p)"
          />
        </div>
        <div v-else class="grid gap-3 md:grid-cols-2 2xl:grid-cols-3" data-test="panels-cards">
          <PanelSummaryCard
            v-for="p in page.shownPanels.value" :key="p.id" :panel="p" :view="page.views.value[p.id] ?? null" :at-home="page.isOnHome(p)" :busy="page.busy.value === p.id" :rename="(title) => page.rename(p, title)"
            @put-on-home="page.putOnHome(p)" @refresh="page.refreshNow(p)" @duplicate="page.duplicate(p)" @remove="page.remove(p)"
          />
        </div>
        <RemovedItems kind="panel" label="panels" class="mt-1" />
      </section>

      <details v-if="page.rows.value.length" class="group" :open="!page.panels.value.length || !!page.query.value.trim()" data-test="panels-sources">
        <summary class="flex min-h-8 cursor-pointer list-none items-center gap-2 rounded-[var(--radius-sm)] text-[length:var(--text-small)] font-medium text-secondary hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 [&::-webkit-details-marker]:hidden">
          <Icon name="chevron-right" size="sm" class-name="flex-none text-faint transition-transform duration-fast group-open:rotate-90" data-test="panels-sources-chevron" />
          {{ panelsCount(PANELS_START, page.shownRows.value.length) }}
        </summary>
        <PanelSourceList v-if="page.shownRows.value.length" class="mt-2" :rows="page.shownRows.value" :busy="page.offerBusy.value" @add="page.addOffer" />
        <p v-else class="m-0 mt-2 text-muted">{{ PANELS_NONE_MATCH }}</p>
      </details>
    </template>
  </section>
</template>
