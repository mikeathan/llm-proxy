<script setup lang="ts">
import type { PanelChoiceView } from "../../types/panels"

// The lists of a panel's card (ADR-0162): picking an option reads the panel again with it. The values behind the words stay on the server.
const props = defineProps<{ choices: PanelChoiceView[]; picks: readonly number[]; busy?: boolean }>()
const emit = defineEmits<{ pick: [picks: number[]] }>()
const at = (i: number) => props.picks[i] ?? props.choices[i]?.at ?? 0
const choose = (i: number, e: Event) => emit("pick", props.choices.map((_, k) => (k === i ? (e.target as HTMLSelectElement).selectedIndex : at(k))))
</script>

<template>
  <div class="flex flex-wrap items-center gap-x-3 gap-y-2" :aria-busy="busy" data-test="panel-choices">
    <label v-for="(c, i) in choices" :key="i" class="flex min-w-0 max-w-full items-center gap-2 text-[length:var(--text-small)] text-secondary">
      <span class="flex-none">{{ c.label }}</span>
      <select class="form-control w-auto min-w-0 max-sm:min-h-11" data-test="panel-choice" @change="choose(i, $event)">
        <option v-for="(o, k) in c.options" :key="k" :selected="k === at(i)">{{ o }}</option>
      </select>
    </label>
  </div>
</template>
