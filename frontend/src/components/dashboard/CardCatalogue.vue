<script setup lang="ts">
import { computed, ref } from "vue"
import PopoverPanel from "../common/layout/PopoverPanel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import { ADD_CARD_LABEL, ALL_CARDS_ADDED, SOURCE_LABELS, SOURCE_ORDER } from "../../constants/dashboard"
import { CATALOGUE_NEW_PANEL, CATALOGUE_NONE_MATCH, CATALOGUE_SEARCH } from "../../constants/panels"
import { WIDGET_BUILD, WIDGET_BUILD_PROMPT } from "../../constants/widgets"
import { useAskPanel } from "../../composables/ui/useAskPanel"
import { toPanelBuilder } from "../../router/routes"
import type { DashboardCardDef, DashboardSource } from "../../types/dashboard"

// Every card the screen can draw, grouped by where it comes from. A card already on the open board says so. Adding puts the card at the
// end of the board at its own default size. A search finds one by its name. Its last lines are for a card of the owner's own: the panel builder
// (ADR-0147), and the assistant with the sentence for a widget begun.
const props = defineProps<{ defs: readonly DashboardCardDef[]; onBoard: ReadonlySet<string> }>()
const emit = defineEmits<{ (e: "add", def: DashboardCardDef): void; (e: "close"): void }>()

const query = ref("")
const found = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q ? props.defs.filter((d) => d.title.toLowerCase().includes(q)) : props.defs
})
const { ask } = useAskPanel()
function buildWidget() {
  emit("close")
  ask(WIDGET_BUILD_PROMPT)
}
const groups = computed(() =>
  SOURCE_ORDER.map((source: DashboardSource) => ({ source, defs: found.value.filter((d) => d.source === source) })).filter((g) => g.defs.length),
)
const allOnBoard = computed(() => props.defs.every((d) => props.onBoard.has(d.id)))
</script>

<template>
  <PopoverPanel id="card-catalogue" :title="ADD_CARD_LABEL" width="sm:w-[380px]" @close="emit('close')">
    <div class="border-b border-hairline p-3"><SearchInput v-model="query" :label="CATALOGUE_SEARCH" touch class="w-full" data-test="catalogue-search" /></div>
    <div class="flex max-h-[50vh] flex-col gap-3 overflow-y-auto p-3">
      <p v-if="allOnBoard" class="m-0 text-muted" data-test="catalogue-all">{{ ALL_CARDS_ADDED }}</p>
      <p v-if="!groups.length" class="m-0 text-muted" data-test="catalogue-none-match">{{ CATALOGUE_NONE_MATCH }}</p>
      <section v-for="g in groups" :key="g.source" :aria-label="SOURCE_LABELS[g.source]" class="flex flex-col gap-1">
        <MicroLabel>{{ SOURCE_LABELS[g.source] }}</MicroLabel>
        <ul class="m-0 flex list-none flex-col p-0">
          <li v-for="d in g.defs" :key="d.id" class="flex items-center justify-between gap-2 py-1" :data-test="`catalogue-${d.id}`">
            <span class="min-w-0 flex-1 text-primary">{{ d.title }}</span>
            <span v-if="onBoard.has(d.id)" class="text-[length:var(--text-small)] text-muted">On this board</span>
            <BaseButton v-else variant="secondary" size="sm" class-name="max-sm:!h-11" @click="emit('add', d)">Add</BaseButton>
          </li>
        </ul>
      </section>
    </div>
    <div class="flex flex-wrap items-center gap-x-4 border-t border-hairline px-3 py-1 text-[length:var(--text-small)] text-accent-info-text">
      <RouterLink :to="toPanelBuilder()" class="inline-flex min-h-8 items-center underline max-sm:min-h-11" data-test="catalogue-new-panel" @click="emit('close')">{{ CATALOGUE_NEW_PANEL }} →</RouterLink>
      <button type="button" class="inline-flex min-h-8 items-center underline max-sm:min-h-11" data-test="catalogue-build-widget" @click="buildWidget">{{ WIDGET_BUILD }} →</button>
    </div>
  </PopoverPanel>
</template>
