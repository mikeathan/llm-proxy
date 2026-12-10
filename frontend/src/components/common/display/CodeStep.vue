<script setup lang="ts">
import CopyButton from './CopyButton.vue'

// A command or config to copy: a monospace block that wraps (a phone has no room to scroll sideways through a long
// command) with a copy button that is a full touch target. A block of only # comment lines has nothing to copy.
const props = defineProps<{ code: string; label?: string; copyTitle?: string }>()
const copyable = props.code.split('\n').some((line) => line.trim() !== '' && !line.trimStart().startsWith('#'))
</script>

<template>
  <div class="min-w-0 rounded-[var(--radius-sm)] border border-hairline bg-surface" data-test="code-step">
    <div v-if="label || copyable" class="flex items-center justify-between gap-2 border-b border-hairline/60 px-3 py-1">
      <span class="min-w-0 truncate text-[length:var(--text-micro)] text-muted">{{ label }}</span>
      <CopyButton v-if="copyable" :text="code" :title="copyTitle ?? 'Copy'" />
    </div>
    <pre class="m-0 overflow-x-auto whitespace-pre-wrap break-words p-3 font-mono text-[length:var(--text-small)] text-primary">{{ code }}</pre>
  </div>
</template>
