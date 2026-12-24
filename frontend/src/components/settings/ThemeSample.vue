<script setup lang="ts">
import { computed } from "vue"
import type { PresetId, ThemeTokens } from "../../types/theme"
import { SAMPLE } from "../../constants/appearance"
import { PRESETS } from "../../theme/presets"
import { tokenStyle } from "../../theme/themeDraft"
import BrandMark from "../layout/BrandMark.vue"
import StatusTag from "../common/display/StatusTag.vue"

// A small drawing of the app wearing a theme: its own preset block plus validated overrides only, so it shows a theme the page is not wearing (the editor's
// draft). It takes the height it is given. `compact` leaves the picture out, for a phone where it stays in sight above the fields.
const props = defineProps<{ preset: PresetId; overrides: ThemeTokens; label: string; compact?: boolean }>()
const style = computed(() => tokenStyle(props.overrides))
const light = computed(() => PRESETS[props.preset].scheme === "light")
</script>

<template>
  <div :data-theme="preset" :style="style" :class="['sample wash flex overflow-hidden rounded-[var(--radius-md)] border border-hairline text-primary', { 'sample--light': light }]" role="img" :aria-label="label">
    <div class="pane flex w-[15%] min-w-14 flex-none flex-col gap-3 p-3">
      <BrandMark class="h-5 w-5" />
      <i class="bar bar--on"></i><i class="bar"></i><i class="bar"></i><i class="bar"></i>
    </div>
    <div class="flex min-w-0 flex-1 flex-col gap-2 p-3 sm:gap-3 sm:p-5">
      <svg v-if="!compact" viewBox="0 0 110 50" preserveAspectRatio="xMidYMid slice" class="min-h-0 w-full flex-1 rounded-[var(--radius-sm)]">
        <rect width="38" height="50" class="night" />
        <rect x="38" width="72" height="50" class="day" />
        <circle cx="19" cy="21" r="5" class="moon" />
        <circle cx="76" cy="22" r="7" class="sun" />
        <path d="M0 50V37C22 30 40 41 62 36S96 31 110 36V50z" class="hill" />
      </svg>
      <span class="truncate text-[length:var(--text-body)] font-semibold sm:text-[length:var(--text-heading)]">{{ SAMPLE.headline }}</span>
      <span class="truncate text-[length:var(--text-small)] text-muted">{{ SAMPLE.line }}</span>
      <span class="flex gap-1.5">
        <StatusTag state="success" :label="SAMPLE.tags[0].label" /><StatusTag state="running" :label="SAMPLE.tags[1].label" /><StatusTag state="error" :label="SAMPLE.tags[2].label" />
      </span>
      <span class="flex gap-2 text-[length:var(--text-small)]">
        <span class="min-w-0 flex-1 rounded-[var(--radius-md)] border border-control px-2.5 py-1.5 text-muted">{{ SAMPLE.field }}</span>
        <span class="offset-brand rounded-[var(--radius-sm)] bg-text-primary px-3 py-1.5 font-mono font-medium text-inverse">{{ SAMPLE.button }}</span>
      </span>
    </div>
  </div>
</template>

<style scoped>
.sample {
  --night: color-mix(in srgb, rgb(var(--canvas)) 55%, rgb(var(--scrim)));
  --day: color-mix(in srgb, rgb(var(--accent-brand)) 14%, rgb(var(--surface-active)));
  --moon: rgb(var(--text-primary));
}
.sample--light {
  --night: color-mix(in srgb, rgb(var(--accent-brand)) 14%, rgb(var(--text-primary)));
  --moon: rgb(var(--canvas));
}
.night { fill: var(--night); }
.day { fill: var(--day); }
.moon { fill: var(--moon); }
.sun { fill: rgb(var(--accent-brand)); }
.hill { fill: rgb(var(--surface-active)); }
.bar { @apply h-1.5 w-full rounded-full; background: rgb(var(--text-faint) / 0.5); }
.bar--on { background: linear-gradient(90deg, rgb(var(--accent-brand)), rgb(var(--accent-blend))); }
</style>
