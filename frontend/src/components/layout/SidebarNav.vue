<script setup lang="ts">
import { computed } from "vue"
import type { NavEntry, NavGroup } from "../../types/routes"
import { usePersistedState } from "../../composables/ui/usePersistedState"
import Icon from "../icons/Icon.vue"
import NotificationDot from "../common/NotificationDot.vue"
import SidebarLink from "./SidebarLink.vue"

// The menu's rows: destinations and the groups they sit in. Drawn by the sidebar on a wide screen and by the phone's Assistant menu.
// `brief` is for a menu that shares its column with the chats (ADR-0168): the everyday destinations show and the rest fold under More, closed until opened
// (remembered). The Assistant itself is left out there, because New chat and the chats stand for it.
const props = defineProps<{ entries: NavEntry[]; collapsed?: boolean; brief?: boolean }>()

// Groups the operator folded (persisted). A group holding the open page never reads as closed,
// so the current destination is always visible; a collapsed rail lists the destinations flat.
const CLOSED_GROUPS_KEY = "sidebar-closed-groups"
const closedGroups = usePersistedState<string[]>(CLOSED_GROUPS_KEY, {
  version: 1,
  fallback: [],
  parse: (data) => (Array.isArray(data) && data.every((id) => typeof id === "string") ? data : null),
})
const isGroupOpen = (group: NavGroup) => group.current || !closedGroups.value.includes(group.id)
const toggleGroup = (group: NavGroup) => {
  closedGroups.value = isGroupOpen(group) ? [...closedGroups.value, group.id] : closedGroups.value.filter((id) => id !== group.id)
}

const MORE_KEY = "sidebar-more-open"
const MORE_ID = "sidebar-more"
const moreOpen = usePersistedState<boolean>(MORE_KEY, {
  version: 1,
  fallback: false,
  parse: (data) => (typeof data === "boolean" ? data : null),
})
const everyday = (e: NavEntry) => e.kind === "item" && e.item.tab
const folds = computed(() => !!props.brief && !props.collapsed)
const shown = computed(() => (folds.value ? props.entries.filter((e) => everyday(e) && !(e.kind === "item" && e.item.id === "assistant")) : props.entries))
const more = computed(() => (folds.value ? props.entries.filter((e) => !everyday(e)) : []))
const facts = (e: NavEntry) => (e.kind === "item" ? e.item : e.group)
const moreBadge = computed(() => more.value.reduce((n, e) => n + facts(e).badge, 0))
const moreDot = computed(() => more.value.some((e) => facts(e).dot))
// Both lists are drawn by the same rows below; More's own row sits between them.
const lists = computed(() => [{ id: "main", entries: shown.value }, ...(more.value.length ? [{ id: "more", entries: moreOpen.value ? more.value : [] }] : [])])
const HEADING =
  "flex h-8 w-full flex-none items-center gap-2.5 rounded-[var(--radius-md)] px-2.5 text-[length:var(--text-body)] transition-colors duration-fast ease-standard hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:h-11"
</script>

<template>
  <template v-for="list in lists" :key="list.id">
    <button v-if="list.id === 'more'" type="button" data-test="sidebar-more" :aria-controls="MORE_ID" :aria-expanded="moreOpen" :class="[HEADING, 'text-muted']" @click="moreOpen = !moreOpen">
      <span class="relative flex-none">
        <Icon name="more" size="sm" class-name="flex-none" />
        <NotificationDot v-if="moreBadge && !moreOpen" :count="moreBadge" />
        <NotificationDot v-else-if="moreDot && !moreOpen" data-test="nav-dot" />
      </span>
      <span class="flex-1 text-left">More</span>
      <Icon name="chevron-down" size="xs" :class-name="['flex-none transition-transform duration-fast', moreOpen ? '' : '-rotate-90'].join(' ')" />
    </button>
    <div :id="list.id === 'more' ? MORE_ID : undefined" class="contents">
      <template v-for="entry in list.entries" :key="entry.kind === 'item' ? entry.item.id : entry.group.id">
        <SidebarLink v-if="entry.kind === 'item'" :item="entry.item" :collapsed="!!collapsed" />
        <template v-else>
          <button
            v-if="!collapsed"
            type="button"
            :data-test="`group-${entry.group.id}`"
            :aria-controls="`group-${entry.group.id}`"
            :aria-expanded="isGroupOpen(entry.group)"
            :class="[HEADING, entry.group.current ? 'text-primary' : 'text-muted']"
            @click="toggleGroup(entry.group)"
          >
            <span class="relative flex-none">
              <Icon :name="entry.group.icon" size="sm" class-name="flex-none" />
              <NotificationDot v-if="entry.group.badge && !isGroupOpen(entry.group)" :count="entry.group.badge" />
              <NotificationDot v-else-if="entry.group.dot && !isGroupOpen(entry.group)" data-test="nav-dot" />
            </span>
            <span class="flex-1 text-left">{{ entry.group.label }}</span>
            <Icon name="chevron-down" size="xs" :class-name="['flex-none transition-transform duration-fast', isGroupOpen(entry.group) ? '' : '-rotate-90'].join(' ')" />
          </button>
          <div v-if="collapsed || isGroupOpen(entry.group)" :id="`group-${entry.group.id}`" class="flex flex-none flex-col gap-0.5">
            <SidebarLink v-for="child in entry.group.items" :key="child.id" :item="child" :collapsed="!!collapsed" nested />
          </div>
        </template>
      </template>
    </div>
  </template>
</template>
