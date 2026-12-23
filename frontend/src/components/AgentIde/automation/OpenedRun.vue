<script setup lang="ts">
import BaseButton from "../../common/buttons/BaseButton.vue";
import ErrorState from "../../common/feedback/ErrorState.vue";
import LoadingState from "../../common/feedback/LoadingState.vue";
import HistoricalRunDetails from "./HistoricalRunDetails.vue";
import { useWholeRun } from "../../../composables/automation/useWholeRun";
import type { AutomationRun } from "../../../types/dispatcher";

// A run picked from a list: reads it whole, then shows its details. What the details emit goes to the page that opened it.
defineOptions({ inheritAttrs: false });
const props = defineProps<{ run: AutomationRun }>();
const { whole, error, reload } = useWholeRun(() => ({ id: props.run.id, workspace: props.run.workspace_id }));
</script>

<template>
  <ErrorState v-if="error" title="The run could not be read" :cause="error" next="It may have been deleted.">
    <template #action><BaseButton variant="secondary" icon="refresh" @click="reload">Retry</BaseButton></template>
  </ErrorState>
  <HistoricalRunDetails v-else-if="whole" v-bind="$attrs" :run="whole" />
  <LoadingState v-else label="Reading the run" />
</template>
