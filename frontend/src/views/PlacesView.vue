<script setup lang="ts">
import { computed } from "vue"
import { useRoute } from "vue-router"
import PageHeader from "../components/common/layout/PageHeader.vue"
import StackTabs from "../components/stacks/StackTabs.vue"
import StackModules from "../components/stacks/StackModules.vue"
import StackBoardLink from "../components/stacks/StackBoardLink.vue"
import PlacesSetup from "../components/places/PlacesSetup.vue"
import { PLACES_SETUP_LABEL, PLACES_TAB_LABELS, PLACES_TITLE } from "../constants/places"
import { toPlaces } from "../router/routes"
import type { StackTabItem } from "../types/stacks"

// Places: the stack's own page, for setting it up (ADR-0089): the start point, what leaves this computer, and the switch. The map is on the dashboard.
const route = useRoute()
const onModules = computed(() => route.params.tab === "modules")
const tabs: readonly StackTabItem[] = [
  { id: "setup", label: PLACES_SETUP_LABEL, to: toPlaces() },
  { id: "modules", label: PLACES_TAB_LABELS.modules, to: toPlaces("modules") },
]
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader :title="PLACES_TITLE" />
    <StackTabs :label="PLACES_TITLE" :tabs="tabs" :active="onModules ? 'modules' : 'setup'" />
    <StackBoardLink stack="places" />
    <StackModules v-if="onModules" stack="places" />
    <PlacesSetup v-else />
  </div>
</template>
