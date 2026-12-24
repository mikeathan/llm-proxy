<script setup lang="ts">
import { computed } from "vue"
import type { NavItem } from "../../types/routes"
import Icon from "../icons/Icon.vue"
import NotificationDot from "../common/NotificationDot.vue"

// One destination in the left rail. Shared by the top-level entries and the destinations
// inside a group, so the two cannot drift apart; a nested one is indented under its heading.
const props = defineProps<{
  item: NavItem
  collapsed: boolean
  nested?: boolean
}>()

const accessibleName = computed(() => {
  const { label, badge, dot } = props.item
  if (badge) return `${label}, ${badge} unread run notification${badge === 1 ? "" : "s"}`
  return dot ? `${label}, ${dot}` : label
})
</script>

<template>
  <RouterLink
    :to="item.to"
    :data-destination="item.id"
    :aria-label="accessibleName"
    :title="collapsed ? item.label : undefined"
    :aria-current="item.current ? 'page' : undefined"
    :class="[
      'flex h-8 flex-none items-center gap-2.5 rounded-[var(--radius-md)] px-2.5 text-[length:var(--text-body)] max-sm:h-11 transition-colors duration-fast ease-standard focus-visible:outline-none focus-visible:ring-2',
      nested && !collapsed ? 'ml-3' : '',
      item.current ? 'bg-surface-active text-primary bg-[image:var(--brand-line-down)] bg-[length:2px_100%] bg-no-repeat' : 'text-muted hover:bg-surface-hover hover:text-primary',
    ]"
  >
    <span class="relative flex-none">
      <Icon :name="item.icon" size="sm" class-name="flex-none" />
      <NotificationDot v-if="item.badge" :count="item.badge" />
      <NotificationDot v-else-if="item.dot" data-test="nav-dot" />
    </span>
    <span v-if="!collapsed" aria-hidden="true">{{ item.label }}</span>
  </RouterLink>
</template>
