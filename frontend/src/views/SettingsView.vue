<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue"
import { useConfig } from "../composables/models/useConfig"
import { useLogLevel } from "../composables/system/useMetrics"
import { useToast } from "../composables/useToast"
import { useConfirm } from "../composables/ui/useConfirm"
import { useUnsavedChangesGuard } from "../composables/ui/useUnsavedChangesGuard"
import { useSettingsSection } from "../composables/settings/useSettingsSection"
import { useRestartBackend } from "../composables/system/useRestartBackend"
import { getSettingsTabGroups, isSettingsSection } from "../domain/settings"
import { GENERAL_PANEL_SECTION, SETTINGS_SECTION_LABELS } from "../constants/settings"
import { errorMessage } from "../utils/errors"
import { useResponsiveLayout } from "../composables/ui/useResponsiveLayout"
import { toSettings } from "../router/routes"
import { ROUTE_NAMES } from "../types/routes"
import type { GlobalConfig, SettingsTab } from "../types/admin"
import PageHeader from "../components/common/layout/PageHeader.vue"
import BaseButton from "../components/common/buttons/BaseButton.vue"
import UnsavedTag from "../components/common/display/UnsavedTag.vue"
import LoadingState from "../components/common/feedback/LoadingState.vue"
import ErrorState from "../components/common/feedback/ErrorState.vue"
import SettingsTabs from "../components/settings/SettingsTabs.vue"
import SettingsMenu from "../components/settings/SettingsMenu.vue"
import Icon from "../components/icons/Icon.vue"
import SettingsActions from "../components/settings/SettingsActions.vue"
import GlobalSettings from "../components/settings/GlobalSettings.vue"
import SecuritySettings from "../components/settings/SecuritySettings.vue"
import GuardrailSettings from "../components/settings/GuardrailSettings.vue"
import CommunicationSettings from "../components/settings/CommunicationSettings.vue"
import AgentsSettings from "../components/settings/AgentsSettings.vue"
import SignInSettings from "../components/settings/SignInSettings.vue"
import SearchSettings from "../components/settings/SearchSettings.vue"
import AppearanceSettings from "../components/settings/AppearanceSettings.vue"
import StacksSettings from "../components/settings/StacksSettings.vue"
import WeatherSettings from "../components/settings/WeatherSettings.vue"

// Settings · global (plan Phase 5): one route per category (/settings/:section),
// the long forms split into numbered panels, and one save model for the shared
// configuration — edits survive switching categories, every editable section
// ends with the same Discard / Save row (shown only while there is something to
// save), and leaving with unsaved edits asks first. The log level is part of
// that model too: it is saved with the rest, not on the spot. Everything about
// models is on the Models page.
//
// On a phone (audit 2026-12-09, U2) `/settings` is the list of sections and each
// section is its own page with a way back, instead of two rows of tabs.

const RESTART_PROMPT = {
  title: "Restart the backend?",
  message: "Running models, terminal sessions and automations stop. The page reloads when the backend is back.",
  type: "warning",
  confirmText: "Restart",
} as const
// Sections with a draft of their own (not part of the shared configuration).
type DraftSection = "appearance" | "security" | "communication" | "search" | "agents" | "weather"

const { config, isLoading, isSaving, isDirty: configDirty, error: configError, fetchConfig, updateConfig, discardChanges } = useConfig()
const { logLevel, saveLogLevel } = useLogLevel()
const toast = useToast()
const { confirm } = useConfirm()

// ── Sections ──────────────────────────────────────────────────────────────
const settingsGroups = getSettingsTabGroups()
const { activeTab, chosen } = useSettingsSection(isSettingsSection, ref(true))
const { breakpoint } = useResponsiveLayout()
const phone = computed(() => breakpoint.value === "base")
const showMenu = computed(() => phone.value && !chosen.value)
const pageTitle = computed(() => (phone.value && chosen.value ? SETTINGS_SECTION_LABELS[activeTab.value] : "Settings"))
const labelOf = (tab: SettingsTab) => SETTINGS_SECTION_LABELS[tab]
// General is several short sections over one form: all stay mounted, so an edit survives moving between them.
const isGeneralSection = computed(() => Object.values(GENERAL_PANEL_SECTION).includes(activeTab.value))
// Security is two sections over one draft, for the same reason.
const isSecuritySection = computed(() => activeTab.value === 'security' || activeTab.value === 'limits')

// A section is built on its first visit and then stays, hidden, so its draft survives moving about. Building them all at once cost about 50
// requests for one page (audit 2026-12-23, B5). On the phone's list of sections none is open yet.
const part = computed(() => (isGeneralSection.value ? "general" : isSecuritySection.value ? "security" : activeTab.value))
const opened = reactive(new Set<string>())
watch([part, showMenu], () => { if (!showMenu.value) opened.add(part.value) }, { immediate: true })

// ── Saving the shared configuration ───────────────────────────────────────
const saveError = ref("")
const loadFailed = ref(false)
const draftDirty = reactive<Record<DraftSection, boolean>>({ appearance: false, security: false, communication: false, search: false, agents: false, weather: false })
// The log level is edited as a draft like the configuration; '' means untouched.
const logLevelDraft = ref("")
const shownLogLevel = computed(() => logLevelDraft.value || logLevel.value)
const logLevelDirty = computed(() => logLevelDraft.value !== "" && logLevelDraft.value !== logLevel.value)
const generalDirty = computed(() => configDirty.value || logLevelDirty.value)
const anyDirty = computed(() => generalDirty.value || Object.values(draftDirty).some(Boolean))

async function saveConfig() {
  saveError.value = ""
  try {
    if (configDirty.value) await updateConfig()
    if (logLevelDirty.value) await saveLogLevel(logLevelDraft.value)
    logLevelDraft.value = ""
    toast.success("Settings saved")
  } catch (e) {
    saveError.value = `Could not save settings: ${errorMessage(e)}. Your changes are still here — try again.`
  }
}

function discardConfig() {
  saveError.value = ""
  logLevelDraft.value = ""
  discardChanges()
}

// Switching category keeps every edit (a section once opened stays mounted), so only
// leaving Settings can lose them.
useUnsavedChangesGuard(anyDirty, { discards: (to) => to.name !== ROUTE_NAMES.settings })

// ── Restart ───────────────────────────────────────────────────────────────
// The page reloads once the new process answers (composables/system/useRestartBackend).
const { restartAndReload } = useRestartBackend()
async function restartBackend() {
  if (await confirm(RESTART_PROMPT)) await restartAndReload()
}


async function load() {
  await fetchConfig()
  loadFailed.value = !!configError.value
}

onMounted(load)
// The configuration is shared app state: edits abandoned by leaving (the
// guard asked) must not linger for the next visit or another reader.
onUnmounted(discardChanges)

const updateConfigValue = (value: GlobalConfig) => {
  config.value = value
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <RouterLink v-if="phone && chosen" :to="toSettings()" class="back-link" data-test="settings-back">
      <Icon name="chevron-left" size="sm" class-name="flex-none" />Settings
    </RouterLink>
    <PageHeader eyebrow="Configuration" :title="pageTitle" :info="phone && chosen ? undefined : 'Global configuration. Workspace settings live under each workspace.'">
      <template #actions>
        <UnsavedTag v-if="anyDirty" />
        <BaseButton v-if="!phone || !chosen" variant="secondary" icon="refresh" @click="restartBackend">Restart backend</BaseButton>
      </template>
    </PageHeader>

    <SettingsMenu v-if="showMenu" :groups="settingsGroups" :label-of="labelOf" />

    <div v-show="!showMenu" class="flex min-w-0 flex-col gap-4">
      <SettingsTabs v-if="!phone" :groups="settingsGroups" :active="activeTab" :label-of="labelOf" />

      <div class="flex min-w-0 flex-col gap-4">
        <ErrorState
          v-if="loadFailed"
          title="Could not load settings"
          :cause="configError ?? ''"
          next="Check that the server is running and settings.yml is readable, then retry."
        >
          <template #action><BaseButton variant="secondary" icon="refresh" @click="load">Retry</BaseButton></template>
        </ErrorState>
        <LoadingState v-else-if="isLoading" label="Loading settings" />

        <template v-else>
          <div v-if="opened.has('appearance')" v-show="activeTab === 'appearance'">
            <AppearanceSettings @dirty-change="draftDirty.appearance = $event" />
          </div>

          <div v-if="opened.has('general')" v-show="isGeneralSection" class="flex flex-col gap-4">
            <GlobalSettings
              :section="activeTab"
              :edit-config="config"
              :log-level="shownLogLevel"
              @update:edit-config="updateConfigValue"
              @update-config="saveConfig"
              @update-log-level="logLevelDraft = $event"
            />
            <SettingsActions :dirty="generalDirty" :saving="isSaving" :error="saveError" save-label="Save settings" @save="saveConfig" @discard="discardConfig" />
          </div>

          <div v-if="opened.has('agents')" v-show="activeTab === 'agents'">
            <AgentsSettings :active="activeTab === 'agents'" @dirty-change="draftDirty.agents = $event" />
          </div>

          <div v-if="opened.has('stacks')" v-show="activeTab === 'stacks'">
            <StacksSettings />
          </div>

          <div v-if="opened.has('sign-in')" v-show="activeTab === 'sign-in'">
            <SignInSettings />
          </div>

          <div v-if="opened.has('security')" v-show="isSecuritySection">
            <SecuritySettings :section="activeTab" @dirty-change="draftDirty.security = $event" />
          </div>

          <div v-if="opened.has('guardrails')" v-show="activeTab === 'guardrails'" class="flex flex-col gap-4">
            <GuardrailSettings :config="config" @update:config="updateConfigValue" />
            <SettingsActions :dirty="configDirty" :saving="isSaving" :error="saveError" save-label="Save guardrails" @save="saveConfig" @discard="discardConfig" />
          </div>

          <div v-if="opened.has('communication')" v-show="activeTab === 'communication'">
            <CommunicationSettings
              :edit-config="config"
              :config-dirty="configDirty"
              :saving="isSaving"
              :config-error="saveError"
              @update:edit-config="updateConfigValue"
              @update-config="saveConfig"
              @discard="discardConfig"
              @dirty-change="draftDirty.communication = $event"
            />
          </div>

          <div v-if="opened.has('search')" v-show="activeTab === 'search'">
            <SearchSettings
              :edit-config="config"
              :config-dirty="configDirty"
              :saving="isSaving"
              :config-error="saveError"
              @update:edit-config="updateConfigValue"
              @update-config="saveConfig"
              @discard="discardConfig"
              @dirty-change="draftDirty.search = $event"
            />
          </div>

          <div v-if="opened.has('weather')" v-show="activeTab === 'weather'">
            <WeatherSettings
              :edit-config="config"
              :config-dirty="configDirty"
              :saving="isSaving"
              :config-error="saveError"
              @update:edit-config="updateConfigValue"
              @update-config="saveConfig"
              @discard="discardConfig"
              @dirty-change="draftDirty.weather = $event"
            />
          </div>

        </template>
      </div>
    </div>
  </div>
</template>

<style scoped lang="postcss">
.back-link {
  @apply -mb-2 inline-flex min-h-11 w-fit items-center gap-1 font-mono text-[length:var(--text-small)] uppercase tracking-[var(--tracking-micro)] text-muted no-underline hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring;
}
</style>
