<script setup lang="ts">
import { computed } from "vue"
import DataTable from "../common/display/DataTable.vue"
import { LAB_MODELS, LAB_MODELS_ABOUT, LAB_MODELS_COLUMNS, LAB_MODELS_NOTE, LAB_MODEL_UNKNOWN, LAB_NO_COUNT, labAbout, labBuilds, labUncounted } from "../../constants/lab"
import { formatShortCount } from "../../utils/format/units"
import type { LabModelTotal } from "../../types/lab"
import type { DataTableColumn } from "../../types/ui"

// Which models wrote the experiments that are kept, and how many tokens each took. A build nothing is known of is said to have no count, never shown as 0.
const props = defineProps<{ models: LabModelTotal[] }>()

const count = (tokens: number, m: LabModelTotal) => (m.uncounted === m.builds ? LAB_NO_COUNT : labAbout(formatShortCount(tokens), m.estimated))
const columns: DataTableColumn<LabModelTotal>[] = [
  { key: "model", label: LAB_MODELS_COLUMNS.model, value: (m) => m.model || LAB_MODEL_UNKNOWN },
  { key: "builds", label: LAB_MODELS_COLUMNS.builds, numeric: true, value: (m) => labBuilds(m.builds, m.failed) },
  { key: "in", label: LAB_MODELS_COLUMNS.in, numeric: true, value: (m) => count(m.prompt_tokens, m) },
  { key: "out", label: LAB_MODELS_COLUMNS.out, numeric: true, value: (m) => count(m.completion_tokens, m) },
]
const note = computed(() => {
  const uncounted = props.models.reduce((n, m) => n + m.uncounted, 0)
  return [LAB_MODELS_NOTE, props.models.some((m) => m.estimated) && LAB_MODELS_ABOUT, uncounted > 0 && labUncounted(uncounted)].filter(Boolean).join(" ")
})
</script>

<template>
  <section class="mx-auto flex w-full max-w-[860px] flex-col gap-2 p-4 pt-0" :aria-label="LAB_MODELS" data-test="lab-models">
    <h3 class="m-0 text-[length:var(--text-small)] font-medium text-muted">{{ LAB_MODELS }}</h3>
    <DataTable :columns="columns" :rows="models" :row-key="(m) => m.model" :caption="LAB_MODELS" />
    <p class="m-0 text-[length:var(--text-small)] text-muted">{{ note }}</p>
  </section>
</template>
