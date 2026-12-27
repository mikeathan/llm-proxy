<script setup lang="ts">
import { computed, onMounted, provide, ref, watch } from 'vue'
import { useRoute, type RouteLocationNormalizedLoaded } from 'vue-router'
import SkipLink from './components/layout/SkipLink.vue'
import AppSidebar from './components/layout/AppSidebar.vue'
import { useServerVersion } from './composables/system/useServerVersion'
import BottomTabs from './components/layout/BottomTabs.vue'
import AdminHeader from './components/layout/AdminHeader.vue'
import AskField from './components/layout/AskField.vue'
import AskPanel from './components/layout/AskPanel.vue'
import { useModels } from './composables/models/useModels'
import { useModelBanner } from './composables/models/useModelBanner'
import { useResponsiveLayout } from './composables/ui/useResponsiveLayout'
import { usePhoneFill } from './composables/ui/usePhoneFill'
import Toast from './components/ui/Toast.vue'
import ConfirmDialog from './components/ui/ConfirmDialog.vue'
import AppBanner from './components/ui/AppBanner.vue'
import ReauthDialog from './components/auth/ReauthDialog.vue'
import { useConfirm } from './composables/ui/useConfirm'
import { useActiveWorkspace } from './composables/ui/useActiveWorkspace'
import { useEnabledStacks } from './composables/stacks/useEnabledStacks'
import { useRunNotifications } from './composables/assistant/useRunNotifications'
import { useReloadOnSignIn } from './composables/auth/useReloadOnSignIn'
import { NAV_BADGES } from './constants/shellInjection'
import { ROUTE_NAMES } from './types/routes'
import NotificationBell from './components/common/display/NotificationBell.vue'
import { badgeTarget } from './utils/navigation'
import LoadingState from './components/common/feedback/LoadingState.vue'
import type { NavId } from './types/routes'
import type { NotificationItem } from './types/notifications'

const { isOpen, options, handleConfirm, handleCancel } = useConfirm()
const { recompute: recomputeModelBanner } = useModelBanner()

const route = useRoute()

// Notifications (plan Phase 4): the bell lives in the top strip and each
// destination owning unread runs or reminders gets a badge. Opening one clears it.
const runNotifications = useRunNotifications()
const navBadges = computed(() => {
  const counts: Partial<Record<NavId, number>> = {}
  for (const batch of runNotifications.notifications.value) {
    for (const item of batch.items) {
      const entry = badgeTarget(item)
      counts[entry] = (counts[entry] ?? 0) + 1
    }
  }
  return counts
})
provide(NAV_BADGES, navBadges)
const openNotification = (item: NotificationItem) => runNotifications.dismissItem(item.id)
const { isMobile, breakpoint } = useResponsiveLayout()
// On a phone the Assistant page is one bar, the conversation and the message box (ADR-0168): its own bar names the chat, and its menu holds the
// destinations, the chats and the workspace, so both the top strip and the tab bar step aside.
// A phone is below `sm`, as the chat itself counts it (AssistantChat's compact bar); a tablet keeps the top strip.
const assistantPhone = computed(() => breakpoint.value === 'base' && route.name === ROUTE_NAMES.workspaceAssistant)
// Around me's map and an open experiment have a phone's whole screen under the top strip: the same menu opens from a button in the strip (usePhoneFill).
const { filled } = usePhoneFill()
const showTabs = computed(() => isMobile.value && !assistantPhone.value && !filled.value)

// Keep-alive is opt-in by route meta (plan D19): once a `keepAlive` route has
// resolved its lazy component, that component's name joins the include list.
// Bounded by the number of keep-alive destinations, so the cache cannot grow.
const keepAliveNames = ref<string[]>([])
function componentName(r: RouteLocationNormalizedLoaded): string | undefined {
  const component = r.matched[r.matched.length - 1]?.components?.default as { name?: string; __name?: string } | undefined
  return component?.name ?? component?.__name
}
watch(
  () => route.fullPath,
  () => {
    const name = route.meta.keepAlive ? componentName(route) : undefined
    if (name && !keepAliveNames.value.includes(name)) keepAliveNames.value = [...keepAliveNames.value, name]
  },
  { immediate: true },
)
// A phone keeps the content clear of the bottom bar (its height plus the home indicator).
// The first paint, before the service's state and the page's own code have arrived: the shared placeholder, shaped like lines of a page, so a
// phone on a slow link sees the page coming rather than one word.
const PAGE_LOADING = 'Loading the page'
const BOTTOM_BAR_CLEARANCE = 'pb-[calc(3.5rem+env(safe-area-inset-bottom)+1rem)]'
const contentClass = computed(() => filled.value ? 'flex min-h-0 w-full flex-1 flex-col overflow-y-auto pb-[env(safe-area-inset-bottom)] [counter-reset:section]' : [
  // Every page uses the full width beside the menu; a view that needs a narrower column for a form caps it itself.
  'w-full px-4 py-4 md:px-6 [counter-reset:section]',
  isMobile.value ? BOTTOM_BAR_CLEARANCE : '',
])

const { state, refresh: refreshModels } = useModels()
const { refresh: refreshWorkspaces } = useActiveWorkspace()
const { load: loadStacks } = useEnabledStacks()
const { check: checkVersion } = useServerVersion()

// The model warning logic lives in useModelBanner, which registers its
// state/transient watchers once at module load (no per-component startup
// wiring). The only trigger we keep here is the centralized post-refresh
// recompute so the warning appears/disappears reactively after a Settings save
// or model add without a page reload.
function loadStartupData() {
  Promise.all([refreshModels(), refreshWorkspaces()]).then(recomputeModelBanner)
  void loadStacks()
  // The build this tab came with: what is asked later is held to it. Here, so that it is asked at every width, and again once signed in.
  void checkVersion()
}
onMounted(loadStartupData)
// The app may have mounted on the sign-in page, where those reads were refused: read them again once signed in.
useReloadOnSignIn(loadStartupData)
</script>

<template>
  <RouterView v-if="route.meta.bare" />
  <div v-else :class="['flex overflow-x-clip font-sans text-secondary', filled ? 'h-[100svh]' : 'min-h-screen']">
    <SkipLink target="content" />
    <AppSidebar v-if="!isMobile" :badges="navBadges" />

    <div class="flex min-w-0 flex-1 flex-col">
      <AdminHeader v-if="!assistantPhone" :mobile="isMobile" :filled="filled">
        <template #menu><BottomTabs compact :badges="navBadges" /></template>
        <template #actions>
          <AskField :mobile="isMobile" />
          <NotificationBell
            :notifications="runNotifications.notifications.value"
            @open="openNotification"
            @dismiss="runNotifications.dismiss"
            @clear="runNotifications.clear"
          />
        </template>
      </AdminHeader>

      <main id="content" tabindex="-1" :class="[contentClass, 'focus:outline-none']">
        <LoadingState v-if="!state" :label="PAGE_LOADING" data-test="page-loading" />

        <template v-else>
          <AppBanner :class="filled ? 'flex-none' : 'mb-4'" />
          <RouterView v-slot="{ Component }">
            <LoadingState v-if="!Component" :label="PAGE_LOADING" data-test="page-loading" />
            <Transition v-else name="route" mode="out-in">
              <KeepAlive :include="keepAliveNames" :max="keepAliveNames.length || 1">
                <component :is="Component" />
              </KeepAlive>
            </Transition>
          </RouterView>
        </template>
      </main>
    </div>

    <!-- The assistant beside any page; a full-screen dialog on a narrow screen. -->
    <AskPanel />

    <!-- A phone's navigation: tabs within thumb's reach and a More sheet. -->
    <BottomTabs v-if="showTabs" :badges="navBadges" />
  </div>

  <Toast />
  <ReauthDialog />
  <ConfirmDialog
    v-model="isOpen"
    v-bind="options"
    @confirm="handleConfirm"
    @cancel="handleCancel"
  />
</template>

<style>
/* Route transitions use the motion tokens (plan D17); reduced motion zeroes them. */
.route-enter-active,
.route-leave-active {
  transition: opacity var(--motion-fast) var(--ease-standard);
}
.route-enter-from,
.route-leave-to {
  opacity: 0;
}
</style>
