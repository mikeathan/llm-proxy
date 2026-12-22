<script setup lang="ts">
import { computed } from "vue";
import Callout from "../../common/feedback/Callout.vue";
import CopyButton from "../../common/display/CopyButton.vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import { folderProblem } from "../../../domain/modelHub";
import { toModels } from "../../../router/routes";
import type { ModelHubOverview } from "../../../types/modelHub";

// Why a download could not be saved, said before anyone picks one, with the way to fix it.
const props = defineProps<{ overview: ModelHubOverview | null }>();
const emit = defineEmits<{ (e: "recheck"): void }>();
const problem = computed(() => folderProblem(props.overview?.folder, props.overview?.account));
</script>

<template>
  <Callout v-if="problem" tone="warning" :title="problem.title" data-test="folder-problem">
    <p class="m-0 break-words">{{ problem.body }}</p>
    <p v-if="problem.command" class="m-0 mt-2 flex items-center gap-2">
      <code class="min-w-0 overflow-x-auto whitespace-nowrap bg-surface px-2 py-1 font-mono text-primary">{{ problem.command }}</code>
      <CopyButton :text="problem.command" title="Copy the command" />
    </p>
    <template #actions>
      <BaseButton class-name="max-sm:!h-11" variant="secondary" size="sm" icon="refresh" @click="emit('recheck')">Check again</BaseButton>
      <RouterLink v-if="!problem.command" :to="toModels('engine')" class="inline-flex min-h-[26px] items-center text-accent-info-text hover:underline">Set the folder on the Engine tab</RouterLink>
    </template>
  </Callout>
</template>
