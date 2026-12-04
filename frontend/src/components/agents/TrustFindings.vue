<script setup lang="ts">
import { computed } from "vue"
import { TRUST_TITLE } from "../../constants/agentHousekeeping"
import type { TrustFinding } from "../../types/agentHousekeeping"

// What the trust check found about an address or a description, in the check's own fixed words. A warning is worth reading before saving, so it
// has its own block; a note is only for information, so it is a quiet line and not a box.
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
    <p v-for="f in notes" :key="f.text" class="m-0 text-[length:var(--text-small)] text-muted" data-level="note">{{ f.text }}</p>
  </div>
</template>
