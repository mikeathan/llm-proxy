<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import BaseToggle from '../common/buttons/BaseToggle.vue'
import BaseButton from '../common/buttons/BaseButton.vue'
import Panel from '../common/layout/Panel.vue'
import FormField from '../common/forms/FormField.vue'
import StatusTag from '../common/display/StatusTag.vue'
import Callout from '../common/feedback/Callout.vue'
import LoadingState from '../common/feedback/LoadingState.vue'
import SettingsActions from './SettingsActions.vue'
import SavedKeysCard from './SavedKeysCard.vue'
import TerminalMonitor from './TerminalMonitor.vue'
import { AdminApiService } from '../../services/admin/adminService'
import { useToast } from '../../composables/useToast'
import { useConfirm } from '../../composables/ui/useConfirm'
import { useHostSandboxingEditor } from '../../composables/settings/useHostSandboxingEditor'
import { errorMessage } from '../../utils/errors'
import InfoTip from '../common/display/InfoTip.vue'
import { formatSandboxLimit, formatSandboxSurface, isSurfaceEnforced, isUnixSocketsAllowed, sandboxSurfaceShort } from '../../utils/sandboxing'
import type { SettingsTab } from '../../types/admin'
import type { StatusState } from '../../types/ui'

// Settings · Security & sandboxing: the host-wide containment policy (its own
// draft and save — host settings, not the shared configuration), what the host
// actually enforces, live terminal sessions and the reset controls.
// `section` is which of the two Security sections is showing (security: the sandbox policy and
// what the host enforces; limits: limits, live terminals and resets). Both stay mounted over one
// draft; the session monitor polls only
// then. The page's unsaved-change guard learns about the draft via dirty-change.
const props = defineProps<{ section: SettingsTab }>()
const inSecurity = computed(() => props.section === 'security')
const inLimits = computed(() => props.section === 'limits')
const emit = defineEmits<{ (e: 'dirty-change', dirty: boolean): void }>()

const toast = useToast()
const { confirm: confirmDialog } = useConfirm()
const isResetting = ref(false)

// Form state, dirty tracking and persistence live in the editor composable —
// the component only renders it and owns the page-level destructive actions.
const editor = useHostSandboxingEditor()
const { draft, effective, hasChanges, networkAllowed, networkDecided, filesystemOn, loading, saving, saveError } = editor

watch(hasChanges, (dirty) => emit('dirty-change', dirty), { immediate: true })

onMounted(async () => {
  await editor.load()
  if (editor.loadError.value) toast.error(`Could not load the security settings: ${editor.loadError.value}`)
})

// ---- Effective state readouts -------------------------------------------------
// Tags next to a switch prefer the backend Effective projection (what this
// host actually enforces) and fall back to the configured posture, labelled as
// such, until the backend reports. The Effective panel always shows the
// reason, so a downgrade is never silent.

const filesystemPill = computed(() =>
  effective.value
    ? isSurfaceEnforced(effective.value.filesystem) ? 'on' : 'off'
    : filesystemOn.value
      ? 'on (configured)'
      : 'off (configured)',
)
const networkPill = computed(() => {
  if (effective.value) return isSurfaceEnforced(effective.value.network) ? 'programs blocked when off' : 'programs not blocked'
  if (networkAllowed.value) return networkDecided.value ? 'on (explicit)' : 'on (legacy, configured)'
  return 'off (configured)'
})
const filesystemState = computed<StatusState>(() =>
  (effective.value ? isSurfaceEnforced(effective.value.filesystem) : filesystemOn.value) ? 'success' : 'error',
)
// Unix sockets: allowed only when the operator wrote true; the tag says what the host actually enforces.
const unixSocketsAllowed = computed(() => isUnixSocketsAllowed(draft.value))
const unixSocketsPill = computed(() => (effective.value?.unix_sockets ? sandboxSurfaceShort(effective.value.unix_sockets) : unixSocketsAllowed.value ? 'allowed' : 'refused'))
const unixSocketsState = computed<StatusState>(() => (unixSocketsAllowed.value ? 'warning' : 'success'))
const setUnixSockets = (value: boolean) => editor.patch({ unix_sockets: value })
// Holding shells to the proxy means something only while there is a proxy.
const hasEgressProxy = computed(() => Number(draft.value.egress_proxy) > 0)
const egressOnly = computed(() => hasEgressProxy.value && draft.value.egress_only === true)
const setEgressOnly = (value: boolean) => editor.patch({ egress_only: value })
const networkState = computed<StatusState>(() => (networkAllowed.value ? 'success' : 'error'))
const effectiveRows = computed(() => [
  { key: 'Files outside the workspace', value: formatSandboxSurface(effective.value?.filesystem) },
  { key: 'Network, for programs without it', value: formatSandboxSurface(effective.value?.network) },
  { key: 'Unix sockets', value: formatSandboxSurface(effective.value?.unix_sockets) },
  { key: 'Stopping other programs', value: formatSandboxSurface(effective.value?.signals) },
  { key: 'Reading other programs’ keys', value: formatSandboxSurface(effective.value?.environments) },
  { key: 'Where commands can connect', value: formatSandboxLimit(effective.value?.shell_ports) },
  { key: 'Shell sessions', value: 'pooled per (workspace, network on/off)' },
])

// ---- Sandboxing switch actions ------------------------------------------------
const toggleMaster = (value: boolean) => {
  if (value) {
    editor.patch({ enabled: true })
    return
  }
  confirmDialog({
    title: 'Disable sandboxing?',
    message:
      'The backend requires terminal execution: with the master off it refuses to start after the next restart. The filesystem/network switches below stay configured (and keep gating what runs) — prefer individual switches over the master.',
    type: 'warning',
    confirmText: 'Disable',
  }).then((ok) => {
    if (ok) editor.patch({ enabled: false })
  })
}

const toggleFilesystem = (value: boolean) => {
  // Explicit true/false once the operator touches it (absent meant ON).
  editor.patch({ filesystem: value })
}

const setNetwork = (value: boolean) => {
  if (!value && (networkAllowed.value || !networkDecided.value)) {
    confirmDialog({
      title: 'Restrict agent network?',
      message:
        'Network off blocks agent network tools (fetch/scan/search/connector sends) everywhere; inbound webhook receipt is unaffected. Terminal processes keep direct network access until the OS network layer or the egress proxy is enabled. Per-run grants stay configured but are inert while the host switch is off.',
      type: 'error',
      confirmText: 'Restrict network',
    }).then((ok) => {
      if (ok) editor.patch({ network: false })
    })
    return
  }
  editor.patch({ network: value })
}

const restrictNetwork = () => editor.patch({ network: false })
const keepNetworkAllowed = () => editor.patch({ network: true })

const handleSave = async () => {
  const ok = await editor.save()
  if (ok) toast.success('Security settings saved')
}

// ---- Page-level actions (destructive; backend service owns the calls) ---------
const handleClearRuntimeData = async () => {
  const ok = await confirmDialog({
    title: 'Clear runtime data?',
    message:
      'Clear all runtime state (per-workspace sessions, process logs, locks, runs, and app logs)? Config, secrets, and database are untouched. Active sessions/runs are stopped.',
    type: 'warning',
    confirmText: 'Clear',
  })
  if (!ok) return
  isResetting.value = true
  try {
    await AdminApiService.clearRuntimeData()
    toast.success('Runtime data cleared')
  } catch (e) {
    toast.error(`Could not clear runtime data: ${errorMessage(e)}`)
  } finally {
    isResetting.value = false
  }
}

const handleFactoryReset = async () => {
  const ok = await confirmDialog({
    title: 'Factory reset?',
    message:
      'Reset settings.yml, registry, and secrets to defaults and generate a NEW master key? All stored API keys are unrecoverable. Orchestrator DB, templates, and workspaces are untouched.',
    type: 'error',
    confirmText: 'Reset',
  })
  if (!ok) return
  isResetting.value = true
  try {
    const res = await AdminApiService.factoryReset()
    toast.success(
      res.key_externally_managed
        ? 'Factory reset complete (master key externally managed, reused)'
        : 'Factory reset complete. New master key generated.',
    )
  } catch (e) {
    toast.error(`Factory reset failed: ${errorMessage(e)}`)
  } finally {
    isResetting.value = false
  }
}

const handleWipeout = async () => {
  const ok = await confirmDialog({
    title: 'Wipe out (uninstall)?',
    message:
      'This permanently deletes everything the service created: configuration, settings, API keys/secrets, the orchestrator database, templates, logs, runs, and the workspaces directory. The server will stop afterwards. This cannot be undone.',
    type: 'error',
    confirmText: 'Wipe everything',
    cancelText: 'Cancel',
  })
  if (!ok) return
  isResetting.value = true
  try {
    await AdminApiService.wipeout()
    toast.success('Service wiped. The server is stopping.')
  } catch (e) {
    toast.error(`Wipeout failed: ${errorMessage(e)}`)
    isResetting.value = false
  }
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <LoadingState v-if="loading" label="Loading security settings" />

    <template v-else>
      <Panel v-show="inSecurity" title="Sandboxing">
        <div class="flex flex-col divide-y divide-hairline">
          <div class="switch-row">
            <div class="min-w-0">
              <div class="flex items-center gap-0.5"><p class="switch-title">Sandboxing master</p><InfoTip text="Keeps agent terminals running between commands. Off, each command runs on its own." /></div>
            </div>
            <BaseToggle :model-value="draft.enabled" label="Sandboxing master" hide-label @update:model-value="toggleMaster" />
          </div>

          <div v-if="!draft.enabled || !draft.functional" class="py-3">
            <Callout v-if="!draft.enabled" tone="warning" title="Persistent terminals disabled">
              Each agent command runs on its own. The file and network switches below still apply.
            </Callout>
            <Callout v-else tone="error" title="Terminal provider error">
              The terminal provider failed to start, so single-shot execution is used. Check the app log in Activity.
            </Callout>
          </div>

          <div class="switch-row">
            <div class="min-w-0">
              <div class="flex items-center gap-0.5"><p class="switch-title">Confine agent files to workspaces</p><InfoTip text="Agents can only read and change their own workspace and the folders you granted. Works on Linux and macOS with nothing to set up. Applies on restart." /></div>
              <StatusTag class="mt-2" :state="filesystemState" :label="`Effective: ${filesystemPill}`" />
            </div>
            <BaseToggle :model-value="filesystemOn" label="Confine agent files to workspaces" hide-label @update:model-value="toggleFilesystem" />
          </div>

          <div class="switch-row">
            <div class="min-w-0">
              <div class="flex items-center gap-0.5"><p class="switch-title">Allow agent network <span class="ml-2 font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted">Host master</span></p><InfoTip text="Off stops every agent network tool. On allows what each workspace or automation is granted. Terminal programs aren't blocked on every system; use the egress proxy to filter them." /></div>
              <StatusTag class="mt-2" :state="networkState" :label="`Effective: ${networkPill}`" />
            </div>
            <BaseToggle :model-value="networkAllowed" label="Allow agent network" hide-label @update:model-value="setNetwork" />
          </div>

          <div class="switch-row">
            <div class="min-w-0">
              <div class="flex items-center gap-0.5"><p class="switch-title">Let programs use Unix sockets</p><InfoTip text="Off blocks them, since they could reach system services. Turn on only if a tool fails with “permission denied” (tmux, Chromium, Docker). Applies on restart." /></div>
              <StatusTag class="mt-2" :state="unixSocketsState" :label="`Effective: ${unixSocketsPill}`" />
            </div>
            <BaseToggle :model-value="unixSocketsAllowed" label="Let programs use Unix sockets" hide-label @update:model-value="setUnixSockets" />
          </div>

          <!-- Migration banner: key absent = undecided (legacy allowed) -->
          <div v-if="draft.enabled && !networkDecided" class="py-3">
            <Callout tone="warning" title="Agent network is unrestricted (legacy default)">
              Until you choose, any workspace or automation the guardrails permit can use the network. Restricting is recommended; you can change it later.
              <template #actions>
                <BaseButton variant="primary" size="sm" @click="restrictNetwork">Restrict network</BaseButton>
                <BaseButton variant="secondary" size="sm" @click="keepNetworkAllowed">Keep allowed</BaseButton>
              </template>
            </Callout>
          </div>

          <div class="pt-3">
            <FormField
              label="Egress proxy port"
              hint="0 is off. Otherwise agent traffic goes through a local proxy that applies your allowed and denied domains. Applies on restart."
            >
              <template #default="{ id, describedBy }">
                <input
                  :id="id"
                  v-model.number="draft.egress_proxy"
                  :aria-describedby="describedBy"
                  type="number"
                  min="0"
                  max="65535"
                  class="form-control w-28 font-mono tabular-nums"
                  :disabled="!draft.enabled"
                />
              </template>
            </FormField>
          </div>

          <div class="switch-row">
            <div class="min-w-0">
              <div class="flex items-center gap-0.5"><p class="switch-title">Commands may only use the egress proxy</p><InfoTip text="Agent commands can then connect to the proxy and nowhere else. Programs that ignore proxy settings stop working, and so do connections to a server on this computer. Applies on restart." /></div>
              <p v-if="!hasEgressProxy" class="m-0 mt-1 text-[length:var(--text-small)] text-muted">Set an egress proxy port first.</p>
            </div>
            <BaseToggle :model-value="egressOnly" label="Commands may only use the egress proxy" hide-label :disabled="!hasEgressProxy" @update:model-value="setEgressOnly" />
          </div>
        </div>
      </Panel>

      <SettingsActions v-show="inSecurity || hasChanges" :dirty="hasChanges" :saving="saving" :error="saveError ? `Could not save the security settings: ${saveError}` : ''" save-label="Save security settings" @save="handleSave" @discard="editor.discard" />

      <Panel v-show="inLimits" title="Resource limits">
        <p class="m-0 max-w-[72ch] text-[length:var(--text-small)] text-secondary">
          Max memory <span class="font-mono tabular-nums text-primary">{{ draft.max_memory_mb }} MB</span> (informational) · max storage
          <span class="font-mono tabular-nums text-primary">{{ draft.max_storage_gb }} GB</span> per workspace.
          Storage is checked before each command, not a hard quota. Memory is capped by the service unit on Linux, not by the app.
        </p>
      </Panel>

      <Panel
        v-show="inSecurity"
        title="Effective enforcement"
        info="What this computer actually enforces. &quot;Not blocked&quot; comes with the reason. The word in brackets is the system feature that does the blocking."
      >
        <dl class="m-0 grid grid-cols-[max-content_minmax(0,1fr)] gap-x-6 gap-y-1.5 text-[length:var(--text-small)]">
          <template v-for="row in effectiveRows" :key="row.key">
            <dt class="text-muted">{{ row.key }}</dt>
            <dd class="m-0 font-mono text-primary">{{ row.value }}</dd>
          </template>
        </dl>
      </Panel>

      <SavedKeysCard v-if="inSecurity" />

      <TerminalMonitor v-if="inLimits && draft.enabled" />

      <Panel
        v-show="inLimits"
        title="Reset controls"
        info="Clearing and factory reset leave the database, templates and workspaces alone. Wipeout removes everything."
      >
        <div class="flex flex-wrap gap-2">
          <BaseButton variant="secondary" :disabled="isResetting" @click="handleClearRuntimeData">Clear runtime data</BaseButton>
          <BaseButton variant="danger" :disabled="isResetting" @click="handleFactoryReset">Factory reset</BaseButton>
          <BaseButton variant="danger" :disabled="isResetting" @click="handleWipeout">Wipeout (uninstall)</BaseButton>
        </div>
      </Panel>
    </template>
  </div>
</template>

<style scoped lang="postcss">
.switch-row {
  @apply flex items-start justify-between gap-4 py-3 first:pt-0;
}
.switch-title {
  @apply m-0 text-[length:var(--text-small)] font-medium text-primary;
}
</style>
