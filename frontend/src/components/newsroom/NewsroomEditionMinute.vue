<script setup lang="ts">
import { MINUTE_TITLE } from "../../constants/newsroom"
import type { BriefMinuteLine } from "../../types/newsroom"

// The brief in a few lines before the brief itself, each a link to the place it speaks of. The lines are made by rule (utils/newsroom/minute.ts).
defineProps<{ lines: BriefMinuteLine[] }>()
</script>

<template>
  <section class="flex min-w-0 flex-col gap-1 border-l-2 border-accent-brand pl-4 print:break-inside-avoid" :aria-label="MINUTE_TITLE" data-test="minute">
    <h2 class="m-0 font-mono text-[length:var(--text-small)] font-semibold uppercase tracking-wider text-accent-brand">{{ MINUTE_TITLE }}</h2>
    <ul class="m-0 flex list-none flex-col p-0">
      <li v-for="l in lines" :key="l.key">
        <a :href="l.to" class="flex min-h-11 min-w-0 flex-col justify-center py-1 text-primary no-underline hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-0 sm:flex-row sm:items-baseline sm:justify-start sm:gap-3" :data-line="l.key">
          <span class="flex-none text-[length:var(--text-small)] text-faint sm:w-24">{{ l.label }}</span>
          <span class="min-w-0 break-words">{{ l.text }}</span>
        </a>
      </li>
    </ul>
  </section>
</template>
