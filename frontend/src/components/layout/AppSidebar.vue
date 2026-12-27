<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, toRef, watch } from "vue"
import { useRoute } from "vue-router"
import { ROUTE_NAMES, type NavId } from "../../types/routes"
import { usePersistedState } from "../../composables/ui/usePersistedState"
import { useSidebarChats } from "../../composables/ui/useSidebarChats"
import { useShellNavigation } from "../../composables/ui/useShellNavigation"
import { useServerVersion } from "../../composables/system/useServerVersion"
import { PRODUCT_NAME } from "../../config/brand"
import Icon from "../icons/Icon.vue"
import BrandMark from "./BrandMark.vue"
import SidebarNav from "./SidebarNav.vue"
import SidebarLink from "./SidebarLink.vue"
import WorkspaceSwitcher from "./WorkspaceSwitcher.vue"

// The left rail on a wide screen (plan D10, amended by frontend-redesign-v2): the
// destinations from the shared navigation, Assistant first, expanded ↔ collapsed
// (persisted). On a narrow screen the bottom tab bar takes its place. The current
// item comes from the route (see utils/navigation.ts), not from state kept here.

const props = defineProps<{
  /** Unread run notifications per entry (plan Phase 4). */
  badges?: Partial<Record<NavId, number>>
}>()

const { items, entries, home } = useShellNavigation(toRef(() => props.badges ?? {}))

const COLLAPSED_KEY = "sidebar-collapsed"
const collapsed = usePersistedState<boolean>(COLLAPSED_KEY, {
  version: 1,
  fallback: false,
  parse: (data) => (typeof data === "boolean" ? data : null),
})

// The Assistant page's chats live here, under a shorter menu (ADR-0168): this column gives them their places, and AssistantChat fills them.
const route = useRoute()
const holdsChats = computed(() => route.name === ROUTE_NAMES.workspaceAssistant)
const { newChat: newChatPlace, chats: chatsPlace, rail } = useSidebarChats()
const newChatEl = ref<HTMLElement | null>(null)
const chatsEl = ref<HTMLElement | null>(null)
watch([newChatEl, chatsEl], () => {
  newChatPlace.value = newChatEl.value
  chatsPlace.value = chatsEl.value
}, { immediate: true, flush: "post" })
watch(collapsed, (now) => { rail.value = now }, { immediate: true })
onUnmounted(() => {
  newChatPlace.value = null
  chatsPlace.value = null
})
const settings = computed(() => items.value.find((i) => i.id === "settings"))
const menu = computed(() => (holdsChats.value && !isCollapsed.value ? entries.value.filter((e) => !(e.kind === "item" && e.item.id === "settings")) : entries.value))
const isCollapsed = computed(() => collapsed.value)

// Asked for as the app starts (App.vue); the badge is left out where the server did not answer.
const { version, check: checkVersion } = useServerVersion()
onMounted(() => { if (!version.value) void checkVersion() })
</script>

<template>
  <aside
    id="app-sidebar"
    aria-label="Primary"
    :data-collapsed="isCollapsed"
    :class="['sticky top-0 z-30 flex h-screen flex-none flex-col pane print:hidden transition-[width] duration-slow ease-standard', isCollapsed ? 'w-14' : holdsChats ? 'w-[264px]' : 'w-[216px]']"
  >
    <div class="flex h-12 flex-none items-center gap-2.5 overflow-hidden px-4">
      <RouterLink
        :to="home"
        :aria-label="`${PRODUCT_NAME} home`"
        class="flex min-w-0 items-center gap-2.5 rounded-[var(--radius-sm)] text-[length:var(--text-body)] font-semibold text-primary focus-visible:outline-none focus-visible:ring-2"
      >
        <BrandMark />
        <span v-if="!isCollapsed" class="truncate">{{ PRODUCT_NAME }}</span>
      </RouterLink>
      <span v-if="version && !isCollapsed" class="flex-none font-mono text-[length:var(--text-micro)] text-muted">{{ version }}</span>
    </div>

    <div v-if="holdsChats" ref="newChatEl" data-test="sidebar-new-chat" class="flex-none px-2 pt-2 empty:hidden"></div>
    <nav :class="['flex flex-col gap-0.5 overflow-y-auto px-2', holdsChats && !isCollapsed ? 'max-h-[55%] flex-none pb-2 pt-1' : 'flex-1 py-3']">
      <SidebarNav :entries="menu" :collapsed="isCollapsed" :brief="holdsChats" />
    </nav>
    <div v-if="holdsChats && !isCollapsed" ref="chatsEl" data-test="sidebar-chats" class="min-h-0 flex-1 border-t border-hairline"></div>

    <div v-if="holdsChats && !isCollapsed" class="flex flex-none items-center gap-1 border-t border-hairline px-2 pt-2">
      <span class="flex min-w-0 flex-1"><WorkspaceSwitcher :mobile="false" plain placement="above" /></span>
      <span v-if="settings" class="w-9 flex-none"><SidebarLink :item="settings" collapsed /></span>
    </div>
    <div class="flex-none p-2">
      <button
        type="button"
        data-test="sidebar-collapse"
        aria-controls="app-sidebar"
        :aria-expanded="!isCollapsed"
        :aria-label="isCollapsed ? 'Expand sidebar' : 'Collapse sidebar'"
        :title="isCollapsed ? 'Expand sidebar' : undefined"
        class="flex h-8 w-full items-center gap-2.5 rounded-[var(--radius-md)] px-2.5 text-[length:var(--text-body)] text-muted transition-colors duration-fast hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2"
        @click="collapsed = !collapsed"
      >
        <Icon name="collapse" size="sm" :class-name="['flex-none transition-transform duration-slow', isCollapsed ? 'rotate-180' : ''].join(' ')" />
        <span v-if="!isCollapsed">Collapse</span>
      </button>
    </div>
  </aside>
</template>
