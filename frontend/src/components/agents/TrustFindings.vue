<script setup lang="ts">
import { computed } from "vue"
import { TRUST_NOTE_TITLE, TRUST_TITLE } from "../../constants/agentHousekeeping"
import type { TrustFinding } from "../../types/agentHousekeeping"

// What the trust check found about an address or a description, in the check's own fixed words. Warnings first; notes are only for information.
const props = defineProps<{ findings?: TrustFinding[] }>()
const warns = computed(() => (props.findings ?? []).filter((f) => f.level === "warn"))
const notes = computed(() => (props.findings ?? []).filter((f) => f.level !== "warn"))
</script>

<template>
  <div v-if="warns.length || notes.length" class="flex flex-col gap-1.5" data-test="trust-findings">
    <div v-if="warns.length" class="border-l-2 border-state-running bg-state-running/[0.08] px-3 py-2" data-level="warn">
      <p class="m-0 text-[length:var(--text-small)] font-semibold text-state-running">{{ TRUST_TITLE }}</p>
      <ul class="m-0 list-disc pl-4 text-[length:var(--text-small)] text-secondary"><li v-for="f in warns" :key="f.text">{{ f.text }}</li></ul>
    </div>
    <div v-if="notes.length" class="border-l-2 border-accent-info bg-accent-info/[0.08] px-3 py-2" data-level="note">
      <p class="m-0 text-[length:var(--text-small)] font-semibold text-accent-info-text">{{ TRUST_NOTE_TITLE }}</p>
      <ul class="m-0 list-disc pl-4 text-[length:var(--text-small)] text-secondary"><li v-for="f in notes" :key="f.text">{{ f.text }}</li></ul>
    </div>
  </div>
</template>
