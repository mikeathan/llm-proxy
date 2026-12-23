<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, toRef } from "vue"
import { NAV_BADGES } from "../../../constants/shellInjection"
import { useShellNavigation } from "../../../composables/ui/useShellNavigation"
import { trapTab } from "../../../utils/ui/keepFocusInside"
import BaseButton from "../../common/buttons/BaseButton.vue"
import SidebarLink from "../../layout/SidebarLink.vue"
import SidebarNav from "../../layout/SidebarNav.vue"
import WorkspaceSwitcher from "../../layout/WorkspaceSwitcher.vue"

// The phone's one menu on the Assistant page (ADR-0168): New chat, the app's destinations, the chats and, at the foot, the workspace and Settings.
// It stands in for the tab bar there, so everything the bar and its More sheet reach is reached from here. It is a modal dialog over the chat: Tab stays
// inside, Escape and the backdrop close it, and focus goes back to the control that opened it.
defineProps<{ title: string }>()
const emit = defineEmits<{ close: [] }>()
defineSlots<{ newChat(): unknown; default(): unknown }>()

const badges = inject(NAV_BADGES, ref({}))
const { items, entries } = useShellNavigation(toRef(() => badges.value))
const settings = computed(() => items.value.find((i) => i.id === "settings"))
const menu = computed(() => entries.value.filter((e) => !(e.kind === "item" && e.item.id === "settings")))

const root = ref<HTMLElement | null>(null)
let opener: HTMLElement | null = null
onMounted(async () => {
  opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
  await nextTick()
  root.value?.querySelector<HTMLElement>("button")?.focus()
})
onBeforeUnmount(() => opener?.focus())
</script>

<template>
  <div ref="root" role="dialog" aria-modal="true" :aria-label="title" class="flex h-full flex-col bg-surface-raised pb-[env(safe-area-inset-bottom)]" @keydown.escape="emit('close')" @keydown.tab="trapTab">
    <div class="flex h-14 flex-none items-center justify-between pl-4 pr-2">
      <span class="text-[length:var(--text-heading)] font-semibold text-primary">{{ title }}</span>
      <BaseButton variant="ghost" icon="close" icon-only label="Hide conversations" @click="emit('close')" />
    </div>
    <div class="flex-none px-2"><slot name="newChat" /></div>
    <!-- The menu and the chats scroll as one, so an opened More never squeezes the chats to nothing. -->
    <div class="flex min-h-0 flex-1 flex-col overflow-y-auto">
      <nav aria-label="Primary" class="flex flex-none flex-col gap-0.5 px-2 pb-2"><SidebarNav :entries="menu" brief /></nav>
      <div class="flex-none border-t border-hairline"><slot /></div>
    </div>
    <div class="flex flex-none items-center gap-1 border-t border-hairline px-2 py-1">
      <span class="flex min-w-0 flex-1"><WorkspaceSwitcher :mobile="true" plain placement="above" /></span>
      <span v-if="settings" class="w-11 flex-none"><SidebarLink :item="settings" collapsed /></span>
    </div>
  </div>
</template>
