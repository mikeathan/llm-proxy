<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import { changeText } from "../../domain/modelTune"
import { formatPercent } from "../../utils/format/units"
import { TUNE_GOALS, TUNE_GOALS_NOTE, TUNE_GOALS_TITLE, TUNE_KEEP, TUNE_USE } from "../../constants/modelTune"
import type { TuneChoice } from "../../types/modelTune"

// What a full tune suggests: one entry for each set of arguments that is the best for a goal, so goals that agree are said once.
const props = defineProps<{ choices: TuneChoice[] }>()
const emit = defineEmits<{ (e: "use", args: string[]): void }>()

const ORDER = Object.keys(TUNE_GOALS)
const rank = (c: TuneChoice) => Math.min(...(c.option.goals ?? []).map((g) => ORDER.indexOf(g)))
const best = computed(() => props.choices.filter((c) => c.option.goals?.length).sort((a, b) => rank(a) - rank(b)))
const facts = ({ option }: TuneChoice) =>
  [`${option.passed} of ${option.asked} tasks right`, ...(option.faster > 0 ? [`about ${formatPercent(option.faster * 100)} less time`] : [])].join(", ")
</script>

<template>
  <section class="flex flex-col gap-2" :aria-label="TUNE_GOALS_TITLE" data-test="tune-goals">
    <MicroLabel>{{ TUNE_GOALS_TITLE }}</MicroLabel>
    <ul class="m-0 flex list-none flex-col gap-2 p-0">
      <li v-for="c in best" :key="c.number" class="flex flex-wrap items-start justify-between gap-3 rounded-[var(--radius-md)] border border-solid border-hairline p-3 text-[length:var(--text-small)]">
        <div class="flex min-w-0 flex-col gap-1">
          <span class="font-medium text-primary">{{ (c.option.goals ?? []).map((g) => TUNE_GOALS[g]).join(", ") }}</span>
          <span class="text-secondary">{{ facts(c) }}</span>
          <span v-for="change in c.current ? [] : (c.option.changes ?? [])" :key="change.setting" class="break-words text-secondary">{{ changeText(change) }}</span>
        </div>
        <span v-if="c.current" class="text-muted">{{ TUNE_KEEP }}</span>
        <BaseButton v-else size="sm" variant="secondary" data-test="goal-use" @click="emit('use', c.option.args)">{{ TUNE_USE }}</BaseButton>
      </li>
    </ul>
    <p class="m-0 text-[length:var(--text-small)] text-muted">{{ TUNE_GOALS_NOTE }}</p>
  </section>
</template>
