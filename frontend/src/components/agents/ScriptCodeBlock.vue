<script setup lang="ts">
import CopyButton from "../common/display/CopyButton.vue"

// A script's code as text, with a copy icon in the corner. Only the code view has the icon: a script is something the owner may want to run or
// keep elsewhere, and nothing here edits it. `testId` keeps each place's own test hook.
defineProps<{ code: string; testId?: string }>()
</script>

<template>
  <div class="relative min-w-0">
    <pre class="m-0 max-h-60 overflow-auto whitespace-pre-wrap break-words rounded-[var(--radius-sm)] bg-surface-hover p-2 pr-10 font-mono text-[length:var(--text-small)] text-primary" :data-test="testId ?? 'script-code-text'">{{ code }}</pre>
    <CopyButton :text="code" title="Copy the script" class="absolute right-1 top-1" />
  </div>
</template>
