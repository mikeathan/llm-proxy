<script setup lang="ts">
import { computed, onMounted, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import PanelBuilder from "./PanelBuilder.vue"
import PanelSummaryCard from "./PanelSummaryCard.vue"
import RemovedItems from "./RemovedItems.vue"
import { useAgentsRefresh } from "../../composables/agents/useAgentsRefresh"
import { usePanelsPage } from "../../composables/agents/usePanelsPage"
import {
  PANELS_ADD, PANELS_EMPTY, PANELS_INTRO, PANELS_NEW, PANELS_OFF_BODY, PANELS_OFF_TITLE, PANELS_OPEN_IN_BUILDER, PANELS_READY, PANELS_TITLE, PANELS_UNPICKED_HINT, PANELS_YOURS,
  panelsUnpicked,
} from "../../constants/panels"
import { toAgents, toPanelBuilder } from "../../router/routes"

// Agents · Tools · Panels (ADR-0147): the page that makes panels. New panel opens the builder; Ready to add holds what every source offers
// (a ready panel to add as it is, or a read with nothing picked yet, which opens in the builder); Your panels are drawn as Home draws them,
// each saying how it stands. The builder is this same part with `?panel=` in the address (an id, or `new`), so a link and Back work.
const route = useRoute()
const router = useRouter()
const query = (key: string) => (typeof route.query[key] === "string" ? (route.query[key] as string) : "")
const building = computed(() => query("panel"))

const page = usePanelsPage()
onMounted(() => { if (!building.value) void page.load() })
// Leaving the builder, or a change made elsewhere on the page (an undo), reads the list again.
watch(building, (now) => { if (!now) void page.load() })
const refresh = useAgentsRefresh()
watch(refresh.tick, () => { if (!building.value) void page.load() })
</script>

<template>
  <PanelBuilder v-if="building" :key="building" :panel-id="building" :source="query('source') || undefined" :read="query('read') || undefined" />
  <section v-else class="flex flex-col gap-4" data-test="agent-panels" aria-labelledby="panels-heading">
    <header class="flex flex-wrap items-start gap-3">
      <div class="flex min-w-0 flex-1 flex-col gap-1">
        <h2 id="panels-heading" class="m-0 text-[length:var(--text-title)] font-semibold text-primary">{{ PANELS_TITLE }}</h2>
        <p class="m-0 max-w-[68ch] text-muted">{{ PANELS_INTRO }}</p>
      </div>
      <BaseButton variant="primary" size="sm" icon="plus" class-name="max-sm:!h-11" data-test="panels-new" @click="router.push(toPanelBuilder())">{{ PANELS_NEW }}</BaseButton>
    </header>
    <Callout v-if="page.answer.value && !page.answer.value.enabled" tone="warning" :title="PANELS_OFF_TITLE" data-test="panels-off">
      {{ PANELS_OFF_BODY }}
      <template #actions><RouterLink :to="toAgents('modules')" class="text-[length:var(--text-small)] text-accent-info-text underline">Open Modules</RouterLink></template>
    </Callout>
    <LoadingState v-if="page.loading.value" label="Reading the panels" :rows="2" />
    <ErrorState v-else-if="page.error.value" title="The panels could not be read" :cause="page.error.value" next="Reload the page." />
    <template v-else>
      <section v-if="page.offers.value.length" class="flex flex-col gap-2" aria-labelledby="panels-ready" data-test="panels-ready">
        <h3 id="panels-ready" class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ PANELS_READY }}</h3>
        <ul class="m-0 grid list-none gap-2 p-0 sm:grid-cols-2 xl:grid-cols-3">
          <li v-for="o in page.offers.value" :key="o.key" class="flex flex-col gap-2 rounded-[var(--radius-md)] border border-dashed border-hairline p-3" :data-kind="o.kind" data-test="panels-offer">
            <template v-if="o.kind === 'ready'">
              <span class="font-medium text-primary">{{ o.template.title }}</span>
              <span class="font-mono text-[length:var(--text-micro)] text-faint">{{ o.source }}</span>
              <div class="flex flex-wrap gap-2">
                <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" :loading="page.offerBusy.value === o.template.id" :disabled="!!page.offerBusy.value" data-test="panels-offer-add" @click="page.addOffer(o.template)">{{ PANELS_ADD }}</BaseButton>
              </div>
            </template>
            <template v-else>
              <span class="font-mono text-primary">{{ panelsUnpicked(o.source, o.read) }}</span>
              <span class="text-[length:var(--text-micro)] text-faint">{{ PANELS_UNPICKED_HINT }}</span>
              <RouterLink :to="toPanelBuilder('new', { source: o.source, read: o.read })" class="self-start text-[length:var(--text-small)] text-accent-info-text underline" data-test="panels-offer-open">{{ PANELS_OPEN_IN_BUILDER }} →</RouterLink>
            </template>
          </li>
        </ul>
      </section>

      <section class="flex flex-col gap-2" aria-labelledby="panels-yours">
        <h3 id="panels-yours" class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ PANELS_YOURS }}</h3>
        <p v-if="!page.panels.value.length" class="m-0 text-muted" data-test="panels-empty">{{ PANELS_EMPTY }}</p>
        <div v-else class="grid gap-3 md:grid-cols-2 2xl:grid-cols-3">
          <PanelSummaryCard
            v-for="p in page.panels.value" :key="p.id" :panel="p" :view="page.views.value[p.id] ?? null" :at-home="page.isOnHome(p)" :busy="page.busy.value === p.id"
            @put-on-home="page.putOnHome(p)" @duplicate="page.duplicate(p)" @remove="page.remove(p)"
          />
        </div>
        <RemovedItems kind="panel" label="panels" class="mt-1" />
      </section>
    </template>
  </section>
</template>
