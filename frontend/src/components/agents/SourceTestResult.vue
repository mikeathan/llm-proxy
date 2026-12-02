<script setup lang="ts">
import StatusTag from "../common/display/StatusTag.vue"
import { SOURCE_SAMPLE, SOURCE_TEST_OK } from "../../constants/panels"
import type { SourceTestAnswer } from "../../types/panels"

// What one test of a source read: the values it picked out (or why it could not read), and the start of the answer so the owner can find a
// path. All of it is the address's own text, shown as text.
defineProps<{ test: SourceTestAnswer }>()
const show = (v: unknown): string => (typeof v === "string" ? v : JSON.stringify(v))
</script>

<template>
  <div role="status" class="flex flex-col gap-2" data-test="source-test">
    <p class="m-0 flex flex-wrap items-center gap-2 text-[length:var(--text-small)]">
      <StatusTag :state="test.ok ? 'success' : 'error'" :label="test.ok ? 'Read' : 'Failed'" />
      <span class="text-secondary break-words">{{ test.ok ? SOURCE_TEST_OK : test.problem }}</span>
    </p>
    <dl v-if="test.values?.length" class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
      <template v-for="v in test.values" :key="v.label">
        <dt class="text-muted">{{ v.label }}</dt>
        <dd class="m-0 break-words font-mono" :class="v.missing ? 'text-state-error' : 'text-primary'">{{ v.missing ? "not found" : show(v.value) }}<template v-if="v.unit && !v.missing"> {{ v.unit }}</template></dd>
      </template>
    </dl>
    <details v-if="test.sample" class="rounded-[var(--radius-md)] bg-canvas px-3 py-2">
      <summary class="cursor-pointer text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_SAMPLE }}</summary>
      <pre class="m-0 mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words font-mono text-[length:var(--text-small)] text-primary">{{ test.sample }}</pre>
    </details>
  </div>
</template>
