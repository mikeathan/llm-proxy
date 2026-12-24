<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue"
import { useRoute } from "vue-router"
import RunActivityPill from "./RunActivityPill.vue"
import HostStats from "./HostStats.vue"
import BrandMark from "./BrandMark.vue"
import WorkspaceSwitcher from "./WorkspaceSwitcher.vue"
import { PRODUCT_NAME } from "../../config/brand"
import { homeLocation } from "../../utils/navigation"
import { usePhoneFill } from "../../composables/ui/usePhoneFill"
import { useHeaderSections } from "../../composables/ui/useHeaderSections"
import { ROUTE_NAMES } from "../../types/routes"

// The top strip: where you are, plus the host stats and the global run pill,
// visible on every destination (plan D10). Navigation lives in AppSidebar (a wide
// screen) and BottomTabs (a phone); on a phone the strip also carries the brand,
// since the rail is hidden. The strip sits above the phone's bottom bar so the bottom
// sheets its controls open (stats, runs, workspaces) cover the bar.

const props = defineProps<{
  mobile: boolean
  /** A page has the phone's whole screen (usePhoneFill): the strip holds the menu and the page's own place instead of the brand and the workspace. */
  filled?: boolean
}>()
const { place } = usePhoneFill()
const setPlace = (el: unknown) => { place.value = el as HTMLElement | null }

const home = computed(() => homeLocation())

const route = useRoute()
const title = computed(() => route.meta.title ?? "")
// The Assistant page on a wide screen is the chat and little else (ADR-0168): the strip names the chat and the sidebar holds the workspace.
// The machine's figures, the bell and the run pill stay (the owner asked for the figures back, 2026-12-23).
const quiet = computed(() => !props.mobile && route.name === ROUTE_NAMES.workspaceAssistant)

// Where a workspace page puts its section links on a wide screen (see useHeaderSections). A phone has no room
// for them, so there is no place and the page keeps its own row.
const { target: sectionsTarget, occupied: sectionsOccupied } = useHeaderSections()
const sectionsPlace = ref<HTMLElement | null>(null)
watch(
  [sectionsPlace, () => props.mobile],
  ([el, mobile]) => {
    sectionsTarget.value = el && !mobile ? el : null
  },
  { immediate: true, flush: "post" },
)
onUnmounted(() => {
  sectionsTarget.value = null
})
</script>

<template>
  <header class="sticky top-0 z-40 flex h-12 print:hidden flex-none items-center gap-2 wash-page px-3 sm:gap-3 lg:px-6">
    <template v-if="filled">
      <slot name="menu" />
      <div :ref="setPlace" class="flex min-w-0 flex-1 items-center" />
    </template>
    <template v-else-if="mobile">
      <RouterLink
        :to="home"
        :aria-label="`${PRODUCT_NAME} home`"
        class="flex flex-none items-center gap-2 rounded-[var(--radius-sm)] font-mono text-[13px] font-semibold text-primary focus-visible:outline-none focus-visible:ring-2"
      >
        <BrandMark />
        <span class="hidden sm:inline">{{ PRODUCT_NAME }}</span>
      </RouterLink>
      <span class="text-decorative" aria-hidden="true">/</span>
    </template>

    <WorkspaceSwitcher v-if="!quiet && !filled" :mobile="mobile" />
    <!-- On a phone the bottom bar already says where you are and the title was squeezed to "A…": it stays for
         screen readers, and the spacer keeps the stats on the right. -->
    <nav aria-label="Breadcrumb" :class="mobile || sectionsOccupied ? 'sr-only' : 'min-w-0 flex-1 truncate font-mono text-[length:var(--text-small)]'">
      <span aria-current="page" class="text-primary">{{ title }}</span>
    </nav>
    <div v-if="!mobile" ref="sectionsPlace" :class="sectionsOccupied ? 'min-w-0 flex-1' : 'hidden'" />
    <span v-if="mobile && !filled" class="flex-1" aria-hidden="true" />

    <!-- Next to a workspace's links there is no room for every figure below 1600 px: the panel still has them all. -->
    <HostStats :compact="sectionsOccupied" />
    <!-- Shell-owned controls, e.g. the run-notification bell (App.vue). -->
    <slot name="actions" />
    <RunActivityPill />
  </header>
</template>
