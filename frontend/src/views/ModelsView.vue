<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue"
import { useRoute } from "vue-router"
import { useModels } from "../composables/models/useModels"
import { useConfig } from "../composables/models/useConfig"
import { useEngineInfo } from "../composables/models/useEngineInfo"
import { useProviders } from "../composables/models/useProviders"
import { useProviderKeys } from "../composables/settings/useProviderKeys"
import { useConfirm } from "../composables/ui/useConfirm"
import { useResponsiveLayout } from "../composables/ui/useResponsiveLayout"
import { useToast } from "../composables/useToast"
import { usePolling } from "../composables/ui/usePolling"
import { useUnsavedChangesGuard } from "../composables/ui/useUnsavedChangesGuard"
import { toModels, toModelsProvider } from "../router/routes"
import { railEntries } from "../domain/models"
import { MODELS_PROVIDERS_SEGMENT, MODELS_TABS, ROUTE_NAMES } from "../types/routes"
import { errorMessage } from "../utils/errors"
import type { GlobalConfig, ProviderType } from "../types/admin"
import type { Model, ModelEditorOpen, RailId } from "../types/model"
import type { ModelsTab } from "../types/routes"
import type { StackTabItem } from "../types/stacks"
import PageHeader from "../components/common/layout/PageHeader.vue"
import BaseButton from "../components/common/buttons/BaseButton.vue"
import LoadingState from "../components/common/feedback/LoadingState.vue"
import ErrorState from "../components/common/feedback/ErrorState.vue"
import EmptyState from "../components/common/feedback/EmptyState.vue"
import StackTabs from "../components/stacks/StackTabs.vue"
import StackBoardLink from "../components/stacks/StackBoardLink.vue"
import SettingsActions from "../components/settings/SettingsActions.vue"
import InfrastructurePanel from "../components/infrastructure/InfrastructurePanel.vue"
import ModelsCatalog from "../components/models/ModelsCatalog.vue"
import ModelEditorPanel from "../components/models/ModelEditorPanel.vue"
import ProviderRail from "../components/models/ProviderRail.vue"
import ProviderPane from "../components/models/ProviderPane.vue"
import ModelEngineSettings from "../components/models/ModelEngineSettings.vue"
import ModelRoutingSettings from "../components/models/ModelRoutingSettings.vue"
import ModelDiscoveredFiles from "../components/models/ModelDiscoveredFiles.vue"
import FindModels from "../components/models/find/FindModels.vue"
import ModelDownloads from "../components/models/find/ModelDownloads.vue"

// Models: the one place for everything about models (Constitution III.8 as amended 2026-11-26; ADR-0090, ADR-0091).
// The Models tab is a rail of providers beside a pane: All models (cards or a list, edited in a side panel), This computer (the local models and the
// files found on disk), or one cloud provider (its keys and, under each key, its models). On a phone the rail is a screen of its own that a
// Providers row opens. Then the local engine and routing. What is read about them (the running model, calls, speed) is on the dashboard's
// LLM and host tab, as for a stack (ADR-0089).
// Find models searches Hugging Face and downloads into the model folder.
// Keys and models save at once through their own APIs; the Engine, Routing and Vertex AI fields edit the shared configuration draft,
// saved with the row under them.

type PageTab = "models" | ModelsTab
const TAB_LABELS: Record<PageTab, string> = { models: "Models", find: "Find models", engine: "Engine", routing: "Routing" }
const LOCAL: ProviderType = "local"
const REMOVE_ALL_PROMPT = (label: string) => ({
  title: `Remove all ${label} models?`,
  message: "Their settings are removed too; the provider's keys stay.",
  type: "error",
  confirmText: "Remove all",
  cancelText: "Cancel",
} as const)

const SWITCH_PROMPT = (from: string, to: string) => ({
  title: `Switch to ${to}?`,
  message: `One local model runs at a time, so ${from} is stopped. An answer it is writing now is cut off.`,
  type: "warning",
  confirmText: "Switch",
  cancelText: "Cancel",
} as const)
/** How often the page looks whether a model that is loading is ready. */
const LOADING_POLL_MS = 3000

const REMOVE_KEYS_PROMPT = (label: string) => ({
  title: `Remove all keys of ${label}?`,
  message: "Every key of this provider is deleted, with the models that use them.",
  type: "error",
  confirmText: "Remove all keys",
  cancelText: "Cancel",
} as const)

const route = useRoute()
const { isMobile } = useResponsiveLayout()
// The tab segment is Find models, Engine, Routing, or "providers" (part of the Models tab, followed by one provider).
const tab = computed<PageTab>(() => {
  const t = route.params.tab
  return typeof t === "string" && (MODELS_TABS as readonly string[]).includes(t) ? (t as ModelsTab) : "models"
})
const tabs: readonly StackTabItem[] = (["models", ...MODELS_TABS] as const).map((id) => ({ id, label: TAB_LABELS[id], to: toModels(id === "models" ? undefined : id) }))

const { state, error, availableModels, refresh, startModel, stopModel, removeAllModels } = useModels()
const { config, isLoading: configLoading, isSaving, isDirty, error: configError, fetchConfig, updateConfig, discardChanges, ensureProvider } = useConfig()
const { cloudProviders, manifests, getLabel, fetchManifests } = useProviders()
const toast = useToast()
const { confirm } = useConfirm()

const models = computed<Model[]>(() => state.value?.models ?? [])
const providers = computed(() => cloudProviders.value.map((id) => ({ id, label: getLabel(id) })))
const providerLabel = (p: ProviderType) => (p === LOCAL ? "Local" : getLabel(p))

// API keys, per cloud provider: the Providers tab edits them and the editor offers them.
const providerHasBaseUrl = (p: ProviderType) => config.value?.provider_defaults?.[p]?.supports_base_url ?? false
const providerKeys = useProviderKeys(refresh, (p) => config.value.providers?.[p]?.base_url)
const apiKeysOf = (p: ProviderType) => providerKeys.keys.value[p] ?? []
// The provider's own endpoint, from its manifest; a provider without one gets no suggestion rather than another provider's.
const baseUrlOf = (p: ProviderType) => manifests.value.find((m) => m.id === p)?.default_base_url || undefined

// Which pane the Models tab shows: all models (also the provider list on a desktop, where the rail is always there), This computer, or one
// provider. On a phone the list is a screen of its own and a provider has a way back to it.
// By name, so the rail does not reorder itself while the manifests and keys load.
const byLabel = computed(() => [...providers.value].sort((a, b) => a.label.localeCompare(b.label)))
const rail = computed(() => railEntries(byLabel.value, models.value, (p) => apiKeysOf(p).length, (p) => !!providerKeys.failed.value[p]))
const connectedCount = computed(() => providers.value.filter((p) => apiKeysOf(p.id).length > 0).length)
const selected = computed<RailId>(() => {
  const id = route.params.provider
  return typeof id === "string" && rail.value.some((e) => e.id === id) ? (id as RailId) : "all"
})
const onProviderList = computed(() => route.params.tab === MODELS_PROVIDERS_SEGMENT && selected.value === "all")
const showRail = computed(() => !isMobile.value || onProviderList.value)
const showPane = computed(() => !isMobile.value || !onProviderList.value)
const cloudProvider = computed<ProviderType | null>(() => (selected.value === "all" || selected.value === LOCAL ? null : selected.value))
const localModels = computed(() => models.value.filter((m) => m.provider === LOCAL))
const showSave = computed(() => tab.value !== "models" || cloudProvider.value === "gemini")

// The side panel.
const editor = ref<ModelEditorOpen | null>(null)
const addModel = (provider: ProviderType = LOCAL, key?: string) => (editor.value = { kind: "add", provider, key })
// The page head's Add a model starts from the pane on screen: a cloud provider (and its key, when it has only one), else a local model. It
// stays in one place on every pane; a provider with no key cannot take a model yet, so there it is disabled.
const headKeys = computed(() => (cloudProvider.value ? apiKeysOf(cloudProvider.value) : []))
const headAddDisabled = computed(() => !!cloudProvider.value && headKeys.value.length === 0)
const addFromHead = () =>
  cloudProvider.value ? addModel(cloudProvider.value, headKeys.value.length === 1 ? headKeys.value[0]?.name : undefined) : addModel()

// Start: the server stops the running local model for the owner's own Start, so the page asks first.
async function start(name: string) {
  const running = localModels.value.find((m) => m.active)?.name
  if (running && running !== name && !(await confirm(SWITCH_PROMPT(running, name)))) return
  await startModel(name)
}
// A model that is loading turns ready, or fails with a reason, without a reload of the page.
usePolling(() => {
  if (state.value?.active && !state.value.active.ready) void refresh()
}, LOADING_POLL_MS)

async function removeProviderModels(provider: ProviderType) {
  if (!(await confirm(REMOVE_ALL_PROMPT(providerLabel(provider))))) return
  await removeAllModels(provider)
}

async function removeProviderKeys(provider: ProviderType) {
  if (!(await confirm(REMOVE_KEYS_PROMPT(providerLabel(provider))))) return
  await providerKeys.clearAll(provider)
}

// The shared configuration draft (Engine, Routing, Vertex AI).
const saveError = ref("")
async function save() {
  saveError.value = ""
  try {
    await updateConfig()
    toast.success("Model settings saved")
    await Promise.all([refresh(), useEngineInfo().refresh()])
  } catch (e) {
    saveError.value = `Could not save the model settings: ${errorMessage(e)}. Your changes are still here — try again.`
  }
}
function discard() {
  saveError.value = ""
  discardChanges()
}
const updateConfigValue = (value: GlobalConfig) => {
  config.value = value
}
useUnsavedChangesGuard(isDirty, { discards: (to) => to.name !== ROUTE_NAMES.models })

onMounted(async () => {
  void refresh()
  await fetchConfig()
  ensureProvider("gemini")
  await fetchManifests()
  await Promise.all(cloudProviders.value.map((p) => providerKeys.load(p)))
})
// The draft is shared app state: edits abandoned by leaving (the guard asked) must not linger for Settings or the next visit.
onUnmounted(discardChanges)
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader title="Models">
      <template #actions>
        <BaseButton v-if="tab !== 'find'" variant="primary" icon="plus" :disabled="headAddDisabled" @click="addFromHead">Add a model</BaseButton>
      </template>
    </PageHeader>
    <StackTabs label="Models" :tabs="tabs" :active="tab" />
    <StackBoardLink stack="models" />

    <ErrorState
      v-if="!state && error"
      title="Could not load the model catalogue"
      :cause="error"
      next="Check that the server is running and its registry is readable, then retry."
    >
      <template #action><BaseButton variant="secondary" icon="refresh" @click="refresh">Retry</BaseButton></template>
    </ErrorState>
    <LoadingState v-else-if="!state" label="Loading models" />

    <template v-else>
      <div v-if="tab === 'models'" :class="showRail && showPane ? 'grid grid-cols-[220px_minmax(0,1fr)] items-start gap-4' : 'flex flex-col gap-4'">
        <ProviderRail v-if="showRail" :entries="rail" :selected="selected" />
        <div v-if="showPane" class="flex min-w-0 flex-col gap-4">
          <!-- Why the last local model start failed. Shown only while no model is running: a later launch clears it. -->
          <div
            v-if="state.model_error && !state.active"
            role="alert"
            data-test="model-start-error"
            class="flex flex-col gap-1 border border-hairline bg-surface px-3 py-2 text-[length:var(--text-small)] text-primary"
          >
            <strong class="font-semibold">A local model did not start</strong>
            <span class="break-words font-mono text-[length:var(--text-micro)] text-muted">{{ state.model_error }}</span>
            <span class="text-muted">Change its arguments on the Engine tab or in its settings, then start it again. Until then a chat or a job that asks for it is refused for a growing wait (up to 15 minutes), and your own Start here is never held back.</span>
          </div>
          <RouterLink v-if="isMobile && selected !== 'all'" :to="toModelsProvider()" class="inline-flex min-h-11 items-center text-accent-info-text hover:underline" data-test="back-to-providers">‹ Providers</RouterLink>
          <RouterLink
            v-else-if="isMobile"
            :to="toModelsProvider()"
            class="flex min-h-11 items-center gap-3 border border-hairline bg-surface px-3 text-primary no-underline hover:bg-surface-hover"
            data-test="providers-link"
          >
            <span class="flex-1">Providers</span>
            <span class="font-mono text-[length:var(--text-micro)] text-muted">{{ connectedCount }} of {{ providers.length }} connected</span>
            <span class="text-faint" aria-hidden="true">›</span>
          </RouterLink>

          <template v-if="selected === 'all'">
            <EmptyState v-if="!models.length" title="No models yet" body="Download a model, add a GGUF file you already have, or connect a provider and add one of its models.">
              <template #action>
                <div class="flex flex-wrap gap-2">
                  <BaseButton variant="primary" icon="plus" @click="addModel()">Add a local model</BaseButton>
                  <RouterLink :to="toModels('find')" class="inline-flex min-h-8 items-center text-accent-info-text hover:underline">Find one to download</RouterLink>
                  <RouterLink :to="toModelsProvider()" class="inline-flex min-h-8 items-center text-accent-info-text hover:underline">Connect a provider</RouterLink>
                </div>
              </template>
            </EmptyState>
            <ModelsCatalog
              v-else
              :models="models"
              :config="state.config"
              :active="state.active"
              :provider-label="providerLabel"
              @edit="editor = { kind: 'edit', model: $event }"
              @start="start"
              @stop="stopModel"
            />
          </template>

          <section v-else-if="selected === LOCAL" data-test="provider-pane" class="flex min-w-0 flex-col gap-4">
            <EmptyState v-if="!localModels.length" title="No local model yet" body="Find one to download, or add a GGUF file from the model directory below.">
              <template #action>
                <div class="flex flex-wrap gap-2">
                  <BaseButton variant="primary" icon="plus" @click="addModel()">Add a local model</BaseButton>
                  <RouterLink :to="toModels('find')" class="inline-flex min-h-8 items-center text-accent-info-text hover:underline">Find one to download</RouterLink>
                </div>
              </template>
            </EmptyState>
            <ModelsCatalog
              v-else
              :models="localModels"
              :config="state.config"
              :active="state.active"
              :provider-label="providerLabel"
              hide-scope
              @edit="editor = { kind: 'edit', model: $event }"
              @start="start"
              @stop="stopModel"
            />
            <ModelDownloads :models="models" @add="editor = { kind: 'file', file: $event }" />
            <ModelDiscoveredFiles :files="availableModels" :models="models" @add="editor = { kind: 'file', file: $event }" @rescan="refresh" />
            <p class="m-0 text-[length:var(--text-small)] text-muted">
              <RouterLink :to="toModels('find')" class="text-accent-info-text hover:underline">Find models</RouterLink> downloads new ones into the model folder. The folder, the llama-server and its arguments are on the
              <RouterLink :to="toModels('engine')" class="text-accent-info-text hover:underline">Engine tab</RouterLink>.
            </p>
          </section>

          <ErrorState v-else-if="configError && !configLoading" title="Could not load the model settings" :cause="configError" next="Check that the server is running and settings.yml is readable, then retry.">
            <template #action><BaseButton variant="secondary" icon="refresh" @click="fetchConfig">Retry</BaseButton></template>
          </ErrorState>
          <LoadingState v-else-if="configLoading" label="Loading model settings" />
          <ProviderPane
            v-else-if="cloudProvider"
            :provider="cloudProvider"
            :label="getLabel(cloudProvider)"
            :keys="apiKeysOf(cloudProvider)"
            :test-status="providerKeys.testStatus.value[cloudProvider]"
            :models="models.filter((m) => m.provider === cloudProvider)"
            :edit-config="config"
            :show-base-url="providerHasBaseUrl(cloudProvider)"
            :base-url-placeholder="baseUrlOf(cloudProvider)"
            @save-keys="providerKeys.save(cloudProvider, $event)"
            @test-key="providerKeys.test(cloudProvider, $event)"
            @clear-test="providerKeys.clearTest(cloudProvider)"
            @add-model="addModel(cloudProvider, $event)"
            @edit-model="editor = { kind: 'edit', model: $event }"
            @remove-models="removeProviderModels(cloudProvider)"
            @remove-keys="removeProviderKeys(cloudProvider)"
            @update:edit-config="updateConfigValue"
          />
          <SettingsActions v-if="showSave && !configLoading && !configError" :dirty="isDirty" :saving="isSaving" :error="saveError" save-label="Save model settings" @save="save" @discard="discard" />
        </div>
      </div>

      <FindModels v-else-if="tab === 'find'" :models="models" @add="editor = { kind: 'file', file: $event }" />

      <ErrorState v-else-if="configError && !configLoading" title="Could not load the model settings" :cause="configError" next="Check that the server is running and settings.yml is readable, then retry.">
        <template #action><BaseButton variant="secondary" icon="refresh" @click="fetchConfig">Retry</BaseButton></template>
      </ErrorState>
      <LoadingState v-else-if="configLoading" label="Loading model settings" />

      <template v-else>
        <template v-if="tab === 'engine'">
          <ModelEngineSettings :edit-config="config" @update:edit-config="updateConfigValue" />
          <InfrastructurePanel />
        </template>
        <ModelRoutingSettings v-else :edit-config="config" :models="models" @update:edit-config="updateConfigValue" />
        <SettingsActions :dirty="isDirty" :saving="isSaving" :error="saveError" save-label="Save model settings" @save="save" @discard="discard" />
      </template>
    </template>

    <ModelEditorPanel
      v-model:open="editor"
      :models="models"
      :available-models="availableModels"
      :providers="providers"
      :api-keys-of="apiKeysOf"
      @refresh="refresh"
    />
  </div>
</template>
