<script setup lang="ts">
import { computed } from "vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import Meter from "../../common/display/Meter.vue";
import StatusTag from "../../common/display/StatusTag.vue";
import ToggleField from "../../common/forms/ToggleField.vue";
import Panel from "../../common/layout/Panel.vue";
import { ALL } from "../../../composables/models/useModelDownloads";
import { useConfirm } from "../../../composables/ui/useConfirm";
import { canResume, downloadPercent, downloadTitle, downloadWords, isUnfinished, ownerOf } from "../../../domain/modelHub";
import { formatBytes } from "../../../utils/format/formatters";
import type { DownloadSpeed, ModelDownload } from "../../../types/modelHub";

// The model downloads: how far each is, and what can be done with it. A finished one is added to the models from here. Deleting what an
// unfinished one has fetched, or a finished model's file, asks first; taking a finished one off the list never touches its file.

const props = defineProps<{ downloads: readonly ModelDownload[]; busyIds: ReadonlySet<string>; addedPaths: ReadonlySet<string>; speed?: DownloadSpeed | null; savingSpeed?: boolean }>();
const emit = defineEmits<{
  (e: "pause", id: string): void;
  (e: "resume", id: string): void;
  (e: "remove", id: string): void;
  (e: "add", id: string): void;
  (e: "delete-file", id: string): void;
  (e: "pause-all"): void;
  (e: "resume-all"): void;
  (e: "clear-finished"): void;
  (e: "set-gentle", gentle: boolean): void;
}>();

const { confirm } = useConfirm();
// "All" is offered only where it saves presses.
const running = computed(() => props.downloads.filter(isUnfinished).length);
const resumable = computed(() => props.downloads.filter(canResume).length);
// The speed matters while something is still to come.
const toCome = computed(() => props.downloads.some((d) => d.state !== "done"));
const finished = computed(() => props.downloads.filter((d) => d.state === "done").length);
const allWait = computed(() => props.busyIds.has(ALL));
const meterState = (d: ModelDownload) => (d.state === "failed" ? "error" : d.state === "stopped" ? "info" : "running");
const waiting = (d: ModelDownload) => props.busyIds.has(d.id);

async function remove(d: ModelDownload) {
  const nothingToLose = d.state === "done" || d.held_bytes === 0;
  const sure =
    nothingToLose ||
    (await confirm({
      title: `Cancel ${downloadTitle(d)}?`,
      message: "What has arrived so far is deleted. Pause keeps it.",
      type: "warning",
      confirmText: "Cancel download",
      cancelText: "Keep it",
    }));
  if (sure) emit("remove", d.id);
}

async function deleteFile(d: ModelDownload) {
  const sure = await confirm({
    title: `Delete ${downloadTitle(d)}?`,
    message: `The model's file is deleted from the model folder and frees ${formatBytes(d.size_bytes)}. You can download it again.`,
    type: "error",
    confirmText: "Delete file",
    cancelText: "Keep it",
  });
  if (sure) emit("delete-file", d.id);
}
</script>

<template>
  <Panel v-if="downloads.length" title="Downloads" flush>
    <template v-if="running > 1 || resumable > 1 || finished" #actions>
      <BaseButton v-if="running > 1" variant="ghost" size="sm" icon="pause" :disabled="allWait" @click="emit('pause-all')">Pause all</BaseButton>
      <BaseButton v-if="resumable > 1" variant="ghost" size="sm" icon="play" :disabled="allWait" @click="emit('resume-all')">Resume all</BaseButton>
      <BaseButton v-if="finished" variant="ghost" size="sm" :disabled="allWait" @click="emit('clear-finished')">Clear finished</BaseButton>
    </template>
    <ul class="m-0 list-none divide-y divide-hairline/60 p-0" data-test="model-downloads">
      <li v-for="d in downloads" :key="d.id" :data-download="d.id" class="flex flex-col gap-2 px-4 py-3">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
          <div class="min-w-0 flex-1 basis-56">
            <p class="m-0 break-words font-medium text-primary">{{ downloadTitle(d) }}</p>
            <p class="m-0 truncate text-[length:var(--text-small)] text-muted" :title="d.path">{{ d.state === "done" ? d.path : `from ${ownerOf(d.repo)}` }}</p>
          </div>
          <div class="flex flex-none items-center gap-1">
            <template v-if="d.state === 'done'">
              <StatusTag v-if="d.helper" state="success" label="Saved" />
              <StatusTag v-else-if="addedPaths.has(d.path)" state="success" label="Added" />
              <BaseButton v-else size="sm" icon="plus" @click="emit('add', d.id)">Add to my models<span class="sr-only">: {{ downloadTitle(d) }}</span></BaseButton>
            </template>
            <BaseButton v-else-if="isUnfinished(d)" variant="ghost" size="sm" icon="pause" :disabled="waiting(d)" @click="emit('pause', d.id)">Pause<span class="sr-only">{{ " " + downloadTitle(d) }}</span></BaseButton>
            <BaseButton v-else variant="secondary" size="sm" icon="play" :disabled="waiting(d)" @click="emit('resume', d.id)">Resume<span class="sr-only">{{ " " + downloadTitle(d) }}</span></BaseButton>
            <BaseButton
              v-if="d.state === 'done' && !addedPaths.has(d.path)"
              variant="ghost"
              size="sm"
              icon="trash"
              icon-only
              :label="`Delete the file of ${downloadTitle(d)}`"
              :disabled="waiting(d)"
              @click="deleteFile(d)"
            />
            <BaseButton
              variant="ghost"
              size="sm"
              icon="close"
              icon-only
              :label="d.state === 'done' ? `Take ${downloadTitle(d)} off this list (the file stays)` : `Cancel ${downloadTitle(d)}`"
              :disabled="waiting(d)"
              @click="remove(d)"
            />
          </div>
        </div>
        <Meter v-if="d.state !== 'done'" :label="`${downloadPercent(d)}%`" :value="downloadPercent(d)" :state="meterState(d)" :text="downloadWords(d)" />
        <p v-if="d.reason" :class="['m-0 text-[length:var(--text-small)]', d.state === 'failed' ? 'text-state-error' : 'text-muted']">{{ d.reason }}</p>
      </li>
    </ul>
    <div v-if="speed && toCome" class="border-t border-hairline/60 px-4 py-2" data-test="download-speed">
      <ToggleField
        :model-value="speed.gentle"
        label="Leave room for other devices"
        :hint="`Up to ${formatBytes(speed.gentle_bytes_per_second)}/s`"
        details="A download at full speed can fill the network, and then this app and other devices answer slowly. Switch this off to download as fast as the connection allows."
        :disabled="savingSpeed"
        @update:model-value="emit('set-gentle', $event)"
      />
    </div>
  </Panel>
</template>
