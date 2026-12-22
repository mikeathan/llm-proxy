<script setup lang="ts">
import { argsText } from "../../domain/panels"
import type { PanelPiece } from "../../types/panels"

// The exact calls a drafted panel or widget would make once saved, for the owner to read before approving them.
defineProps<{ pieces: PanelPiece[] }>()
const KIND_WORDS: Record<string, string> = { number: "Number", status: "Status", text: "Text", list: "List", table: "Table", chart: "Line chart", image: "Picture" }
</script>

<template>
  <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]">
    <li v-for="(p, i) in pieces" :key="i" class="flex flex-wrap gap-x-2">
      <span class="text-primary break-words">{{ p.title }}</span>
      <span class="text-muted">{{ KIND_WORDS[p.kind] ?? p.kind }} from</span>
      <span class="font-mono text-secondary break-all">{{ p.tool }}</span>
      <span v-if="argsText(p.args)" class="w-full font-mono text-muted break-all" data-test="panel-draft-args">with {{ argsText(p.args) }}</span>
    </li>
  </ul>
</template>
