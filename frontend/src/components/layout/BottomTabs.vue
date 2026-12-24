<script setup lang="ts">
import { computed, nextTick, ref, toRef, watch } from "vue"
import { useRoute } from "vue-router"
import type { NavEntry, NavId, NavItem } from "../../types/routes"
import { useShellNavigation } from "../../composables/ui/useShellNavigation"
import Icon from "../icons/Icon.vue"
import NotificationDot from "../common/NotificationDot.vue"
import { arrowFocus } from "../../utils/ui/arrowFocus"
import { trapTab } from "../../utils/ui/keepFocusInside"

// The phone's navigation (plan frontend-redesign-v2, V6): four tabs within thumb's
// reach — Assistant, Workspace, Automations, Reminders — and More, a sheet for the
// rest. Built from the same navigation as the sidebar, so they cannot drift apart.
// The sheet closes on Escape, on its scrim and after a destination is chosen, and
// focus returns to More. It is a modal dialog: Tab stays inside it and the arrow keys, Home and End move between its links.
const props = defineProps<{
  badges?: Partial<Record<NavId, number>>
  /** One Menu button in place of the bar, for a page that needs the phone's whole screen (usePhoneFill): its sheet lists every destination. */
  compact?: boolean
}>()
const moreLabel = computed(() => (props.compact ? "Menu" : "More"))

const { items, entries } = useShellNavigation(toRef(() => props.badges ?? {}))
const tabItems = computed(() => items.value.filter((i) => i.tab))
const moreItems = computed(() => items.value.filter((i) => props.compact || !i.tab))
// The sheet lists what the bar does not, folded the same way as the sidebar: a group is a heading over its destinations.
const moreEntries = computed<NavEntry[]>(() =>
  props.compact ? entries.value : entries.value.flatMap((e): NavEntry[] => {
    if (e.kind === 'item') return e.item.tab ? [] : [e]
    return [{ kind: 'group', group: { ...e.group, items: e.group.items.filter((i) => !i.tab) } }]
  }),
)
const moreCurrent = computed(() => moreItems.value.some((i) => i.current))
const moreBadge = computed(() => moreItems.value.reduce((n, i) => n + i.badge, 0))
const moreDot = computed(() => moreItems.value.find((i) => i.dot)?.dot ?? "")

const accessibleName = (label: string, badge: number, dot = "") =>
  badge ? `${label}, ${badge} unread run notification${badge === 1 ? "" : "s"}` : dot ? `${label}, ${dot}` : label
const itemName = (item: NavItem) => accessibleName(item.label, item.badge, item.dot)

const open = ref(false)
const moreButton = ref<HTMLButtonElement | null>(null)
const sheet = ref<HTMLElement | null>(null)
const route = useRoute()

watch(() => route.fullPath, () => (open.value = false))
watch(open, async (isOpen) => {
  if (isOpen) {
    await nextTick()
    sheet.value?.querySelector<HTMLElement>("a")?.focus()
  } else {
    moreButton.value?.focus()
  }
})
</script>

<template>
  <nav
    aria-label="Primary"
    :class="compact ? '-ml-2 flex-none' : 'fixed inset-x-0 bottom-0 z-30 grid grid-cols-5 bg-surface-raised print:hidden pb-[env(safe-area-inset-bottom)]'"
  >
    <RouterLink
      v-for="item in compact ? [] : tabItems"
      :key="item.id"
      :to="item.to"
      :data-destination="item.id"
      :aria-label="itemName(item)"
      :aria-current="item.current ? 'page' : undefined"
      :class="['tab', { 'tab--current': item.current }]"
    >
      <span class="relative">
        <Icon :name="item.icon" size="md" />
        <NotificationDot v-if="item.badge" :count="item.badge" />
        <NotificationDot v-else-if="item.dot" data-test="nav-dot" />
      </span>
      <span aria-hidden="true">{{ item.label }}</span>
    </RouterLink>

    <button
      ref="moreButton"
      type="button"
      aria-haspopup="dialog"
      aria-controls="more-sheet"
      :aria-expanded="open"
      :aria-label="accessibleName(moreLabel, moreBadge, moreDot)"
      :data-current="moreCurrent ? 'true' : undefined"
      :class="compact ? 'menu-button' : ['tab', { 'tab--current': moreCurrent || open }]"
      @click="open = !open"
    >
      <span class="relative">
        <Icon name="menu" size="md" />
        <NotificationDot v-if="moreBadge" :count="moreBadge" />
        <NotificationDot v-else-if="moreDot" data-test="nav-dot" />
      </span>
      <span v-if="!compact" aria-hidden="true">{{ moreLabel }}</span>
    </button>
  </nav>

  <template v-if="open">
    <div data-test="more-scrim" class="fixed inset-0 z-30 bg-scrim/50" aria-hidden="true" @click="open = false"></div>
    <div
      id="more-sheet"
      ref="sheet"
      role="dialog"
      aria-modal="true"
      :aria-label="moreLabel"
      class="fixed inset-x-0 bottom-0 z-40 flex max-h-[85svh] flex-col gap-1 overflow-y-auto rounded-t-[var(--radius-md)] bg-surface-raised p-2 pb-[calc(0.5rem+env(safe-area-inset-bottom))]"
      @keydown.escape="open = false"
      @keydown.tab="trapTab"
      @keydown="arrowFocus"
    >
      <template v-for="entry in moreEntries" :key="entry.kind === 'item' ? entry.item.id : entry.group.id">
        <RouterLink
          v-if="entry.kind === 'item'"
          :to="entry.item.to"
          :aria-label="itemName(entry.item)"
          :aria-current="entry.item.current ? 'page' : undefined"
          :class="['sheet-link', { 'sheet-link--current': entry.item.current }]"
        >
          <span class="relative flex-none">
            <Icon :name="entry.item.icon" size="md" />
            <NotificationDot v-if="entry.item.badge" :count="entry.item.badge" />
            <NotificationDot v-else-if="entry.item.dot" data-test="nav-dot" />
          </span>
          <span aria-hidden="true">{{ entry.item.label }}</span>
        </RouterLink>
        <div v-else role="group" :aria-labelledby="`sheet-heading-${entry.group.id}`" class="flex flex-col gap-1">
          <p :id="`sheet-heading-${entry.group.id}`" :data-test="`sheet-heading-${entry.group.id}`" class="px-3 pt-2 font-mono text-[length:var(--text-micro)] uppercase tracking-[0.08em] text-muted">{{ entry.group.label }}</p>
          <RouterLink
            v-for="child in entry.group.items"
            :key="child.id"
            :to="child.to"
            :aria-label="itemName(child)"
            :aria-current="child.current ? 'page' : undefined"
            :class="['sheet-link', { 'sheet-link--current': child.current }]"
          >
            <span class="relative flex-none">
              <Icon :name="child.icon" size="md" />
              <NotificationDot v-if="child.badge" :count="child.badge" />
              <NotificationDot v-else-if="child.dot" data-test="nav-dot" />
            </span>
            <span aria-hidden="true">{{ child.label }}</span>
          </RouterLink>
        </div>
      </template>
    </div>
  </template>
</template>

<style scoped>
.tab { @apply flex min-h-14 flex-col items-center justify-center gap-0.5 border-0 bg-transparent font-mono text-[11px] text-muted no-underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset; }
.tab--current { @apply text-primary; box-shadow: inset 0 2px 0 rgb(var(--accent-brand)); }
.menu-button { @apply grid h-11 w-11 place-items-center rounded-[var(--radius-sm)] border-0 bg-transparent text-primary focus-visible:outline-none focus-visible:ring-2; }
.sheet-link { @apply flex min-h-12 items-center gap-3 rounded-[var(--radius-md)] px-3 font-mono text-[length:var(--text-body)] text-secondary no-underline hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2; }
.sheet-link--current { @apply bg-surface-active text-primary; box-shadow: inset 2px 0 0 rgb(var(--accent-brand)); }
</style>
