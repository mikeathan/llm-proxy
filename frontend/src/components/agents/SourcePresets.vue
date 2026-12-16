<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import { SOURCE_PRESET_OR, SOURCE_PRESETS_HINT, SOURCE_PRESETS_LABEL, sourcePresetUse } from "../../constants/panels"
import type { SourcePreset } from "../../types/panels"

// Known services a new source can start from (ADR-0146): one tile each, with what it reads. Picking one fills the form; the owner still pastes
// the key, tests and saves. Shown only while the new form is blank, so nothing typed is ever overwritten.
defineProps<{ presets: SourcePreset[] }>()
const emit = defineEmits<{ (e: "pick", preset: SourcePreset): void }>()
</script>

<template>
  <section class="flex flex-col gap-2" data-test="source-presets" aria-labelledby="source-presets-heading">
    <div class="flex flex-col gap-0.5">
      <h4 id="source-presets-heading" class="m-0 text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_PRESETS_LABEL }}</h4>
      <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_PRESETS_HINT }}</p>
    </div>
    <ul class="m-0 grid list-none gap-2 p-0 sm:grid-cols-2">
      <li v-for="p in presets" :key="p.id" class="flex min-w-0 flex-col gap-2 rounded-[var(--radius-md)] border border-hairline bg-surface p-3" data-test="source-preset">
        <div class="flex min-w-0 flex-col gap-0.5">
          <span class="truncate font-semibold text-primary">{{ p.title }}</span>
          <span class="text-[length:var(--text-small)] text-muted">{{ p.about }}</span>
        </div>
        <BaseButton variant="secondary" size="sm" class-name="self-start max-sm:!h-11" :aria-label="sourcePresetUse(p.title)" data-test="source-preset-use" @click="emit('pick', p)">{{ sourcePresetUse(p.title) }}</BaseButton>
      </li>
    </ul>
    <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_PRESET_OR }}</p>
  </section>
</template>
