<script setup lang="ts">
import Icon from "../icons/Icon.vue"
import { toSettings } from "../../router/routes"
import type { SettingsTab, SettingsTabGroup } from "../../types/admin"

// Settings on a phone (audit 2026-12-09, U2): the sections as a list, grouped as the desktop tabs are, each row a link to its own page. A
// group of one section (Appearance) is a row without a heading over it, so no word is said twice.
defineProps<{ groups: SettingsTabGroup[]; labelOf: (tab: SettingsTab) => string }>()
</script>

<template>
  <nav aria-label="Settings sections" class="flex flex-col gap-5" data-test="settings-menu">
    <section v-for="group in groups" :key="group.id" class="flex flex-col gap-1.5">
      <h2 v-if="group.sections.length > 1" class="m-0 px-1 font-mono text-[11px] font-medium uppercase tracking-[var(--tracking-micro)] text-muted">{{ group.label }}</h2>
      <ul class="m-0 flex list-none flex-col divide-y divide-hairline/60 overflow-hidden rounded-[var(--radius-md)] bg-surface-raised p-0">
        <li v-for="section in group.sections" :key="section">
          <RouterLink :to="toSettings(section)" class="menu-row" :data-test="`settings-menu-${section}`">
            <span class="min-w-0 flex-1 truncate">{{ labelOf(section) }}</span>
            <Icon name="chevron-right" size="sm" class-name="flex-none text-muted" />
          </RouterLink>
        </li>
      </ul>
    </section>
  </nav>
</template>

<style scoped lang="postcss">
.menu-row {
  @apply flex min-h-12 items-center gap-3 px-4 text-primary no-underline hover:bg-surface-hover focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus-ring;
}
</style>
