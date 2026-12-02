<script setup lang="ts">
import { computed } from "vue"
import { childPath, nameableKey } from "../../domain/sources"

// The answer of a source test, drawn as a tree the owner picks values from: a click on a value adds it with its path. Every key and value is
// the address's own text, shown as text. A key the path grammar cannot name is shown but not offered; long lists show their first items.
const props = withDefaults(defineProps<{ value: unknown; path?: string; name?: string | number; depth?: number }>(), { path: "", name: undefined, depth: 0 })
const emit = defineEmits<{ pick: [path: string] }>()

const MAX_DEPTH = 8
const MAX_ITEMS = 20
const MAX_TEXT = 80

const isList = computed(() => Array.isArray(props.value))
const isObject = computed(() => typeof props.value === "object" && props.value !== null && !isList.value)
const children = computed<{ key: string | number; value: unknown; path: string; nameable: boolean }[]>(() => {
  if (isList.value) return (props.value as unknown[]).slice(0, MAX_ITEMS).map((v, i) => ({ key: i, value: v, path: childPath(props.path, i), nameable: true }))
  if (!isObject.value) return []
  return Object.entries(props.value as Record<string, unknown>).map(([k, v]) => ({ key: k, value: v, path: childPath(props.path, k), nameable: nameableKey(k) }))
})
const hidden = computed(() => (isList.value ? Math.max((props.value as unknown[]).length - MAX_ITEMS, 0) : 0))
const leafText = computed(() => {
  const text = typeof props.value === "string" ? `"${props.value}"` : JSON.stringify(props.value)
  return text.length > MAX_TEXT ? text.slice(0, MAX_TEXT - 1) + "…" : text
})
const label = computed(() => (typeof props.name === "number" ? `[${props.name}]` : props.name))
</script>

<template>
  <div class="answer-tree font-mono text-[length:var(--text-small)]" data-test="answer-tree">
    <template v-if="isObject || isList">
      <details :open="depth < 2">
        <summary class="cursor-pointer text-secondary">
          <span v-if="label !== undefined" class="text-primary">{{ label }}</span>
          <span class="text-faint"> {{ isList ? `list of ${(value as unknown[]).length}` : "{…}" }}</span>
        </summary>
        <div v-if="depth < MAX_DEPTH" class="ml-3 border-l border-hairline pl-2">
          <template v-for="c in children" :key="c.key">
            <AnswerTree v-if="c.nameable" :value="c.value" :path="c.path" :name="c.key" :depth="depth + 1" @pick="emit('pick', $event)" />
            <p v-else class="m-0 text-faint">{{ c.key }} (cannot be picked)</p>
          </template>
          <p v-if="hidden" class="m-0 text-faint">and {{ hidden }} more</p>
        </div>
      </details>
    </template>
    <button
      v-else type="button" class="flex w-full min-h-8 items-baseline gap-2 rounded-[var(--radius-sm)] px-1 text-left hover:bg-surface-active focus-visible:outline-none focus-visible:ring-2"
      :aria-label="`Pick ${path}`" data-test="answer-leaf" @click="emit('pick', path)"
    >
      <span v-if="label !== undefined" class="text-primary">{{ label }}</span>
      <span class="text-secondary break-all">{{ leafText }}</span>
      <span class="ml-auto text-accent-info-text">+ pick</span>
    </button>
  </div>
</template>
