<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SourceFoundServices from "./SourceFoundServices.vue"
import { groupPresets } from "../../domain/sources"
import {
  SOURCE_ANY_ABOUT, SOURCE_ANY_TITLE, SOURCE_ANY_USE, SOURCE_CANCEL, SOURCE_PANELS_ONLY_TAG, SOURCE_PRESETS_HINT, SOURCE_PRESETS_LABEL, sourcePresetUse,
} from "../../constants/panels"
import type { FoundService } from "../../types/panels"
import type { HttpSource, SourcePreset } from "../../types/panels"

// The first step of a new source (ADR-0146): the known services under their category headings, and any service typed in by hand. Picking a known
// service fills the form; the owner still pastes the key, tests and saves. The form appears only after a choice, so the two never crowd one screen.
// The web services found on the owner's network come first (SourceFoundServices): picking one fills the address and looks for its endpoints.
const props = defineProps<{ presets: SourcePreset[]; sources?: readonly HttpSource[] }>()
const emit = defineEmits<{ (e: "pick", preset: SourcePreset): void; (e: "found", service: FoundService): void; (e: "any"): void; (e: "cancel"): void }>()
const groups = computed(() => groupPresets(props.presets))
const TILE = "flex min-w-0 flex-col gap-3 rounded-[var(--radius-md)] border border-hairline bg-surface p-3"
</script>

<template>
  <section class="flex flex-col gap-5" data-test="source-presets" aria-labelledby="source-presets-heading">
    <SourceFoundServices :sources="sources ?? []" @pick="emit('found', $event)" />

    <div v-if="groups.length" class="flex flex-col gap-0.5">
      <h4 id="source-presets-heading" class="m-0 text-[length:var(--text-body)] font-semibold text-primary">{{ SOURCE_PRESETS_LABEL }}</h4>
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ SOURCE_PRESETS_HINT }}</p>
    </div>

    <section v-for="g in groups" :key="g.id" class="flex flex-col gap-2" :aria-labelledby="`source-presets-${g.id}`" data-test="source-preset-group">
      <h5 :id="`source-presets-${g.id}`" class="m-0 text-[length:var(--text-micro)] font-semibold uppercase tracking-wide text-faint">{{ g.label }}</h5>
      <ul class="m-0 grid list-none gap-2 p-0 sm:grid-cols-2 xl:grid-cols-3">
        <li v-for="p in g.items" :key="p.id" :class="TILE" data-test="source-preset">
          <div class="flex min-w-0 flex-1 flex-col gap-1">
            <span class="flex flex-wrap items-center gap-2">
              <span class="truncate font-semibold text-primary">{{ p.title }}</span>
              <span v-if="p.entry.panels_only" class="rounded-[var(--radius-sm)] bg-surface-raised px-1.5 text-[length:var(--text-micro)] text-muted">{{ SOURCE_PANELS_ONLY_TAG }}</span>
            </span>
            <span class="text-[length:var(--text-small)] text-muted">{{ p.about }}</span>
            <span class="truncate font-mono text-[length:var(--text-micro)] text-faint">{{ p.entry.host }}</span>
          </div>
          <BaseButton variant="secondary" size="sm" class-name="self-start max-sm:!h-11" :aria-label="sourcePresetUse(p.title)" data-test="source-preset-use" @click="emit('pick', p)">{{ sourcePresetUse(p.title) }}</BaseButton>
        </li>
      </ul>
    </section>

    <div :class="[TILE, 'border-dashed sm:flex-row sm:items-center sm:justify-between']" data-test="source-any-tile">
      <div class="flex min-w-0 flex-col gap-1">
        <span class="font-semibold text-primary">{{ SOURCE_ANY_TITLE }}</span>
        <span class="text-[length:var(--text-small)] text-muted">{{ SOURCE_ANY_ABOUT }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" class-name="flex-none self-start sm:self-center max-sm:!h-11" data-test="source-any" @click="emit('any')">{{ SOURCE_ANY_USE }}</BaseButton>
    </div>

    <BaseButton variant="ghost" size="sm" class-name="self-start max-sm:!h-11" data-test="source-chooser-cancel" @click="emit('cancel')">{{ SOURCE_CANCEL }}</BaseButton>
  </section>
</template>
