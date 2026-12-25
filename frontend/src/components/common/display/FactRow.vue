<script setup lang="ts">
// One fact of a FactList. The pair is one block on a phone, so a value stays nearer to its own label than to the next one.
defineProps<{ label: string }>()
defineSlots<{ default(): unknown }>()
</script>

<template>
  <div class="flex min-w-0 flex-col gap-0.5 sm:contents">
    <dt class="text-muted">{{ label }}</dt>
    <dd class="m-0 min-w-0 text-primary [overflow-wrap:anywhere]"><slot /></dd>
  </div>
</template>
