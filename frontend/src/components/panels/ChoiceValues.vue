<script setup lang="ts">
import { choiceLines } from "../../domain/panelChoices"
import { choiceSets } from "../../constants/panels"
import type { PanelChoice } from "../../types/panels"

// Every value a list may send, for the owner to read before saving approves them all.
defineProps<{ choices: PanelChoice[] }>()
</script>

<template>
  <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]" data-test="choice-values">
    <li v-for="c in choices" :key="c.name">
      <span class="text-primary break-words">{{ c.label }}</span> <span class="text-muted">{{ choiceSets(c.name) }}</span>
      <ul class="m-0 flex list-none flex-col p-0 pl-3">
        <li v-for="o in choiceLines(c)" :key="o.label" class="flex flex-wrap gap-x-2">
          <span class="text-secondary break-words">{{ o.label }}</span>
          <span v-if="o.value !== o.label" class="font-mono text-muted break-all">{{ o.value }}</span>
        </li>
      </ul>
    </li>
  </ul>
</template>
