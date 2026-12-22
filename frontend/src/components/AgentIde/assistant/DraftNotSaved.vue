<script setup lang="ts">
import { DRAFT_NOT_ADDED } from "../../../constants/drafts"

// Right above the button that saves a draft: that it is not saved, and how long it is kept. The card's label says the first too, but on a long card it has
// scrolled away by the time the owner reaches the button.
defineProps<{ kept: string }>()
</script>

<template>
  <p class="m-0 flex flex-wrap items-baseline gap-x-2 border-t border-hairline pt-2 text-[length:var(--text-small)] text-secondary" data-test="draft-not-saved">
    <strong class="font-semibold text-state-running">{{ DRAFT_NOT_ADDED }}</strong><span v-if="kept">{{ kept }}</span>
  </p>
</template>
