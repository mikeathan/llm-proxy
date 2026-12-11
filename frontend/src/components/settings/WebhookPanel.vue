<script setup lang="ts">
import { inject, computed } from "vue"
import type { Ref } from "vue"
import type { ConnectorConfig, VerifyState } from "../../types/admin"
import type { StatusState } from "../../types/ui"
import { useWebhook } from "../../composables/useWebhook"
import { useConfirm } from "../../composables/ui/useConfirm"
import BaseButton from "../common/buttons/BaseButton.vue"
import CopyButton from "../common/display/CopyButton.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import StatusTag from "../common/display/StatusTag.vue"
import FormField from "../common/forms/FormField.vue"
import Panel from "../common/layout/Panel.vue"
import { TUNNEL_GUIDES, WEBHOOK_GUIDE_PATH, explainWebhookProblem } from "../../constants/webhookProblems"

const props = defineProps<{
  name: string
  cfg: ConnectorConfig
}>()

// Parent provides these as writable Refs so the composable can mutate connectors
// (via the computed setter) and surface errors through the shared saveError display.
const connectors = inject("connectors") as unknown as Ref<Record<string, ConnectorConfig>>
const saveError = inject("saveError") as unknown as Ref<string>
const { webhookBaseUrl, defaultHost, webhookState, createWebhook, verifyWebhook, deleteWebhook } = useWebhook(connectors, saveError)
const { confirm } = useConfirm()

// Computed alias so the template reads s.host/s.creating instead of webhookState(name).host/...
const s = computed(() => webhookState(props.name))
const localEndpoint = computed(() => `${webhookBaseUrl.value}${props.name}`)

const lastFailure = computed(() => {
  const at = s.value.info?.last_error_date
  return at ? new Date(at * 1000).toLocaleString() : ""
})
const problem = computed(() => explainWebhookProblem(s.value.problemCode))
// The port this page is served from is the port the tunnel must forward to.
const appPort = window.location.port || "4001"
// Button presses (phone approvals) arrive as callback_query; a webhook registered before that existed lacks it.
const missingButtons = computed(
  () => s.value.verifyState === "registered" && !!s.value.info?.allowed_updates?.length && !s.value.info.allowed_updates.includes("callback_query"),
)

const VERIFY_TAG: Record<Exclude<VerifyState, "idle">, { state: StatusState; label: string }> = {
  checking: { state: "running", label: "Checking" },
  registered: { state: "success", label: "Registered" },
  unregistered: { state: "neutral", label: "Not registered" },
  error: { state: "error", label: "Error" },
}
const verifyTag = computed(() => (s.value.verifyState === "idle" ? null : VERIFY_TAG[s.value.verifyState]))
const urlMismatch = computed(
  () => s.value.verifyState === "registered" && !!s.value.info?.url && !!props.cfg.webhook_url && s.value.info.url !== props.cfg.webhook_url,
)

async function remove() {
  const ok = await confirm({
    title: `Unregister the webhook of ${props.name}?`,
    message: "Telegram stops delivering inbound messages to this connector until a webhook is registered again.",
    type: "warning",
    confirmText: "Unregister webhook",
  })
  if (ok) await deleteWebhook(props.name)
}
</script>

<template>
  <Panel :title="`Inbound webhook · ${name}`" preserve-case>
    <template #actions>
      <StatusTag v-if="verifyTag" v-bind="verifyTag" />
    </template>
    <p class="m-0 mb-4 text-[length:var(--text-small)] text-muted">
      Save the connector and any secret changes first, then click Register to register this app with Telegram. This is needed to receive messages; outgoing notifications work without a webhook. Register replaces any existing webhook for this bot and sets the bot's command menu (/new and the app's slash commands), replacing a menu set in BotFather.
    </p>
    <dl class="m-0 grid grid-cols-[max-content_minmax(0,1fr)] items-center gap-x-4 gap-y-2">
      <dt><MicroLabel>Registered</MicroLabel></dt>
      <dd class="m-0 flex min-w-0 items-center gap-2">
        <code v-if="cfg.webhook_url" class="truncate font-mono text-[length:var(--text-small)] text-primary">{{ cfg.webhook_url }}</code>
        <span v-else class="text-[length:var(--text-small)] text-faint">Not registered yet</span>
        <CopyButton v-if="cfg.webhook_url" :text="cfg.webhook_url" title="Copy registered URL" />
      </dd>
      <dt><MicroLabel>Local endpoint</MicroLabel></dt>
      <dd class="m-0 flex min-w-0 items-center gap-2">
        <code class="truncate font-mono text-[length:var(--text-small)] text-muted">{{ localEndpoint }}</code>
        <CopyButton :text="localEndpoint" title="Copy local endpoint" />
      </dd>
    </dl>

    <div class="mt-4 flex flex-wrap items-end gap-2">
      <FormField label="Public host" hint="A public HTTPS host that reaches this server, e.g. my-tunnel.ngrok.app. The app adds /api/v1/webhooks/ and the connector name. Telegram cannot reach localhost or a private address." class="min-w-[220px] max-w-sm flex-1">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="s.host" :aria-describedby="describedBy" :placeholder="defaultHost" type="text" class="form-control font-mono" autocomplete="off" />
        </template>
      </FormField>
      <BaseButton variant="secondary" size="sm" icon="play" :loading="s.creating" @click="createWebhook(name)">Register</BaseButton>
      <BaseButton variant="secondary" size="sm" icon="check" :loading="s.verifying" @click="verifyWebhook(name)">Verify</BaseButton>
      <BaseButton variant="danger" size="sm" icon="trash" :loading="s.deleting" @click="remove">Unregister</BaseButton>
    </div>

    <p v-if="s.verifyMsg" class="mb-0 mt-3 text-[length:var(--text-small)] text-muted">{{ s.verifyMsg }}</p>
    <p v-if="urlMismatch" class="mb-0 mt-1 text-[length:var(--text-small)] text-state-running">
      Telegram sees a different URL — create the webhook again with the current host.
    </p>
    <div v-if="problem" role="alert" class="mt-3 rounded-md border border-state-error/40 p-3 text-[length:var(--text-small)]">
      <p class="m-0 font-medium text-primary">{{ problem.title }}</p>
      <p class="m-0 mt-1 text-muted">{{ problem.why }}</p>
      <p class="m-0 mt-1 text-primary">{{ problem.fix }}</p>
      <p v-if="lastFailure" class="m-0 mt-1 text-faint">Telegram's last failed delivery: {{ lastFailure }}. If you have fixed it since, press Verify after a new message; a failure that is old and nothing is waiting can be ignored.</p>
      <details v-if="s.problemDetail" class="mt-2">
        <summary class="cursor-pointer text-muted">Details</summary>
        <code class="mt-1 block break-words font-mono text-faint">{{ s.problemDetail }}</code>
      </details>
    </div>
    <p v-if="s.warning" class="mb-0 mt-2 text-[length:var(--text-small)] text-state-running">{{ s.warning }}</p>
    <p v-if="missingButtons" class="mb-0 mt-2 text-[length:var(--text-small)] text-state-running">
      This webhook was registered before approval buttons existed. Press Register again so Telegram sends button presses.
    </p>
    <p v-if="s.statusMsg" role="status" class="mb-0 mt-1 text-[length:var(--text-small)] text-state-success">{{ s.statusMsg }}</p>

    <details class="mt-4" data-testid="tunnel-guide">
      <summary class="cursor-pointer text-[length:var(--text-small)] font-medium text-primary">Need an https address? Set up a tunnel</summary>
      <p class="mb-3 mt-2 text-[length:var(--text-small)] text-muted">
        Telegram only talks to https addresses on the public internet. Either option below gives you one without opening a port on your router.
        Expose only <code class="font-mono">/api/v1/webhooks/</code>: the admin pages must not be reachable through a tunnel. Give it a host of its own, not the one you use for the admin pages: if those sit behind Cloudflare Access, keep this host out of Access, or Telegram is sent the login page. The admin pages can have their own HTTPS in Settings → Safety → Sign-in &amp; access. Full steps and troubleshooting: <code class="font-mono">{{ WEBHOOK_GUIDE_PATH }}</code>.
      </p>
      <div v-for="g in TUNNEL_GUIDES" :key="g.id" class="mb-3">
        <p class="m-0 text-[length:var(--text-small)] font-medium text-primary">{{ g.name }} <span class="font-normal text-muted">— {{ g.summary }}</span></p>
        <ol class="m-0 mt-1 list-none space-y-1 p-0">
          <li v-for="(step, i) in g.steps(appPort)" :key="i" class="flex items-start gap-2">
            <pre class="m-0 min-w-0 flex-1 overflow-x-auto whitespace-pre-wrap break-words font-mono text-[length:var(--text-small)] text-muted">{{ step }}</pre>
            <CopyButton v-if="step.split('\n').some((l) => !l.startsWith('#'))" :text="step" title="Copy command" />
          </li>
        </ol>
        <a :href="g.docs.url" target="_blank" rel="noopener noreferrer" class="text-[length:var(--text-small)] text-accent">{{ g.docs.label }}</a>
      </div>
    </details>
  </Panel>
</template>
