<script setup lang="ts">
import { computed } from "vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import StatusTag from "../../common/display/StatusTag.vue";
import { QUALITY_WORDS, canResume, downloadPercent, fitTag, isUnfinished } from "../../../domain/modelHub";
import ModelMemoryBar from "./ModelMemoryBar.vue";
import { formatBytes } from "../../../utils/format/formatters";
import type { HubChoice, ModelDownload, ModelMemory } from "../../../types/modelHub";

// One file (or split model) of a repository: its short name, what to expect of it, its size, whether it fits, and Download.
const props = defineProps<{ choice: HubChoice; memory?: ModelMemory; download?: ModelDownload; disabled?: boolean; busy?: boolean; added?: boolean }>();
const emit = defineEmits<{ (e: "download", choice: string): void; (e: "add", download: string): void }>();

const fit = computed(() => fitTag(props.choice.fit, props.memory));
const underway = computed(() => !!props.download && isUnfinished(props.download));
const resumable = computed(() => !!props.download && canResume(props.download));
const parts = computed(() => (props.choice.files.length > 1 ? `${props.choice.files.length} files` : ""));
</script>

<template>
  <li
    :data-choice="choice.id"
    class="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2.5 sm:grid sm:grid-cols-[minmax(0,1fr)_72px_116px_112px]"
  >
    <span class="min-w-0 max-sm:basis-full">
      <span class="flex flex-wrap items-center gap-2">
        <span class="break-all font-mono text-[length:var(--text-small)] font-medium text-primary" :title="choice.id">{{ choice.label }}</span>
        <StatusTag v-if="choice.recommended" state="success" label="Suggested" />
      </span>
      <span class="block text-[length:var(--text-small)] text-muted">{{ [choice.quality ? QUALITY_WORDS[choice.quality] : "", parts].filter(Boolean).join(" · ") }}</span>
      <ModelMemoryBar v-if="choice.need_bytes && memory?.shared_bytes" :need="choice.need_bytes" :memory="memory" :fit="choice.fit" class="mt-1.5 max-w-60" />
    </span>
    <span class="text-[length:var(--text-small)] tabular-nums text-secondary">{{ formatBytes(choice.size_bytes) }}</span>
    <span class="flex"><StatusTag v-if="fit" v-bind="fit" /></span>
    <span class="flex justify-end max-sm:ml-auto">
      <StatusTag v-if="added" state="success" label="Added" />
      <BaseButton v-else-if="download?.state === 'done' && !choice.helper" size="sm" icon="plus" @click="emit('add', download.id)">Add<span class="sr-only">{{ " " + choice.label }} to my models</span></BaseButton>
      <StatusTag v-else-if="choice.downloaded || download?.state === 'done'" state="success" label="Downloaded" />
      <StatusTag v-else-if="underway && download" state="running" :label="download.state === 'queued' ? 'Waiting' : `${downloadPercent(download)}%`" />
      <BaseButton
        v-else
        size="sm"
        :variant="choice.recommended ? 'primary' : 'secondary'"
        icon="arrow-down"
        :disabled="disabled || busy"
        @click="emit('download', choice.id)"
      >{{ resumable ? "Resume" : "Download" }}<span class="sr-only">{{ " " + choice.label }}</span></BaseButton>
    </span>
  </li>
</template>
