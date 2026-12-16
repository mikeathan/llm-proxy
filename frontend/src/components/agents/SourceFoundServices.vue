<script setup lang="ts">
import { computed, onMounted, ref, toRef, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Icon from "../icons/Icon.vue"
import { useFoundServices } from "../../composables/agents/useFoundServices"
import { formatRelativeTime } from "../../utils/format/time"
import { toAgentsTools, toNetworkCard } from "../../router/routes"
import {
  FOUND_ADDED, FOUND_EMPTY_BODY, FOUND_EMPTY_TITLE, FOUND_FILTER, FOUND_HINT, FOUND_LOOK, FOUND_LOOK_HINT_OFF, FOUND_LOOKING, FOUND_OPEN_NETWORK,
  FOUND_SHOW_FEWER, FOUND_TITLE, FOUND_USE, FOUND_WEB_SERVICE, foundAddedLabel, foundCount, foundFrom, foundSeenBy, foundShowAll, foundUseLabel, foundUsually,
} from "../../constants/panels"
import type { FoundService } from "../../types/panels"
import type { HttpSource } from "../../types/panels"

// The first group of a new source's choice: the web services found on the owner's network (domain/foundServices). One tile per service: the
// owner's name for the device as its title, what it usually is (from fixed tables, so it says "usually") and its whole address; who saw it is the
// tile's tooltip. A tile is one button: picking
// it fills the form and looks for its endpoints. A service already saved is a quiet link to that source instead. Look again asks Nearby afresh
// and reads the device list when the look ends, so new tiles fade in without a reload. With the Network stack off the group is not shown.
const props = defineProps<{ sources: readonly HttpSource[] }>()
const emit = defineEmits<{ (e: "pick", service: FoundService): void }>()

const f = useFoundServices(toRef(props, "sources"))
onMounted(() => void f.load())

const FIRST = 6
// A filter earns its place only once the list is long enough to search.
const FILTER_FROM = 12
const all = ref(false)
const filter = ref("")
const filtered = computed(() => {
  const q = filter.value.trim().toLowerCase()
  if (!q) return f.list.value
  return f.list.value.filter((s) => [s.device, s.base, s.kind ?? ""].some((t) => t.toLowerCase().includes(q)))
})
const shown = computed(() => (all.value || filter.value ? filtered.value : filtered.value.slice(0, FIRST)))
const fromLine = computed(() => foundFrom(f.scannedAt.value ? formatRelativeTime(f.scannedAt.value) : "", f.heardAt.value ? formatRelativeTime(f.heardAt.value) : ""))

// Said once a look ends, for a screen reader: the tiles change in place.
const announce = ref("")
watch(f.looking, (now, was) => { if (was && !now) announce.value = foundCount(f.list.value.length) })

// The address as it reads best in a tile: plain http needs no scheme, https keeps it so a secure service shows as one.
const shortAddress = (base: string): string => base.replace(/^http:\/\//, "")
const ICON: Record<string, string> = { home: "smart-home", media: "play", network: "computer" }
const iconOf = (s: FoundService): string => (s.kind === "Printer" ? "printer" : ICON[s.category] ?? "device")
const TILE = "group flex min-h-[4.75rem] w-full min-w-0 items-center gap-3 rounded-[var(--radius-md)] border p-3 text-left transition-colors duration-fast focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
</script>

<template>
  <section v-if="f.loading.value || f.available.value" class="flex flex-col gap-2" aria-labelledby="source-found-heading" :aria-busy="f.loading.value || f.looking.value" data-test="source-found">
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div class="flex min-w-0 flex-col gap-0.5">
        <h5 id="source-found-heading" class="m-0 flex items-center gap-2 text-[length:var(--text-micro)] font-semibold uppercase tracking-wide text-faint">
          {{ FOUND_TITLE }}
          <span v-if="f.list.value.length" class="rounded-full bg-surface-hover px-1.5 font-mono normal-case tracking-normal text-muted" data-test="source-found-count">{{ f.list.value.length }}</span>
        </h5>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ FOUND_HINT }}</p>
        <p v-if="fromLine" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="source-found-from">{{ fromLine }}</p>
      </div>
      <BaseButton
        variant="ghost" size="sm" icon="refresh" class-name="flex-none max-sm:!h-11" :loading="f.looking.value" :disabled="f.loading.value || f.looking.value"
        :title="f.nearbyOn.value ? undefined : FOUND_LOOK_HINT_OFF" data-test="source-found-look" @click="f.look()"
      >{{ f.looking.value ? FOUND_LOOKING : FOUND_LOOK }}</BaseButton>
    </div>
    <p class="sr-only" aria-live="polite">{{ announce }}</p>
    <p v-if="f.problem.value" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error break-words" data-test="source-found-problem">{{ f.problem.value }}</p>

    <ul v-if="f.loading.value" class="m-0 grid list-none gap-2 p-0 sm:grid-cols-2 xl:grid-cols-3" aria-hidden="true" data-test="source-found-loading">
      <li v-for="i in 3" :key="i" class="h-[4.75rem] rounded-[var(--radius-md)] border border-hairline bg-surface motion-safe:animate-pulse" />
    </ul>

    <div v-else-if="!f.list.value.length" class="flex flex-col gap-2 rounded-[var(--radius-md)] border border-dashed border-hairline p-3 sm:flex-row sm:items-center sm:justify-between" data-test="source-found-empty">
      <div class="flex min-w-0 items-start gap-3">
        <span class="mt-0.5 flex size-8 flex-none items-center justify-center rounded-full bg-surface-hover text-muted" aria-hidden="true"><Icon name="search" size="sm" /></span>
        <span class="flex min-w-0 flex-col gap-0.5">
          <span class="font-semibold text-primary">{{ FOUND_EMPTY_TITLE }}</span>
          <span class="text-[length:var(--text-small)] text-muted">{{ FOUND_EMPTY_BODY }}</span>
        </span>
      </div>
      <RouterLink :to="toNetworkCard('network-devices')" class="flex min-h-11 flex-none items-center self-start text-[length:var(--text-small)] text-accent-info-text underline sm:min-h-0 sm:self-center" data-test="source-found-network">{{ FOUND_OPEN_NETWORK }} →</RouterLink>
    </div>

    <template v-else>
      <input v-if="f.list.value.length > FILTER_FROM" v-model="filter" type="search" class="form-control" :placeholder="FOUND_FILTER" :aria-label="FOUND_FILTER" data-test="source-found-filter" />
      <TransitionGroup
        tag="ul" class="m-0 grid list-none gap-2 p-0 sm:grid-cols-2 xl:grid-cols-3"
        enter-from-class="opacity-0 translate-y-1" enter-active-class="transition duration-200 ease-out motion-reduce:transition-none"
      >
        <li v-for="s in shown" :key="s.key" class="min-w-0" data-test="source-found-item">
          <RouterLink
            v-if="s.added" :to="toAgentsTools('sources', s.added)" :aria-label="foundAddedLabel(s.added)"
            :class="[TILE, 'border-hairline bg-transparent opacity-80 hover:opacity-100']" data-test="source-found-added"
          >
            <span class="flex size-9 flex-none items-center justify-center rounded-full bg-surface-hover text-faint" aria-hidden="true"><Icon :name="iconOf(s)" size="sm" /></span>
            <span class="flex min-w-0 flex-1 flex-col">
              <span class="truncate text-secondary">{{ s.device }}<template v-if="s.kind"> · {{ s.kind }}</template></span>
              <span class="truncate font-mono text-[length:var(--text-micro)] text-faint">{{ shortAddress(s.base) }}</span>
            </span>
            <span class="flex flex-none items-center gap-1 text-[length:var(--text-micro)] text-state-success"><Icon name="check" size="xs" />{{ FOUND_ADDED }}</span>
          </RouterLink>
          <button
            v-else type="button" :aria-label="foundUseLabel(s.device, s.base)" :title="foundSeenBy(s.heard)"
            :class="[TILE, 'border-hairline bg-surface hover:border-accent-brand hover:bg-surface-hover']" data-test="source-found-use" @click="emit('pick', s)"
          >
            <span class="flex size-9 flex-none items-center justify-center rounded-full bg-surface-hover text-secondary group-hover:text-primary" aria-hidden="true"><Icon :name="iconOf(s)" size="sm" /></span>
            <span class="flex min-w-0 flex-1 flex-col">
              <span class="truncate font-semibold text-primary" data-test="source-found-device">{{ s.device }}</span>
              <span :class="['truncate text-[length:var(--text-small)]', s.kind ? 'text-secondary' : 'text-muted']" data-test="source-found-kind">{{ s.kind ? foundUsually(s.kind) : FOUND_WEB_SERVICE }}</span>
              <span class="truncate font-mono text-[length:var(--text-micro)] text-faint" data-test="source-found-address">{{ shortAddress(s.base) }}</span>
            </span>
            <span class="flex-none text-[length:var(--text-small)] font-medium text-accent-info-text opacity-70 transition-opacity duration-fast group-hover:opacity-100 group-focus-visible:opacity-100 max-sm:sr-only" aria-hidden="true">{{ FOUND_USE }} →</span>
          </button>
        </li>
      </TransitionGroup>
      <BaseButton
        v-if="!filter && filtered.length > FIRST" variant="ghost" size="sm" class-name="self-start max-sm:!h-11" :aria-expanded="all" data-test="source-found-more" @click="all = !all"
      >{{ all ? FOUND_SHOW_FEWER : foundShowAll(filtered.length) }}</BaseButton>
    </template>
  </section>
</template>
