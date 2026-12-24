<script setup lang="ts">
import { computed, ref, watch } from "vue";
import ContextDrawer from "../../layout/ContextDrawer.vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import FactChip from "../../common/display/FactChip.vue";
import InfoTip from "../../common/display/InfoTip.vue";
import MicroLabel from "../../common/display/MicroLabel.vue";
import Callout from "../../common/feedback/Callout.vue";
import ErrorState from "../../common/feedback/ErrorState.vue";
import LoadingState from "../../common/feedback/LoadingState.vue";
import Disclosure from "../../common/layout/Disclosure.vue";
import HubAccountForm from "./HubAccountForm.vue";
import HubChoiceRow from "./HubChoiceRow.vue";
import ModelFolderNotice from "./ModelFolderNotice.vue";
import { choiceKey } from "../../../composables/models/useModelDownloads";
import { downloadOf, hubFacts, nameOf, otherTask, ownerOf } from "../../../domain/modelHub";
import { formatBytes } from "../../../utils/format/formatters";
import { formatRelativeTime } from "../../../utils/format/time";
import type { HubChoice, HubModelDetails, ModelDownload, ModelHubOverview } from "../../../types/modelHub";

// One model of Hugging Face as a side panel: what it is, and its files with the one that suits this computer marked.
const props = defineProps<{
  /** "owner/name" of the open model; null is closed. */
  id: string | null;
  details: HubModelDetails | null;
  error: string;
  overview: ModelHubOverview | null;
  downloads: readonly ModelDownload[];
  busyIds: ReadonlySet<string>;
  addedPaths: ReadonlySet<string>;
}>();
const emit = defineEmits<{ (e: "close"): void; (e: "retry"): void; (e: "recheck"): void; (e: "find-copies"): void; (e: "download", choice: string): void; (e: "add", download: string): void }>();

// A list this short is shown whole; a longer one starts with the suggested file and what is on this computer already.
const SHORT_LIST = 5;
const FIND_COPIES = "Find copies that need no account";
const helpersOpen = ref(false);
const othersOpen = ref(false);
const models = computed(() => props.details?.choices.filter((c) => !c.helper) ?? []);
const helpers = computed(() => props.details?.choices.filter((c) => c.helper) ?? []);
const blocked = computed(() => props.details?.access !== "open" || props.overview?.folder.state !== "ready");
const task = computed(() => (props.details ? otherTask(props.details) : ""));
const facts = computed(() => {
  const d = props.details;
  if (!d) return "";
  return [`by ${ownerOf(d.id)}`, d.license ? `licence ${d.license}` : "", `updated ${formatRelativeTime(d.updated_at)}`].filter(Boolean).join(" · ");
});
const chips = computed(() => (props.details ? hubFacts(props.details, props.overview?.memory) : []));
const memory = computed(() => (props.overview?.memory.shared_bytes ? props.overview.memory : null));
const free = computed(() => (props.overview?.folder.state === "ready" ? `${formatBytes(props.overview.folder.free_bytes)} free in ${props.overview.folder.path}.` : ""));
const downloadFor = (choice: HubChoice) => (props.id ? downloadOf(props.downloads, props.id, choice) : undefined);
const isAdded = (choice: HubChoice) => props.addedPaths.has(downloadFor(choice)?.path ?? "");
const isBusy = (choice: string) => !!props.id && props.busyIds.has(choiceKey(props.id, choice));
const rowOf = (c: HubChoice) => ({ choice: c, memory: props.overview?.memory, download: downloadFor(c), disabled: blocked.value, busy: isBusy(c.id), added: isAdded(c) });
const leads = (c: HubChoice) => !!c.recommended || !!c.downloaded || !!downloadFor(c);
const split = computed(() => models.value.length > SHORT_LIST && models.value.some(leads));
const first = computed(() => (split.value ? models.value.filter(leads) : models.value));
const others = computed(() => (split.value ? models.value.filter((c) => !leads(c)) : []));
watch(() => props.id, () => { helpersOpen.value = othersOpen.value = false; });
</script>

<template>
  <!-- Teleported to <body>, as the model editor is, so the header and the phone's tab bar do not cover it. -->
  <Teleport to="body">
    <ContextDrawer :open="!!id" :title="id ? nameOf(id) : ''" wide @update:open="(open: boolean) => !open && emit('close')">
      <ErrorState v-if="error" title="Could not open this model" :cause="error" next="Try again, or look for another model.">
        <template #action><BaseButton variant="secondary" icon="refresh" @click="emit('retry')">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="!details" label="Reading the model's files" />
      <div v-else class="flex flex-col gap-4" data-test="hub-model">
        <div class="flex flex-col gap-1 text-[length:var(--text-small)] text-muted">
          <div v-if="chips.length" class="mb-1 flex flex-wrap gap-1.5"><FactChip v-for="f in chips" :key="f.label" v-bind="f" /></div>
          <p class="m-0">{{ facts }}</p>
          <a :href="details.url" target="_blank" rel="noopener noreferrer" class="inline-flex min-h-8 items-center self-start text-accent-info-text hover:underline">Read about it on Hugging Face<span class="sr-only"> (opens in a new tab)</span></a>
        </div>

        <Callout v-if="details.access === 'terms'" tone="warning" title="Accept this model's terms first">
          Open its page on Hugging Face with your account and accept the terms there. Some publishers approve each request themselves, which can take a while. Another publisher's copy of the same model often has no terms.
          <template #actions>
            <BaseButton variant="secondary" size="sm" icon="search" @click="emit('find-copies')">{{ FIND_COPIES }}</BaseButton>
            <BaseButton variant="secondary" size="sm" icon="refresh" @click="emit('retry')">Check again</BaseButton>
          </template>
        </Callout>
        <section v-else-if="details.access !== 'open'" aria-label="Connect your account" class="flex flex-col gap-2">
          <MicroLabel>Connect your Hugging Face account to download this model</MicroLabel>
          <p class="m-0 text-[length:var(--text-small)] text-muted">Its publisher gives it only to people with an account who accepted its terms. Another publisher's copy often needs neither.</p>
          <BaseButton variant="secondary" size="sm" icon="search" class-name="self-start" @click="emit('find-copies')">{{ FIND_COPIES }}</BaseButton>
          <HubAccountForm @changed="emit('retry')" />
        </section>
        <ModelFolderNotice v-else :overview="overview" @recheck="emit('recheck')" />
        <Callout v-if="task" tone="info" :title="`This model is for ${task}`">It needs a program made for that; it will not chat here.</Callout>

        <section v-if="models.length" aria-label="Files to choose from" class="flex flex-col gap-2">
          <span class="flex items-center gap-1"><MicroLabel>Choose one</MicroLabel><InfoTip text="They are the same model in different sizes. A larger file gives better answers and needs more memory. The bar under each shows how much of this computer's memory it takes; the mark on it is where the graphics memory ends." /></span>
          <div v-if="memory" class="flex flex-wrap gap-1.5" data-test="memory-legend">
            <FactChip v-if="memory.gpu_bytes" icon="lightning" :label="`${formatBytes(memory.gpu_bytes)} graphics memory`" />
            <FactChip icon="memory" :label="`${formatBytes(memory.shared_bytes)} ${memory.gpu_bytes ? 'with main memory' : 'memory'}`" />
          </div>
          <ul class="m-0 list-none divide-y divide-hairline/60 rounded-[var(--radius-md)] bg-surface-raised p-0" data-test="first-choices">
            <HubChoiceRow v-for="c in first" :key="c.id" v-bind="rowOf(c)" @add="emit('add', $event)" @download="emit('download', $event)" />
          </ul>
          <Disclosure v-if="others.length" v-model:open="othersOpen" title="Other sizes" :summary="`${others.length} · from ${formatBytes(others[0]!.size_bytes)} to ${formatBytes(others[others.length - 1]!.size_bytes)}`" quiet framed>
            <ul class="m-0 list-none divide-y divide-hairline/60 p-0">
              <HubChoiceRow v-for="c in others" :key="c.id" v-bind="rowOf(c)" @add="emit('add', $event)" @download="emit('download', $event)" />
            </ul>
          </Disclosure>
          <p v-if="free" class="m-0 text-[length:var(--text-small)] text-muted">{{ free }}</p>
        </section>
        <Callout v-else tone="info" title="No model file to download">This repository holds no complete GGUF model.</Callout>

        <Disclosure v-if="helpers.length" v-model:open="helpersOpen" title="Extra parts" :summary="`${helpers.length} · for reading pictures or faster answers`" quiet framed>
          <p class="m-0 text-[length:var(--text-small)] text-muted">Not models by themselves. A model uses one only when its arguments name the file, such as --mmproj for pictures.</p>
          <ul class="m-0 list-none divide-y divide-hairline/60 p-0">
            <HubChoiceRow v-for="c in helpers" :key="c.id" v-bind="rowOf(c)" :memory="undefined" @download="emit('download', $event)" />
          </ul>
        </Disclosure>
      </div>
    </ContextDrawer>
  </Teleport>
</template>
