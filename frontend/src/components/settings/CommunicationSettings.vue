<script setup lang="ts">
import { ref, computed, onMounted, provide, watch } from "vue"
import type { GlobalConfig, ConnectorConfig, ConnectorForm } from "../../types/admin"
import type { DataTableColumn } from "../../types/ui"
import { AdminApiService } from "../../services/admin/adminService"
import { useWebhook } from "../../composables/useWebhook"
import { useToolSecrets } from "../../composables/useToolSecrets"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useToast } from "../../composables/useToast"
import { AuthService } from "../../services/auth/authService"
import { newWebhookSecret, needsWebhookSecret } from "../../utils/webhookSecret"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import Callout from "../common/feedback/Callout.vue"
import Panel from "../common/layout/Panel.vue"
import DataTable from "../common/display/DataTable.vue"
import FormField from "../common/forms/FormField.vue"
import SettingsActions from "./SettingsActions.vue"
import WebhookPanel from "./WebhookPanel.vue"
import TelegramSetupHelp from "./TelegramSetupHelp.vue"
import EmailConnectorFields from "./EmailConnectorFields.vue"

// Settings · Communication: connectors the agent sends notifications and
// reports through. Connectors live in the shared configuration; each bot token
// is a stored secret, saved first by this section's Save. `configDirty` /
// `saving` / `configError` are the page's save state; typed tokens are reported
// to the page's unsaved-change guard via dirty-change.
const props = defineProps<{
  editConfig: GlobalConfig
  configDirty?: boolean
  saving?: boolean
  configError?: string
}>()

const emit = defineEmits<{
  (e: "update:editConfig", config: GlobalConfig): void
  (e: "updateConfig"): void
  (e: "discard"): void
  (e: "dirty-change", dirty: boolean): void
}>()

const TYPE_TELEGRAM = "telegram"
const TYPE_EMAIL = "email"
const CONNECTOR_TYPES = [
  { value: TYPE_TELEGRAM, label: "Telegram" },
  { value: TYPE_EMAIL, label: "Email" },
]
const EMPTY_FORM: ConnectorForm = {
  name: "", type: TYPE_TELEGRAM, chat_id: "", workspace_id: "", continuity_hours: "", owner_user_id: "", remote_approvals: "", token: "", webhook_token: "",
  host: "", port: "", security: "tls", username: "", from: "", to: "",
}
const EMAIL_SETTING_KEYS = ["host", "port", "security", "username", "from", "to"] as const
const NO_CONFINEMENT = "none"
const TEST_SENT = "Test email sent. Check the inbox it was sent to."
const SECRET_MASK = "********"
const SECRET_NOT_SET = "Not set"
const SECRET_STORED = "Stored"
const SECRET_CONFIGURED = "Configured"
const SECRET_PENDING = "Pending save"

const connectors = computed({
  get: () => props.editConfig.communication?.connectors ?? {},
  set: (val: Record<string, ConnectorConfig>) => {
    emit("update:editConfig", { ...props.editConfig, communication: { ...props.editConfig.communication, connectors: val } })
  },
})
const connectorNames = computed(() => Object.keys(connectors.value))
// Enabled connectors that receive messages but have no secret: the server refuses every call to them.
const withoutSecret = computed(() => connectorNames.value.filter((name) => needsWebhookSecret(connectors.value[name]!)))
const withInbound = computed(() => connectorNames.value.filter((name) => connectors.value[name]?.settings?.workspace_id))

const showForm = ref(false)
const isEmailForm = computed(() => form.value.type === TYPE_EMAIL)
const showTelegramHelp = ref(false)
const editingName = ref<string | null>(null)
const form = ref<ConnectorForm>({ ...EMPTY_FORM })

const saveError = ref("")
const tokenMgr = useToolSecrets("connector")
const { confirm } = useConfirm()
const toast = useToast()

watch(tokenMgr.isDirty, (dirty) => emit("dirty-change", dirty), { immediate: true })
const dirty = computed(() => !!props.configDirty || tokenMgr.isDirty.value)

const { verifyWebhook, clearWebhookState } = useWebhook(connectors, saveError)
// WebhookPanel child uses the same singleton composable via provide/inject
// and handles create/delete itself — parent only needs verify (for onMounted
// auto-check) and clearWebhookState (for removeConnector cleanup).
provide("connectors", connectors)
provide("saveError", saveError)

const isEditing = computed(() => editingName.value !== null)
const editedConnector = computed(() => editingName.value ? connectors.value[editingName.value] : undefined)
const editedToken = computed(() => editingName.value ? tokenMgr.tokens.value[editingName.value] : undefined)
const botTokenPlaceholder = computed(() => editedToken.value?.dirty ? SECRET_MASK : editedToken.value?.masked || SECRET_NOT_SET)
const botTokenStatus = computed(() => form.value.token || editedToken.value?.dirty ? SECRET_PENDING : editedToken.value?.masked ? SECRET_STORED : SECRET_NOT_SET)
const webhookSecretPlaceholder = computed(() => editedConnector.value?.settings?.webhook_token ? SECRET_MASK : SECRET_NOT_SET)
const webhookSecretStatus = computed(() => form.value.webhook_token ? SECRET_PENDING : editedConnector.value?.settings?.webhook_token ? SECRET_CONFIGURED : SECRET_NOT_SET)
// Adding under an existing name would silently replace that connector.
const nameHint = computed(() => {
  if (isEmailForm.value) return isEditing.value ? "Your label for this connector. The name cannot change." : "A label you choose, e.g. my-email."
  return isEditing.value
    ? "Your label for this connector. The name cannot change and is used in its webhook URL."
    : "A label you choose, e.g. my-telegram. The app uses it in the webhook URL; it does not need to match your Telegram bot name."
})
const nameTaken = computed(() => !isEditing.value && form.value.name.trim() in connectors.value)
// The server reads anything but a whole number of hours from 1 to 72 as "off" (and caps a larger one), so the form says so
// instead of saving a value that quietly does something else.
const MAX_CONTINUITY_HOURS = 72
const continuityError = computed(() => {
  const hours = form.value.continuity_hours.trim()
  if (isEmailForm.value || !hours) return ""
  const n = Number(hours)
  return /^\d+$/.test(hours) && n >= 1 && n <= MAX_CONTINUITY_HOURS ? "" : `Use a whole number of hours from 1 to ${MAX_CONTINUITY_HOURS}, or leave it empty.`
})
// The server accepts a message from a group only from owner_user_id (a group's chat ID names every member), so a group
// connector without one would receive nothing: the form says so instead of saving it.
const ownerUserError = computed(() => {
  if (isEmailForm.value) return ""
  const owner = form.value.owner_user_id.trim()
  if (owner) return /^\d+$/.test(owner) ? "" : "Use digits only: the number Telegram shows for your account."
  return form.value.chat_id.trim().startsWith("-") ? "A group chat needs an owner user ID: without it nobody in the group is let through." : ""
})
// Approvals go to a private chat only: a group's members would all read the tool and the request, and the owner user ID limits who can
// press, not who can read. The server skips a group connector too; the form says so instead of saving a switch that does nothing.
const approvalsError = computed(() =>
  !isEmailForm.value && form.value.remote_approvals === "on" && form.value.chat_id.trim().startsWith("-")
    ? "Approvals are sent to a private chat only: everyone in a group would read the request. Turn this off, or use a private chat ID."
    : "",
)
const canSubmit = computed(() => !!form.value.name.trim() && !nameTaken.value && !continuityError.value && !ownerUserError.value && !approvalsError.value)

onMounted(async () => {
  for (const name of connectorNames.value) {
    await tokenMgr.load(name)
    if (connectors.value[name]?.settings?.workspace_id) {
      await verifyWebhook(name)
    }
  }
})

function startAdd() {
  editingName.value = null
  form.value = { ...EMPTY_FORM }
  showForm.value = true
}

function editConnector(name: string) {
  const cfg = connectors.value[name]
  if (!cfg) return
  editingName.value = name
  form.value = {
    ...EMPTY_FORM,
    name,
    type: cfg.type,
    chat_id: cfg.settings?.chat_id ?? "",
    workspace_id: cfg.settings?.workspace_id ?? "",
    continuity_hours: cfg.settings?.continuity_hours ?? "",
    owner_user_id: cfg.settings?.owner_user_id ?? "",
    remote_approvals: cfg.settings?.remote_approvals ?? "",
    ...Object.fromEntries(EMAIL_SETTING_KEYS.map((key) => [key, cfg.settings?.[key] ?? EMPTY_FORM[key]])),
  }
  showForm.value = true
}

// Stages the connector in the configuration (saved by Save) and queues a typed
// token; an empty token field keeps the stored one.
function applyForm() {
  const name = form.value.name.trim()
  if (!canSubmit.value) return

  const existing = connectors.value[name]
  const settings = isEmailForm.value ? emailSettings() : telegramSettings(existing)

  const updated = { ...connectors.value }
  updated[name] = existing && isEditing.value
    ? { ...existing, settings }
    : { type: form.value.type, enabled: true, settings, secret_ref: form.value.token ? name : undefined }
  connectors.value = updated

  if (form.value.token) {
    tokenMgr.ensureTracked(name)
    tokenMgr.tokens.value[name]!.dirty = form.value.token
  }
  closeForm()
}

// An email connector has no chat, workspace or webhook: only the fields the server accepts for it, with blanks left out.
function emailSettings(): Record<string, string> {
  const settings: Record<string, string> = {}
  for (const key of EMAIL_SETTING_KEYS) {
    const value = form.value[key].trim()
    if (value) settings[key] = value
  }
  return settings
}

function telegramSettings(existing: ConnectorConfig | undefined): Record<string, string> {
  const settings: Record<string, string> = {}
  if (form.value.chat_id) settings.chat_id = form.value.chat_id
  if (form.value.workspace_id) settings.workspace_id = form.value.workspace_id
  if (form.value.continuity_hours.trim()) settings.continuity_hours = form.value.continuity_hours.trim()
  if (form.value.owner_user_id.trim()) settings.owner_user_id = form.value.owner_user_id.trim()
  if (form.value.remote_approvals === "on") settings.remote_approvals = "on"
  if (form.value.webhook_token) settings.webhook_token = form.value.webhook_token
  else if (isEditing.value && existing?.settings?.webhook_token) settings.webhook_token = existing.settings.webhook_token
  else if (settings.workspace_id) settings.webhook_token = newWebhookSecret()
  return settings
}

// Agents run as the same user as this service. Without file confinement, a command an agent runs can read the file that
// holds the stored password; say so where the password is entered. Asked once, only when email is in play.
const unconfined = ref(false)
const confinementChecked = ref(false)
const emailInPlay = computed(() => connectorNames.value.some((n) => connectors.value[n]?.type === TYPE_EMAIL) || (showForm.value && isEmailForm.value))
watch(emailInPlay, async (inPlay) => {
  if (!inPlay || confinementChecked.value) return
  confinementChecked.value = true
  try {
    unconfined.value = (await AuthService.exposure()).sandbox.filesystem === NO_CONFINEMENT
  } catch {
    // The notice is advice; without the answer there is nothing to show.
  }
}, { immediate: true })

const testing = ref<string | null>(null)
const testFailure = ref<{ name: string; message: string } | null>(null)

// Sends the fixed test message through the saved connector (the server asks for the passphrase again).
async function sendTest(name: string) {
  testing.value = name
  testFailure.value = null
  try {
    await AdminApiService.testConnector(name)
    toast.success(TEST_SENT)
  } catch (err) {
    testFailure.value = { name, message: err instanceof Error ? err.message : String(err) }
  } finally {
    testing.value = null
  }
}

async function removeConnector(name: string) {
  const cfg = connectors.value[name]
  if (!cfg) return
  const ok = await confirm({
    title: `Remove ${name}?`,
    message: cfg.type === TYPE_EMAIL
      ? "Its stored password is deleted now; the connector itself is removed when you save."
      : "Its saved webhook is unregistered before its stored bot token is deleted. These actions happen now; the connector itself is removed when you save.",
    type: "warning",
    confirmText: "Remove",
  })
  if (!ok) return
  saveError.value = ""
  try {
    if (cfg.webhook_url) {
      await AdminApiService.deleteConnectorWebhook(name)
      connectors.value = { ...connectors.value, [name]: { ...cfg, webhook_url: undefined } }
      clearWebhookState(name)
    }
    await AdminApiService.deleteToolSecret("connector", name)
    const updated = { ...connectors.value }
    delete updated[name]
    connectors.value = updated
    delete tokenMgr.tokens.value[name]
    clearWebhookState(name)
  } catch (err) {
    // Keep the connector and its token available when cleanup fails.
    saveError.value = `Failed to remove ${name}: ${err instanceof Error ? err.message : String(err)}`
  }
}

function setEnabled(name: string, enabled: boolean) {
  const current = connectors.value[name]
  if (!current) return
  const next = { ...current, enabled }
  if (needsWebhookSecret(next)) next.settings = { ...next.settings, webhook_token: newWebhookSecret() }
  connectors.value = { ...connectors.value, [name]: next }
}

// Stages a new secret for a connector that has none (saved by Save; Register then tells Telegram).
function createSecret(name: string) {
  const current = connectors.value[name]
  if (current) connectors.value = { ...connectors.value, [name]: { ...current, settings: { ...current.settings, webhook_token: newWebhookSecret() } } }
}

function closeForm() {
  showForm.value = false
  editingName.value = null
  form.value = { ...EMPTY_FORM }
}

async function save() {
  saveError.value = ""
  if (await tokenMgr.saveDirty(saveError)) {
    emit("updateConfig")
  }
}

function discard() {
  saveError.value = ""
  tokenMgr.discard()
  closeForm()
  emit("discard")
}

const COLUMNS: DataTableColumn<string>[] = [
  { key: "name", label: "Connector", value: (name) => name },
  { key: "type", label: "Type" },
  { key: "target", label: "Sends to" },
  { key: "enabled", label: "Enabled" },
  { key: "actions", label: "Actions" },
]
</script>

<template>
  <div class="flex flex-col gap-4">
    <Callout v-for="name in withoutSecret" :key="`nosecret-${name}`" tone="warning" :title="`${name} is not receiving messages`">
      It has no webhook secret, so inbound calls are refused. Create one, save, then register the webhook again.
      <template #actions>
        <BaseButton variant="secondary" size="sm" @click="createSecret(name)">Create a secret</BaseButton>
      </template>
    </Callout>

    <Callout v-if="unconfined && emailInPlay" tone="warning" title="Agents are not confined from this computer's files">
      While file confinement is off, an agent command could read the stored password's key. Use a send-only key or app password, and turn confinement on in Settings → Safety → Sandboxing.
    </Callout>
    <Callout v-if="testFailure" tone="error" :title="`Test email to ${testFailure.name} failed`">{{ testFailure.message }}</Callout>

    <Panel title="Connectors" flush>
      <template #actions>
        <BaseButton variant="ghost" size="sm" @click="showTelegramHelp = true">Telegram setup help</BaseButton>
        <BaseButton v-if="!showForm" variant="ghost" size="sm" icon="plus" @click="startAdd">Add connector</BaseButton>
      </template>
      <DataTable
        :columns="COLUMNS"
        :rows="connectorNames"
        :row-key="(name) => name"
        caption="Connectors"
        empty-title="No connectors"
        empty-body="Add a Telegram or email connector so the agent can send notifications and reports."
      >
        <template #mobile-row="{ row }">
          <div class="flex min-w-0 flex-col gap-1 text-left" data-test="connector-row">
            <div class="flex min-w-0 items-center justify-between gap-3">
              <span class="min-w-0 truncate font-mono text-primary">{{ row }}</span>
              <span class="flex min-h-11 flex-none items-center"><BaseToggle :model-value="!!connectors[row]?.enabled" :label="`Enable ${row}`" hide-label @update:model-value="setEnabled(row, $event)" /></span>
            </div>
            <span class="truncate text-[length:var(--text-small)] text-muted"><span class="capitalize">{{ connectors[row]?.type }}</span> · {{ connectors[row]?.settings?.chat_id || connectors[row]?.settings?.to || "—" }}</span>
            <span class="-ml-2 flex flex-wrap items-center gap-1">
              <BaseButton v-if="connectors[row]?.type === TYPE_EMAIL" variant="ghost" size="sm" :disabled="dirty || testing === row" @click="sendTest(row)">Send test email</BaseButton>
              <BaseButton variant="ghost" size="sm" icon="edit" icon-only :label="`Edit ${row}`" @click="editConnector(row)" />
              <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="`Remove ${row}`" @click="removeConnector(row)" />
            </span>
          </div>
        </template>
        <template #cell-name="{ row }"><span class="font-mono text-primary">{{ row }}</span></template>
        <template #cell-type="{ row }"><span class="capitalize">{{ connectors[row]?.type }}</span></template>
        <template #cell-target="{ row }">
          <span class="font-mono text-muted">{{ connectors[row]?.settings?.chat_id || connectors[row]?.settings?.to || "—" }}</span>
        </template>
        <template #cell-enabled="{ row }">
          <BaseToggle :model-value="!!connectors[row]?.enabled" :label="`Enable ${row}`" hide-label @update:model-value="setEnabled(row, $event)" />
        </template>
        <template #cell-actions="{ row }">
          <span class="inline-flex items-center gap-1">
            <BaseButton
              v-if="connectors[row]?.type === TYPE_EMAIL"
              variant="ghost"
              size="sm"
              :disabled="dirty || testing === row"
              :title="dirty ? 'Save your changes first: the test uses the saved settings.' : 'Send one test message to the saved address'"
              @click="sendTest(row)"
            >Send test email</BaseButton>
            <BaseButton variant="ghost" size="sm" icon="edit" icon-only :label="`Edit ${row}`" @click="editConnector(row)" />
            <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="`Remove ${row}`" @click="removeConnector(row)" />
          </span>
        </template>
      </DataTable>
    </Panel>

    <Panel v-if="showForm" :title="isEditing ? `Edit ${editingName}` : 'New connector'" preserve-case>
      <form class="flex flex-col gap-4" @submit.prevent="applyForm">
        <p v-if="isEmailForm" class="m-0 text-[length:var(--text-small)] text-muted">
          Send-only: nothing is read from your mailbox. A dedicated sending account or send-only key is safest.
        </p>
        <p v-else class="m-0 text-[length:var(--text-small)] text-muted">
          Enter a bot token and Chat ID to send. To receive too, add a workspace and register a webhook after saving.
        </p>
        <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,240px),1fr))] gap-4">
          <FormField
            label="Connector name"
            :hint="nameHint"
            :error="nameTaken ? `A connector named ${form.name.trim()} already exists — edit it instead.` : undefined"
          >
            <template #default="{ id, describedBy, invalid }">
              <input :id="id" v-model="form.name" :aria-describedby="describedBy" :aria-invalid="invalid" :readonly="isEditing" type="text" class="form-control font-mono read-only:text-muted" autocomplete="off" />
            </template>
          </FormField>
          <FormField label="Type">
            <template #default="{ id }">
              <select :id="id" v-model="form.type" :disabled="isEditing" class="form-control">
                <option v-for="option in CONNECTOR_TYPES" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
            </template>
          </FormField>
          <EmailConnectorFields
            v-if="isEmailForm"
            :form="form"
            :is-editing="isEditing"
            :password-placeholder="botTokenPlaceholder"
            :password-status="botTokenStatus"
            @update:form="form = $event"
          />
          <template v-else>
          <FormField label="Chat ID" hint="The chat to send to: e.g. 987654321 for you alone, or -1001234567890 for a group (a group also needs the owner user ID below). This is separate from the bot token.">
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="form.chat_id" :aria-describedby="describedBy" type="text" class="form-control font-mono" autocomplete="off" />
            </template>
          </FormField>
          <FormField label="Owner user ID" :error="ownerUserError" hint="Only this Telegram user’s messages are let through. Required for a group, optional for a private chat. A dropped message’s sender ID is in the backend log.">
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="form.owner_user_id" :aria-describedby="describedBy" type="text" inputmode="numeric" class="form-control font-mono" autocomplete="off" />
            </template>
          </FormField>
          <FormField label="Workspace for inbound messages" hint="Optional. The workspace ID that handles incoming messages. Leave blank to only send notifications.">
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="form.workspace_id" :aria-describedby="describedBy" type="text" class="form-control font-mono" autocomplete="off" />
            </template>
          </FormField>
          <FormField label="Keep one conversation going for (hours)" :error="continuityError" hint="Optional, 1 to 72. A message sent within this many hours of the last continues the same conversation; send /new to start afresh. Empty starts a new conversation each time.">
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="form.continuity_hours" :aria-describedby="describedBy" type="text" inputmode="numeric" class="form-control font-mono" autocomplete="off" />
            </template>
          </FormField>
          <FormField label="Approve blocked tool calls from this chat" :error="approvalsError" hint="Ask here when a guardrail blocks the agent, with Approve once, Deny and Always allow. The tool, reason and a shortened request are sent (never one that looks like a secret). The first answer wins. Needs the workspace, a webhook secret and, in a group, an owner user ID.">
            <template #default="{ id, describedBy }">
              <BaseToggle :id="id" :model-value="form.remote_approvals === 'on'" :described-by="describedBy" label="Approve blocked tool calls from this chat" @update:model-value="form.remote_approvals = $event ? 'on' : ''" />
            </template>
          </FormField>
          <FormField label="Bot token" :hint="isEditing ? 'Paste the full token, including the colon, to replace it. Leave empty to keep the stored one.' : 'The full token from @BotFather, including the colon (123456789:example-token). Stored encrypted.'">
            <template #tag><span class="font-mono text-[length:var(--text-micro)] text-faint">{{ botTokenStatus }}</span></template>
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="form.token" :placeholder="botTokenPlaceholder" :aria-describedby="describedBy" type="password" class="form-control font-mono" autocomplete="new-password" data-1p-ignore data-lpignore="true" />
            </template>
          </FormField>
          <FormField label="Webhook secret token" :hint="isEditing ? 'Leave empty to keep it. A new one applies after you save and register again.' : 'Needed to receive messages. Leave empty to create one, or use 1–256 letters, numbers, _ or -.'">
            <template #tag><span class="font-mono text-[length:var(--text-micro)] text-faint">{{ webhookSecretStatus }}</span></template>
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="form.webhook_token" :placeholder="webhookSecretPlaceholder" :aria-describedby="describedBy" type="password" class="form-control font-mono" autocomplete="new-password" data-1p-ignore data-lpignore="true" />
            </template>
          </FormField>
          </template>
        </div>
        <details v-if="!isEmailForm" class="text-[length:var(--text-small)] text-muted">
          <summary class="cursor-pointer text-secondary focus-visible:outline-none focus-visible:ring-2">How to find your Telegram values</summary>
          <ol class="m-0 mt-3 list-decimal space-y-2 pl-5">
            <li>
              <strong class="text-secondary">Bot token:</strong> In @BotFather, use /mybots, pick your bot, then API Token. Copy all of it, including the number and colon.
            </li>
            <li>
              <strong class="text-secondary">Chat ID:</strong> Open a chat with your bot, press Start and send a message. Before registering a webhook, call Telegram's getUpdates API using your bot token and copy message.chat.id from that message. For a group, add the bot and send it a command in that group, then copy that message's chat ID, including the minus sign.
              Use <code class="break-all font-mono">https://api.telegram.org/bot&lt;YOUR_BOT_TOKEN&gt;/getUpdates</code>, replacing &lt;YOUR_BOT_TOKEN&gt; with the full token.
              <a href="https://core.telegram.org/bots/api#getupdates" target="_blank" rel="noopener noreferrer" class="text-accent-brand underline">Telegram getUpdates instructions</a>.
              getUpdates is unavailable while a webhook is registered; reuse your saved chat ID or obtain it from the incoming webhook payload.
            </li>
            <li>
              <strong class="text-secondary">Workspace ID:</strong> Open the workspace in this app. Its ID is the part of the address immediately after /workspaces/.
            </li>
          </ol>
        </details>
        <p class="m-0 text-[length:var(--text-small)] text-muted">
          {{ isEditing ? 'Click Apply changes' : 'Click Add connector' }}, then Save communication settings.
          <template v-if="isEmailForm">Then use Send test email to check it. Saving a new address or server asks for your passphrase.</template>
          <template v-else>If you entered a workspace, use the Inbound webhook panel's Public host and Register button to register with Telegram.</template>
        </p>
        <div class="flex flex-wrap justify-end gap-2">
          <BaseButton variant="ghost" @click="closeForm">Cancel</BaseButton>
          <BaseButton type="submit" variant="secondary" :disabled="!canSubmit">{{ isEditing ? "Apply changes" : "Add connector" }}</BaseButton>
        </div>
      </form>
    </Panel>

    <template v-if="!showForm">
      <WebhookPanel v-for="name in withInbound" :key="`url-${name}`" :name="name" :cfg="connectors[name]!" />
    </template>

    <SettingsActions :dirty="dirty" :saving="saving" :error="saveError || configError" save-label="Save communication settings" @save="save" @discard="discard" />
    <TelegramSetupHelp v-model:open="showTelegramHelp" />
  </div>
</template>
