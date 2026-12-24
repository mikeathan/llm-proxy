<script setup lang="ts">
import { computed, ref } from "vue";
import DataTable from "../common/display/DataTable.vue";
import Callout from "../common/feedback/Callout.vue";
import Disclosure from "../common/layout/Disclosure.vue";
import { useModelValues } from "../../composables/models/useModelValues";
import { decidedRows, defaultsLine, valuesSummary } from "../../domain/modelValues";
import { VALUES_CAPTION, VALUES_LOADING, VALUES_NO_DEFAULTS, VALUES_NOT_USED, VALUES_NOTHING_SET, VALUES_ORDER, VALUES_REST, VALUES_TITLE, VALUES_UNREAD } from "../../constants/modelTune";
import type { DataTableColumn } from "../../types/ui";
import type { ModelValueRow } from "../../types/modelTune";

// What the saved model runs with: each setting's value in force, who decides it, and what the sources that lost say.

const props = defineProps<{ model: string }>();

const COLUMNS: DataTableColumn<ModelValueRow>[] = [
  { key: "label", label: "Setting", value: (r) => r.label },
  { key: "value", label: "In force", value: (r) => r.value },
  { key: "from", label: "Set by", value: (r) => r.from },
  { key: "others", label: VALUES_NOT_USED, value: (r) => r.others },
];

const { values, error } = useModelValues(props.model);
const open = ref(false);
const rows = computed(() => (values.value ? decidedRows(values.value) : []));
const rest = computed(() => (values.value ? defaultsLine(values.value) : ""));
const summary = computed(() => {
  if (error.value) return VALUES_UNREAD;
  return values.value ? valuesSummary(values.value) || VALUES_NOTHING_SET : VALUES_LOADING;
});
</script>

<template>
  <Disclosure v-model:open="open" :title="VALUES_TITLE" :summary="summary" quiet framed data-test="model-values">
    <p v-if="error" role="alert" class="m-0 break-words text-[length:var(--text-small)] text-state-error">{{ VALUES_UNREAD }}: {{ error }}</p>
    <template v-else-if="values">
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ VALUES_ORDER }}</p>
      <Callout v-if="values.file_error" tone="warning" :title="values.file_error" data-test="file-error">What the file recommends is missing here.</Callout>
      <DataTable :columns="COLUMNS" :rows="rows" :row-key="(r: ModelValueRow) => r.setting" :caption="VALUES_CAPTION" :empty-title="VALUES_NOTHING_SET">
        <template #mobile-row="{ row }">
          <span class="flex justify-between gap-3 text-secondary"><span>{{ row.label }}</span><span class="text-right">{{ row.value }}</span></span>
          <span class="flex justify-between gap-3 text-[length:var(--text-small)] text-muted"><span class="flex-none">{{ row.from }}</span><span class="text-right">{{ VALUES_NOT_USED }}: {{ row.others }}</span></span>
        </template>
      </DataTable>
      <p v-if="rest" class="m-0 text-[length:var(--text-small)] text-muted"><span class="text-secondary">{{ VALUES_REST }}:</span> {{ rest }}</p>
      <p v-if="values.engine_error" class="m-0 break-words text-[length:var(--text-small)] text-muted" data-test="engine-error">{{ VALUES_NO_DEFAULTS }}: {{ values.engine_error }}</p>
    </template>
  </Disclosure>
</template>
