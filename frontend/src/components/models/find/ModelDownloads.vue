<script setup lang="ts">
import { computed } from "vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import Callout from "../../common/feedback/Callout.vue";
import ModelDownloadList from "./ModelDownloadList.vue";
import { useModelDownloads } from "../../../composables/models/useModelDownloads";
import { useDownloadSpeed } from "../../../composables/models/useDownloadSpeed";
import type { DownloadedModelFile } from "../../../types/modelHub";
import type { Model } from "../../../types/model";

// The downloads as a section of a page (Find models, This computer): nothing at all while there are none, unless the list could not be read.
const props = defineProps<{ models: readonly Model[] }>();
const emit = defineEmits<{ (e: "add", file: DownloadedModelFile): void }>();

const { downloads, error, refresh, busyIds, pause, resume, remove, pauseAll, resumeAll, clearFinished, deleteFile, fileOf } = useModelDownloads();
const { speed, saving, setGentle } = useDownloadSpeed();
const addedPaths = computed(() => new Set(props.models.map((m) => m.resolved_path).filter((p): p is string => !!p)));

async function add(id: string) {
  const file = await fileOf(id);
  if (file) emit("add", file);
}
</script>

<template>
  <Callout v-if="error" tone="warning" title="The downloads could not be read" data-test="downloads-error">
    {{ error }} They go on in the server.
    <template #actions><BaseButton variant="secondary" size="sm" icon="refresh" @click="refresh">Try again</BaseButton></template>
  </Callout>
  <ModelDownloadList :downloads="downloads" :busy-ids="busyIds" :added-paths="addedPaths" :speed="speed" :saving-speed="saving" @set-gentle="setGentle" @pause="pause" @resume="resume" @remove="remove" @add="add" @delete-file="deleteFile" @pause-all="pauseAll" @resume-all="resumeAll" @clear-finished="clearFinished" />
</template>
