<script setup lang="ts">
// A list of facts, each a FactRow: a label and what it says. On a phone the label sits over its value, so a long value has the whole
// width; from `sm` the labels are a column as wide as the longest and the values line up beside it.
defineSlots<{ default(): unknown }>()
</script>

<template>
  <dl class="m-0 grid gap-x-6 gap-y-3 text-[length:var(--text-small)] sm:grid-cols-[max-content_minmax(0,1fr)] sm:gap-y-1.5">
    <slot />
  </dl>
</template>
