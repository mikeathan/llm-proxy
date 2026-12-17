<script setup lang="ts">
import { computed, ref } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import { toAgentsTools } from "../../router/routes"
import { groupSources } from "../../domain/sources"
import { SOURCE_ADD, SOURCE_FILTER, SOURCE_PANELS_ONLY_TAG, SOURCE_STATE_WORDS, SOURCES_TITLE, sourceReadsCount } from "../../constants/panels"
import type { HttpSource } from "../../types/panels"

// Sources › every source at once, one line each: its name, its host and how many reads it has, with a dot for how it stands: off; failing (a read
// failed its last test this visit, `failing`); worth a look (a trust finding, or a read the service moved); on. Sources are listed under their
// category headings once there is more than one; a single group needs no heading. Each entry is a link, so
// the back button and a shared address work. A filter appears once the list is long. On a desktop the rail sits beside the detail; on a phone it
// is the list screen that opens a source.
const props = defineProps<{ sources: readonly HttpSource[]; selected: string; adding: boolean; failing?: ReadonlySet<string> }>()
const router = useRouter()
const FILTER_FROM = 8
const query = ref("")
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q ? props.sources.filter((s) => s.name.toLowerCase().includes(q) || s.host.toLowerCase().includes(q)) : props.sources
})
const groups = computed(() => groupSources(shown.value))
const headed = computed(() => groups.value.length > 1)
type RailState = keyof typeof SOURCE_STATE_WORDS
const stateOf = (s: HttpSource): RailState =>
  !s.enabled ? "off" : props.failing?.has(s.name) ? "failing" : s.findings?.some((f) => f.level === "warn") || !!s.moved?.length ? "look" : "on"
const DOT: Record<RailState, string> = { off: "bg-muted", failing: "bg-state-error", look: "bg-state-running", on: "bg-state-success" }
</script>

<template>
  <nav :aria-label="SOURCES_TITLE" class="flex flex-col gap-2" data-test="source-rail">
    <BaseButton size="sm" icon="plus" class-name="w-full justify-center max-sm:!h-11" :disabled="adding" data-test="source-add" @click="router.push(toAgentsTools('sources', 'new'))">{{ SOURCE_ADD }}</BaseButton>
    <SearchInput v-if="sources.length >= FILTER_FROM" v-model="query" :placeholder="SOURCE_FILTER" :label="SOURCE_FILTER" />
    <RouterLink
      v-if="adding" :to="toAgentsTools('sources', 'new')" aria-current="page"
      class="flex min-h-11 items-center gap-3 border border-hairline bg-surface-active px-3 py-2 text-[length:var(--text-body)] text-primary no-underline shadow-[inset_2px_0_0_rgb(var(--accent-brand))]"
    >
      <span class="size-2 flex-none rounded-full bg-accent-info" aria-hidden="true"></span>New source
    </RouterLink>
    <section v-for="g in groups" :key="g.id" class="flex flex-col gap-1" :aria-labelledby="headed ? `source-group-${g.id}` : undefined" data-test="source-group">
      <h3 v-if="headed" :id="`source-group-${g.id}`" class="m-0 mt-1 flex items-baseline justify-between px-1 text-[length:var(--text-micro)] font-semibold uppercase tracking-wide text-faint">
        <span>{{ g.label }}</span> <span class="font-mono font-normal">{{ g.items.length }}</span>
      </h3>
      <ul class="m-0 flex list-none flex-col divide-y divide-hairline border border-hairline bg-surface p-0">
        <li v-for="s in g.items" :key="s.name">
          <RouterLink
            :to="toAgentsTools('sources', s.name)" :aria-current="selected === s.name ? 'page' : undefined" :data-state="stateOf(s)" data-test="source-rail-item"
            class="flex min-h-11 items-center gap-3 px-3 py-2 text-muted no-underline hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 aria-[current=page]:bg-surface-active aria-[current=page]:text-primary aria-[current=page]:shadow-[inset_2px_0_0_rgb(var(--accent-brand))]"
          >
            <span :class="['size-2 flex-none rounded-full', DOT[stateOf(s)]]" aria-hidden="true"></span><span class="sr-only">{{ SOURCE_STATE_WORDS[stateOf(s)] }}, </span>
            <span class="min-w-0 flex-1">
              <span class="flex items-center gap-2">
                <span class="truncate font-mono text-[length:var(--text-body)] text-primary">{{ s.name }}</span>
                <span v-if="s.panels_only" class="flex-none rounded-[var(--radius-sm)] bg-surface-raised px-1.5 text-[length:var(--text-micro)] text-muted">{{ SOURCE_PANELS_ONLY_TAG }}</span>
              </span>
              <span class="block truncate text-[length:var(--text-micro)] text-muted">{{ s.host }} · {{ sourceReadsCount(s.reads?.length ?? 0) }}</span>
            </span>
            <span class="flex-none text-faint sm:hidden" aria-hidden="true">›</span>
          </RouterLink>
        </li>
      </ul>
    </section>
    <p v-if="!shown.length && !adding && sources.length" class="m-0 border border-hairline bg-surface px-3 py-3 text-[length:var(--text-small)] text-muted" data-test="source-rail-none">Nothing matches.</p>
  </nav>
</template>
