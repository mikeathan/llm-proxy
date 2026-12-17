<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import { shortTemplateTitle } from "../../domain/panelBuilder"
import { PANELS_BUILD, SOURCE_CATEGORIES, panelsAddReady, panelsBuildFrom, panelsReads } from "../../constants/panels"
import { toPanelBuilder } from "../../router/routes"
import type { PanelSourceRow, PanelTemplate, SourceCategory } from "../../types/panels"

// Where the Panels page starts a panel (plan panels-page-tidy, T2): one row per source, never one card per read. A row says the source's
// category and how many reads it has, offers its ready panels as small Add buttons, and Build a panel opens the builder on that source, whose
// read list holds the reads. From `sm` up each row is a grid with the same columns (name | category and reads | Add buttons | Build), so
// every column starts at the same place on every row.
defineProps<{ rows: readonly PanelSourceRow[]; busy: string }>()
const emit = defineEmits<{ add: [template: PanelTemplate] }>()
const categoryLabel = (c: SourceCategory) => SOURCE_CATEGORIES.find((x) => x.id === c)?.label ?? c
</script>

<template>
  <ul class="m-0 flex list-none flex-col overflow-hidden rounded-[var(--radius-md)] border border-hairline p-0">
    <li
      v-for="r in rows" :key="r.name"
      class="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-hairline px-3 py-2 first:border-t-0 sm:grid sm:grid-cols-[8rem_minmax(0,1fr)_minmax(0,2fr)_auto]" :data-source="r.name" data-test="panels-source"
    >
      <span class="order-1 min-w-0 flex-1 truncate font-mono font-medium text-primary" :title="r.name">{{ r.name }}</span>
      <span class="order-3 basis-full text-[length:var(--text-micro)] text-faint sm:order-2 sm:min-w-0 sm:truncate">{{ categoryLabel(r.category) }} · {{ panelsReads(r.reads) }}</span>
      <span v-if="r.templates.length" class="order-4 flex min-w-0 basis-full flex-wrap gap-1 sm:order-3">
        <BaseButton
          v-for="t in r.templates" :key="t.id" variant="ghost" size="sm" icon="plus" class-name="max-sm:!h-11" :aria-label="panelsAddReady(t.title)"
          :loading="busy === t.id" :disabled="!!busy" data-test="panels-source-add" @click="emit('add', t)"
        >{{ shortTemplateTitle(r.name, t.title) }}</BaseButton>
      </span>
      <span v-else class="hidden sm:order-3 sm:block" />
      <RouterLink
        :to="toPanelBuilder('new', { source: r.name })" :aria-label="panelsBuildFrom(r.name)"
        class="order-2 inline-flex min-h-8 flex-none items-center rounded-[var(--radius-sm)] px-2 text-[length:var(--text-small)] text-accent-info-text hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 sm:order-4"
        data-test="panels-source-build"
      >{{ PANELS_BUILD }} →</RouterLink>
    </li>
  </ul>
</template>
