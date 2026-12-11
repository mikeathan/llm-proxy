<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import Callout from "../common/feedback/Callout.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import StatusTag from "../common/display/StatusTag.vue"
import CodeStep from "../common/display/CodeStep.vue"
import ProxyFlowDiagram from "./ProxyFlowDiagram.vue"
import { AuthService } from "../../services/auth/authService"
import { errorMessage } from "../../utils/errors"
import type { AuthExposure } from "../../types/auth"
import { LAN_PLACEHOLDER, PROXY_GUIDES, PROXY_PLACEHOLDER_HOST } from "../../constants/proxyGuides"
import type { ProxyGuideId, ProxyMode } from "../../types/proxyGuides"

// Settings · Sign-in · Secure access: a guided checklist for putting a TLS front end in front of this server. The app does
// not install or run the proxy (ADR-0133, ADR-0134); it reads what the server saw, offers the two safe writes (allow the
// name, trust the proxy this page came through) and re-checks. Every write needs the passphrase again.
const emit = defineEmits<{ (e: "changed"): void }>()

const exposure = ref<AuthExposure | null>(null)
const error = ref("")
const actionError = ref("")
const busy = ref<"" | "host" | "trust" | "check">("")
const hostInput = ref("")
const choice = ref<ProxyGuideId>("caddy")
const mode = ref<ProxyMode>("native")
const appPort = window.location.port || "4001"

async function load() {
  try {
    exposure.value = await AuthService.exposure()
    error.value = ""
  } catch (err) {
    error.value = errorMessage(err, "The connection details could not be read.")
  }
}
onMounted(load)

async function run(kind: "host" | "trust" | "check", action: () => Promise<unknown>) {
  busy.value = kind
  actionError.value = ""
  try {
    await action()
    await load()
    emit("changed")
  } catch (err) {
    actionError.value = errorMessage(err, "That did not work.")
  } finally {
    busy.value = ""
  }
}

const addHost = () => run("host", async () => {
  await AuthService.addAllowedHost(hostInput.value)
  hostInput.value = ""
})
// A proxy on another machine is trusted only after the person has seen its address: the server wants that same address back.
const trust = () => run("trust", () => AuthService.trustProxy(conn.value?.peer_remote ? conn.value.peer : undefined))
const recheck = () => run("check", async () => undefined)

const guide = computed(() => PROXY_GUIDES.find((g) => g.id === choice.value) ?? PROXY_GUIDES[0]!)
const chosenHost = computed(() => exposure.value?.allowed_hosts[0] ?? PROXY_PLACEHOLDER_HOST)
// This machine's address for a proxy that forwards from elsewhere: the one the page was opened by, when it is an IPv4 address.
const lanAddress = /^\d{1,3}(\.\d{1,3}){3}$/.test(window.location.hostname) && !window.location.hostname.startsWith("127.") ? window.location.hostname : LAN_PLACEHOLDER
// A guide with one way to run it shows no choice; switching to a guide without the chosen way falls back to the first.
const activeMode = computed<ProxyMode>(() => (guide.value.modes.includes(mode.value) ? mode.value : guide.value.modes[0]!))
const steps = computed(() => guide.value.steps({ host: chosenHost.value, port: appPort, lan: lanAddress }, activeMode.value))
const options = PROXY_GUIDES.map((g) => ({ value: g.id, label: g.name }))
const modeOptions = [{ value: "native", label: "On the machine" }, { value: "docker", label: "In Docker" }]

const encrypted = computed(() => !!exposure.value?.encrypted)
const conn = computed(() => exposure.value?.connection)
// What step 3 can say, from the single request the server saw.
const trustState = computed<"done" | "offer" | "no-header" | "plain-http" | "direct">(() => {
  const c = conn.value
  if (!c) return "direct"
  if (c.peer_trusted && encrypted.value) return "done"
  if (c.can_trust_peer) return "offer"
  if (c.peer_trusted) return "plain-http"
  if (c.peer && ["127.0.0.1", "::1"].includes(c.peer) && !c.forwarded_proto) return "no-header"
  if (c.forwarded_proto && c.forwarded_proto !== "https") return "plain-http"
  return "direct"
})
const hasName = computed(() => (exposure.value?.allowed_hosts.length ?? 0) > 0)
const showBindStep = computed(() => encrypted.value && !!exposure.value?.listening.network)
// With the proxy on this machine the plain port can be closed; a proxy on another machine needs it open to that machine only.
const proxyIsRemote = computed(() => !!conn.value?.peer_remote)
const openUrl = computed(() => (hasName.value ? `https://${exposure.value!.allowed_hosts[0]}` : ""))
</script>

<template>
  <Panel title="Secure access (HTTPS)" preserve-case data-test="proxy-setup" info="Put a TLS front end (Caddy, Tailscale or nginx) in front of this server so your passphrase is not sent in clear. This page guides the setup and checks it; it does not install or run the proxy.">
    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="proxy-error">{{ error }}</p>
    <div v-else-if="exposure" class="flex flex-col gap-6">
      <div class="flex flex-wrap items-center gap-2" data-test="proxy-status">
        <StatusTag :state="encrypted ? 'success' : 'neutral'" :label="encrypted ? 'This page is encrypted' : 'This page is not encrypted'" />
        <p class="m-0 text-[length:var(--text-small)] text-muted">
          {{ encrypted ? "Your passphrase and session travel over https." : "A proxy gives you https. Follow the four steps; each says what it saw." }}
        </p>
      </div>

      <ProxyFlowDiagram :port="appPort" />

      <p v-if="actionError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="proxy-action-error">{{ actionError }}</p>

      <!-- 1. Name -->
      <section class="flex flex-col gap-2" data-test="proxy-step-name" aria-labelledby="proxy-step-1">
        <h3 id="proxy-step-1" class="m-0 flex items-center gap-2 text-[length:var(--text-body)] font-semibold text-primary">
          <span class="text-accent">1</span> Name
          <StatusTag v-if="hasName" state="success" label="Added" />
        </h3>
        <p class="m-0 text-[length:var(--text-small)] text-muted">
          The admin pages answer to an IP address, localhost and this machine’s own name. A proxy uses a name of its own (like <code class="font-mono">llm.example.com</code> or <code class="font-mono">machine.tailnet.ts.net</code>), so allow it first. Do this from the address you use now; an allowed name is only ever added here, never removed.
        </p>
        <p v-if="hasName" class="m-0 text-[length:var(--text-small)]" data-test="proxy-hosts">Allowed: <code class="break-all font-mono">{{ exposure.allowed_hosts.join(", ") }}</code></p>
        <form class="flex flex-wrap items-end gap-2" novalidate @submit.prevent="addHost">
          <FormField label="Name to allow" hint="The name only, with no https:// and no port." class="min-w-[220px] max-w-sm flex-1">
            <template #default="{ id, describedBy }">
              <input :id="id" v-model="hostInput" :aria-describedby="describedBy" :placeholder="PROXY_PLACEHOLDER_HOST" type="text" class="form-control font-mono" autocomplete="off" autocapitalize="off" spellcheck="false" />
            </template>
          </FormField>
          <BaseButton type="submit" variant="secondary" icon="plus" class-name="max-sm:!h-11" :loading="busy === 'host'" :disabled="!hostInput.trim()">Allow name</BaseButton>
        </form>
      </section>

      <!-- 2. Proxy -->
      <section class="flex flex-col gap-3" data-test="proxy-step-proxy" aria-labelledby="proxy-step-2">
        <h3 id="proxy-step-2" class="m-0 text-[length:var(--text-body)] font-semibold text-primary"><span class="text-accent">2</span> Set up the proxy</h3>
        <SegmentedControl v-model="choice" :options="options" label="Proxy" variant="tabs" touch />
        <div v-if="guide.modes.length > 1" class="flex flex-wrap items-center gap-2" data-test="proxy-mode">
          <span class="text-[length:var(--text-small)] text-muted">Run it</span>
          <SegmentedControl :model-value="activeMode" :options="modeOptions" label="How the proxy runs" touch @update:model-value="mode = $event as ProxyMode" />
        </div>
        <div :key="guide.id + activeMode" class="flex flex-col gap-3" data-test="proxy-guide">
          <p class="m-0 text-[length:var(--text-small)] text-secondary"><strong class="text-primary">{{ guide.name }}</strong> — {{ guide.tagline }} {{ guide.suits }}</p>
          <div>
            <p class="m-0 text-[length:var(--text-small)] font-medium text-primary">You need</p>
            <ul class="m-0 mt-1 list-disc pl-5 text-[length:var(--text-small)] text-muted"><li v-for="n in guide.needs" :key="n">{{ n }}</li></ul>
          </div>
          <ol class="m-0 flex list-none flex-col gap-4 p-0">
            <li v-for="(s, i) in steps" :key="s.title" class="flex min-w-0 gap-3" data-test="guide-step">
              <span aria-hidden="true" class="flex h-7 w-7 flex-none items-center justify-center rounded-full bg-surface-active text-[length:var(--text-small)] font-semibold text-primary">{{ i + 1 }}</span>
              <div class="flex min-w-0 flex-1 flex-col gap-2">
                <p class="m-0 text-[length:var(--text-small)] font-semibold text-primary">{{ s.title }}</p>
                <p v-if="s.body" class="m-0 text-[length:var(--text-small)] text-muted">{{ s.body }}</p>
                <CodeStep v-if="s.code" :code="s.code" :label="s.codeLabel" />
                <p v-if="s.caution" class="m-0 border-l-2 border-state-running pl-2 text-[length:var(--text-small)] text-secondary">{{ s.caution }}</p>
                <p v-if="s.links?.length" class="m-0 flex flex-wrap gap-x-4 gap-y-1">
                  <a v-for="l in s.links" :key="l.url" :href="l.url" target="_blank" rel="noopener noreferrer" class="inline-flex min-h-11 items-center text-[length:var(--text-small)] text-accent sm:min-h-0">{{ l.label }} ↗</a>
                </p>
              </div>
            </li>
          </ol>
          <p class="m-0 text-[length:var(--text-small)] text-muted">{{ guide.forwardedProto }}</p>
        </div>
      </section>

      <!-- 3. Trust -->
      <section class="flex flex-col gap-2" data-test="proxy-step-trust" aria-labelledby="proxy-step-3">
        <h3 id="proxy-step-3" class="m-0 flex items-center gap-2 text-[length:var(--text-body)] font-semibold text-primary">
          <span class="text-accent">3</span> Trust the proxy
          <StatusTag v-if="trustState === 'done'" state="success" label="Trusted" />
        </h3>
        <Callout v-if="trustState === 'offer'" tone="info" :title="conn!.peer_remote ? 'Is this the machine that runs your proxy?' : 'You are on the proxy now'" data-test="trust-offer">
          <template v-if="conn!.peer_remote">
            This page arrived from <code class="font-mono">{{ conn!.peer }}</code>, another address on your network, and the proxy there says https. If that is the computer or container that runs your proxy (cloudflared, Caddy…), trust it: the server then believes its “this was https” note and counts visitors by the address it forwards. If you do not recognise it, do not.
          </template>
          <template v-else>
            This page arrived from <code class="font-mono">{{ conn!.peer }}</code> on this machine and the proxy says https. Trusting it makes the server believe that note, so this page counts as encrypted. Only this one address is added.
          </template>
          <template #actions><BaseButton variant="primary" icon="check" class-name="max-sm:!h-11" :loading="busy === 'trust'" @click="trust">{{ conn!.peer_remote ? `Yes, trust ${conn!.peer}` : "Trust this proxy" }}</BaseButton></template>
        </Callout>
        <p v-else-if="trustState === 'done'" class="m-0 text-[length:var(--text-small)] text-secondary" data-test="trust-done">The proxy at <code class="font-mono">{{ conn!.peer }}</code> is trusted and this page came over https.</p>
        <Callout v-else-if="trustState === 'no-header'" tone="warning" title="The proxy did not say https" data-test="trust-no-header">
          This page came from a proxy on this machine but without an <code class="font-mono">X-Forwarded-Proto</code> header, so the server cannot tell it was https. Make the proxy send it (nginx: <code class="font-mono">proxy_set_header X-Forwarded-Proto $scheme;</code>). If your proxy cannot, use Caddy in front, or keep the server on 127.0.0.1.
        </Callout>
        <Callout v-else-if="trustState === 'plain-http'" tone="warning" title="This page did not come over https" data-test="trust-plain">
          Open the page through the proxy’s https address{{ openUrl ? ` (${openUrl})` : "" }} and come back to this page there. The button appears only on a request that came through the proxy.
        </Callout>
        <div v-else class="flex flex-col gap-2 text-[length:var(--text-small)] text-muted" data-test="trust-direct">
          <p class="m-0">You are on this page directly, not through a proxy. When steps 1 and 2 are done, open the page through the proxy’s address{{ openUrl ? ` (${openUrl})` : "" }}, sign in, and return to Settings → Safety → Sign-in &amp; access. “Trust this proxy” appears here.</p>
          <p v-if="exposure.trusted_proxies.length" class="m-0">Already trusted: <code class="font-mono">{{ exposure.trusted_proxies.join(", ") }}</code></p>
        </div>
        <p class="m-0 text-[length:var(--text-small)] text-muted">Only one exact address is ever trusted from this page, and only a private one (this machine, your home network, a Docker network). A public address or a range is not offered: a wrong range would let anyone forge the address the sign-in lockout counts. Write those by hand in <code class="font-mono">server.trusted_proxies</code> in settings.yml.</p>
      </section>

      <!-- 4. Check -->
      <section class="flex flex-col gap-2" data-test="proxy-step-check" aria-labelledby="proxy-step-4">
        <h3 id="proxy-step-4" class="m-0 text-[length:var(--text-body)] font-semibold text-primary"><span class="text-accent">4</span> Check</h3>
        <p class="m-0 text-[length:var(--text-small)] text-muted">Reads the connection again: the “not encrypted” warning above goes away when this page comes over https through a trusted proxy.</p>
        <div><BaseButton variant="secondary" icon="refresh" class-name="max-sm:!h-11" :loading="busy === 'check'" @click="recheck">Check again</BaseButton></div>
        <Callout v-if="showBindStep && !proxyIsRemote" tone="info" title="Next: close the plain port" data-test="bind-next">
          The server still listens on <code class="font-mono">{{ exposure.listening.address }}</code>, so other machines can reach it without https. With the proxy on this machine, set <code class="font-mono">server.bind</code> to <code class="font-mono">127.0.0.1:{{ appPort }}</code> in settings.yml and restart the service. Do this from the proxy’s address: a page opened directly from another machine loses its connection after the restart.
        </Callout>
        <Callout v-else-if="showBindStep" tone="info" title="Next: limit who can reach the plain port" data-test="bind-remote">
          Your proxy is on another machine (<code class="font-mono">{{ conn!.peer }}</code>), so the server must keep listening on the network: do not set <code class="font-mono">server.bind</code> to 127.0.0.1, or the proxy loses its connection. Instead let only <code class="font-mono">{{ conn!.peer }}</code> reach port {{ appPort }} in your firewall (the Cloudflare guide shows a ufw example). A proxy in Docker is the same case.
        </Callout>
      </section>
    </div>
  </Panel>
</template>
