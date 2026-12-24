<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import BaseButton from "../../common/buttons/BaseButton.vue";
import EmptyState from "../../common/feedback/EmptyState.vue";
import ErrorState from "../../common/feedback/ErrorState.vue";
import LoadingState from "../../common/feedback/LoadingState.vue";
import BaseToggle from "../../common/buttons/BaseToggle.vue";
import SelectInput from "../../common/forms/SelectInput.vue";
import SearchInput from "../../common/forms/SearchInput.vue";
import SegmentedControl from "../../common/forms/SegmentedControl.vue";
import InfoTip from "../../common/display/InfoTip.vue";
import Panel from "../../common/layout/Panel.vue";
import HubAccountForm from "./HubAccountForm.vue";
import HubModelPanel from "./HubModelPanel.vue";
import HubModelRow from "./HubModelRow.vue";
import ModelDownloads from "./ModelDownloads.vue";
import ModelFolderNotice from "./ModelFolderNotice.vue";
import { useHubAccount } from "../../../composables/models/useHubAccount";
import { useModelDownloads } from "../../../composables/models/useModelDownloads";
import { useModels } from "../../../composables/models/useModels";
import { useModelHub } from "../../../composables/models/useModelHub";
import { useToast } from "../../../composables/useToast";
import { KIND_LABELS, copiesOf, isHere, isHubKind, isHubSize, nameOf, sizeOptions } from "../../../domain/modelHub";
import { toFindModels } from "../../../router/routes";
import { HUB_KINDS, MODEL_HUB_SORTS } from "../../../types/modelHub";
import type { DownloadedModelFile, HubKind, HubSize, ModelHubSort } from "../../../types/modelHub";
import type { Model } from "../../../types/model";
import type { ChoiceOption } from "../../../types/ui";

// Models · Find models: search Hugging Face, open a model, download the file that suits this computer, and add it to the models. The
// words searched for, the filters and the open model are in the address, so Back closes the panel and a reload keeps the place.

const props = defineProps<{ models: readonly Model[] }>();
const emit = defineEmits<{ (e: "add", file: DownloadedModelFile): void }>();

const SEARCH_DEBOUNCE_MS = 350;
const SORT_LABELS: Record<ModelHubSort, string> = { downloads: "Most used", trending: "Trending", updated: "Updated" };
const sortOptions: ChoiceOption[] = MODEL_HUB_SORTS.map((s) => ({ value: s, label: SORT_LABELS[s] }));

const route = useRoute();
const router = useRouter();
const toast = useToast();
const hub = useModelHub();
const { overview, results, searching, searched, searchError, canShowMore, details, detailsError } = hub;
const { account } = useHubAccount();
const { availableModels } = useModels();
const { downloads, busyIds, start, fileOf } = useModelDownloads();

const accountOpen = ref(false);
const accountLabel = computed(() => (!account.value?.connected ? "Connect account" : account.value.refused ? "Token refused" : account.value.name || "Connected"));
const addedPaths = computed(() => new Set(props.models.map((m) => m.resolved_path).filter((p): p is string => !!p)));
const paths = computed(() => [...addedPaths.value, ...availableModels.value.map((f) => f.resolved_path ?? "")]);

const asText = (v: unknown) => (typeof v === "string" ? v : "");
const text = ref(asText(route.query.q));
const sort = ref<ModelHubSort>("downloads");
const openOnly = ref(false);
const kindOptions: ChoiceOption[] = [{ value: "", label: "All" }, ...HUB_KINDS.map((k) => ({ value: k, label: KIND_LABELS[k] }))];
const kind = ref<HubKind | "">(isHubKind(route.query.kind) ? route.query.kind : "");
const size = ref<HubSize | "">(isHubSize(route.query.size) ? route.query.size : "");
const sizes = computed(() => sizeOptions(overview.value));
const filtered = computed(() => !!kind.value || !!size.value || openOnly.value);
const clearFilters = () => {
  kind.value = size.value = "";
  openOnly.value = false;
};
const openId = computed(() => asText(route.query.model) || null);
const heading = computed(() => (asText(route.query.q) ? "Results" : sort.value === "updated" ? "Recently updated models" : sort.value === "trending" ? "Trending models" : "Most used models"));

let timer: ReturnType<typeof setTimeout> | null = null;
const stopTimer = () => {
  if (timer) clearTimeout(timer);
  timer = null;
};
const runSearch = () => {
  stopTimer();
  const q = text.value.trim();
  const now = route.query;
  if (q !== asText(now.q) || kind.value !== asText(now.kind) || size.value !== asText(now.size)) void router.replace(toFindModels({ ...query(), q, model: openId.value ?? undefined }));
  void hub.search({ q, sort: sort.value, open: openOnly.value, kind: kind.value, size: size.value });
};
watch(text, () => {
  stopTimer();
  timer = setTimeout(runSearch, SEARCH_DEBOUNCE_MS);
});
watch([sort, openOnly, kind, size], runSearch);
watch(openId, (id) => (id ? void hub.open(id) : hub.close()), { immediate: true });
onMounted(() => {
  void hub.loadOverview();
  runSearch();
});
onUnmounted(stopTimer);

const query = () => ({ q: asText(route.query.q), kind: kind.value, size: size.value });
const openModel = (id: string) => void router.push(toFindModels({ ...query(), model: id }));
const closeModel = () => void router.replace(toFindModels(query()));

// Models with terms cannot be had without an account; other publishers' copies of the same model often can.
async function findCopies(id: string) {
  await router.replace(toFindModels({ q: asText(route.query.q) }));
  clearFilters(); // a copy may say less about itself, and a filter would hide it
  text.value = copiesOf(id); // all are watched, so changing them searches
  openOnly.value = true;
}

// The editor takes the place of this panel, so that one closes with the other.
async function add(id: string) {
  const file = await fileOf(id);
  if (!file) return;
  closeModel();
  emit("add", file);
}

function accountChanged() {
  accountOpen.value = false;
  if (openId.value) void hub.open(openId.value);
}

async function download(choice: string) {
  const id = openId.value;
  if (id && (await start(id, choice))) toast.info(`Downloading ${nameOf(id)}. It goes on if you leave this page.`);
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-4" data-test="find-models">
    <ModelFolderNotice :overview="overview" @recheck="hub.loadOverview" />
    <ModelDownloads :models="models" @add="emit('add', $event)" />

    <form class="flex flex-wrap items-center gap-3" role="search" @submit.prevent="runSearch">
      <SearchInput v-model="text" label="Search models on Hugging Face" placeholder="Search by name, or paste a Hugging Face link" class="w-full sm:w-96" />
      <SegmentedControl :model-value="sort" :options="sortOptions" label="Order" variant="compact" @update:model-value="sort = $event as ModelHubSort" />
      <BaseToggle v-model="openOnly" label="No account needed" class="max-sm:min-h-11" />
      <BaseButton
        variant="ghost"
        size="sm"
        class-name="sm:ml-auto"
        :icon="account?.refused ? 'warning' : 'globe'"
        :aria-expanded="accountOpen"
        @click="accountOpen = !accountOpen"
      ><span class="sr-only">Hugging Face: </span>{{ accountLabel }}</BaseButton>
    </form>
    <div class="flex min-w-0 flex-wrap items-center gap-3" data-test="hub-filters">
      <SegmentedControl :model-value="kind" :options="kindOptions" label="What it does" strip class="min-w-0" @update:model-value="kind = $event as HubKind | ''" />
      <SelectInput :model-value="size" :options="sizes" label="Size" class="max-sm:w-full" @update:model-value="size = $event as HubSize | ''" />
      <BaseButton v-if="filtered" variant="ghost" size="sm" icon="close" @click="clearFilters">Clear filters</BaseButton>
    </div>
    <HubAccountForm v-if="accountOpen" @changed="accountChanged" />

    <ErrorState v-if="searchError" title="The search did not work" :cause="searchError" next="Your own models are not affected.">
      <template #action><BaseButton variant="secondary" icon="refresh" @click="hub.retry">Retry</BaseButton></template>
    </ErrorState>
    <LoadingState v-else-if="!searched" label="Asking Hugging Face" />
    <EmptyState v-else-if="!results.length && filtered" title="No model found" body="Nothing matches these filters. A model whose size is not known is left out when a size is chosen.">
      <template #action>
        <span class="flex flex-wrap justify-center gap-2">
          <!-- A page of the hub's answer can hold nothing that fits while a later one does. -->
          <BaseButton v-if="canShowMore" variant="secondary" :disabled="searching" @click="hub.showMore">Look further</BaseButton>
          <BaseButton variant="secondary" @click="clearFilters">Clear filters</BaseButton>
        </span>
      </template>
    </EmptyState>
    <EmptyState v-else-if="!results.length" title="No model found" body="Try fewer words, such as the model's family and size: “qwen 8b”. Only models in the GGUF format, which llama.cpp runs, are listed." />
    <Panel v-else :title="heading" flush>
      <template #actions>
        <span v-if="searching" role="status" class="text-[length:var(--text-small)] text-muted">Searching…</span>
        <InfoTip align="right" text="What you search for is sent to huggingface.co. Most models need no account; the ones marked “Asks for terms” do. Whether a model fits is worked out for its usual 4-bit file. Each file is checked against the publisher's checksum before it is saved." />
      </template>
      <ul :class="['m-0 list-none divide-y divide-hairline/60 p-0', searching ? 'opacity-60' : '']" data-test="hub-results">
        <HubModelRow v-for="m in results" :key="m.id" :model="m" :memory="overview?.memory" :here="isHere(paths, m.id)" @open="openModel" />
      </ul>
      <div v-if="canShowMore" class="px-4 py-3"><BaseButton variant="secondary" :disabled="searching" @click="hub.showMore">Show more</BaseButton></div>
    </Panel>

    <HubModelPanel
      :id="openId"
      :details="details"
      :error="detailsError"
      :overview="overview"
      :downloads="downloads"
      :busy-ids="busyIds"
      :added-paths="addedPaths"
      @add="add"
      @close="closeModel"
      @retry="openId && hub.open(openId)"
      @recheck="hub.loadOverview"
      @download="download"
      @find-copies="openId && findCopies(openId)"
    />
  </div>
</template>
