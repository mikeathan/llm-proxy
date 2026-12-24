<script setup lang="ts">
import { computed } from "vue";
import BaseButton from "../common/buttons/BaseButton.vue";
import FactChip from "../common/display/FactChip.vue";
import InfoTip from "../common/display/InfoTip.vue";
import StatusTag from "../common/display/StatusTag.vue";
import Icon from "../icons/Icon.vue";
import { isLocalModel, modelChips, modelPlace, modelStatus } from "../../domain/models";
import { formatElapsedSeconds, formatRelativeTime, isRecorded } from "../../utils/format/time";
import type { ActiveModel, Model } from "../../types/model";

// One model as a card on the Models page, barely tinted by where it runs, which its picture and words say too: its state, what it is, and for the running model how long it has run and when it last
// answered. Start / Stop for a local model (one runs at a time: the page asks before it stops the running one), Edit opens the side panel.

const props = defineProps<{
  model: Model;
  providerLabel: string;
  role: string | null;
  /** The loaded local model, when it is this one. */
  active?: ActiveModel;
}>();
const emit = defineEmits<{ (e: "start"): void; (e: "stop"): void; (e: "edit"): void }>();

const MS_PER_SECOND = 1000;
const SMALL_WINDOW_NOTE =
  "Small context window: chats get the core tools only (files, search, fetch, memory), and automations may fail as too large. For every tool, start it with --ctx-size 16384 or more and keep the default output cap.";
const status = computed(() => modelStatus(props.model));
const place = computed(() => modelPlace(props.model, props.providerLabel));
const chips = computed(() => modelChips(props.model));
const local = computed(() => isLocalModel(props.model));
const live = computed(() => {
  const a = props.active;
  if (!a) return "";
  const parts = [a.ready ? "ready" : "loading"];
  if (isRecorded(a.started_at)) parts.push(`up ${formatElapsedSeconds((Date.now() - Date.parse(a.started_at)) / MS_PER_SECOND)}`);
  if (isRecorded(a.last_used_at)) parts.push(`last call ${formatRelativeTime(a.last_used_at)}`);
  return parts.join(" · ");
});
</script>

<template>
  <article
    :class="['flex min-w-0 flex-col gap-2 rounded-[var(--radius-md)] border p-3.5', place.surface, model.active ? 'border-state-success' : 'border-hairline']"
    :data-model="model.name"
    :data-place="place.id"
  >
    <div class="flex min-w-0 items-start gap-2.5">
      <span :class="['grid size-9 flex-none place-items-center rounded-[var(--radius-md)]', place.mark]"><Icon :name="place.icon" size="sm" /></span>
      <div class="min-w-0 flex-1">
        <h3 class="m-0 break-words text-[length:var(--text-body)] font-semibold leading-5 text-primary">{{ model.name }}</h3>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ place.label }}</p>
      </div>
    </div>
    <!-- The state and the role stand with the facts, so a long name has the card's whole width. -->
    <div v-if="model.active || role || chips.length || model.small_window" class="flex flex-wrap items-center gap-1.5">
      <StatusTag v-if="model.active" v-bind="status" />
      <StatusTag v-if="role" state="neutral" :label="role" />
      <FactChip v-for="c in chips" :key="c.label" v-bind="c" />
      <span v-if="model.small_window" class="inline-flex items-center" data-test="small-window"><FactChip label="Small window" tone="warn" /><InfoTip label="What a small window means" :text="SMALL_WINDOW_NOTE" /></span>
    </div>
    <p v-if="live" class="m-0 font-mono text-[length:var(--text-small)] text-secondary" data-test="live">{{ live }}</p>
    <div class="mt-auto flex flex-wrap gap-2 pt-1">
      <template v-if="local">
        <BaseButton v-if="model.active" variant="secondary" size="sm" icon="stop" @click="emit('stop')">Stop<span class="sr-only">{{ " " + model.name }}</span></BaseButton>
        <BaseButton v-else variant="secondary" size="sm" icon="play" @click="emit('start')">Start<span class="sr-only">{{ " " + model.name }}</span></BaseButton>
      </template>
      <BaseButton variant="ghost" size="sm" icon="edit" @click="emit('edit')">Edit<span class="sr-only">{{ " " + model.name }}</span></BaseButton>
    </div>
  </article>
</template>
