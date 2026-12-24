<script setup lang="ts">
import { computed } from "vue";
import StatusTag from "../../common/display/StatusTag.vue";
import Icon from "../../icons/Icon.vue";
import FactChip from "../../common/display/FactChip.vue";
import { hubFacts, nameOf, ownerOf } from "../../../domain/modelHub";
import { formatAbsoluteTime, formatRelativeTime } from "../../../utils/format/time";
import { formatTokenCount } from "../../../utils/format/units";
import type { HubModel, ModelMemory } from "../../../types/modelHub";

// One model of the search results; the whole row opens it.
const props = defineProps<{ model: HubModel; memory?: ModelMemory; here?: boolean }>();
const emit = defineEmits<{ (e: "open", id: string): void }>();
const facts = computed(() => hubFacts(props.model, props.memory));
</script>

<template>
  <li>
    <button
      type="button"
      :data-model="model.id"
      class="flex min-h-14 w-full flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2.5 text-left hover:bg-surface-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus-ring sm:grid sm:grid-cols-[minmax(0,1fr)_132px_104px_16px]"
      @click="emit('open', model.id)"
    >
      <span class="min-w-0 max-sm:basis-full">
        <span class="block break-words font-medium text-primary">{{ nameOf(model.id) }}</span>
        <span class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[length:var(--text-small)] text-muted">
          {{ ownerOf(model.id) }}
          <StatusTag v-if="here" state="success" label="On this computer" />
          <StatusTag v-if="model.gated" state="warning" label="Asks for terms" />
        </span>
        <span v-if="facts.length" class="mt-1.5 flex flex-wrap gap-1.5" data-test="hub-facts"><FactChip v-for="f in facts" :key="f.label" v-bind="f" /></span>
      </span>
      <span class="text-[length:var(--text-small)] tabular-nums text-muted">{{ formatTokenCount(model.downloads) }} downloads</span>
      <span class="text-[length:var(--text-small)] text-muted" :title="formatAbsoluteTime(model.updated_at)">{{ formatRelativeTime(model.updated_at) }}</span>
      <Icon name="chevron-right" size="xs" class-name="text-faint max-sm:hidden" />
    </button>
  </li>
</template>
