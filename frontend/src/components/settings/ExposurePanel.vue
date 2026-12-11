<script setup lang="ts">
import { onMounted, ref } from "vue"
import Panel from "../common/layout/Panel.vue"
import Callout from "../common/feedback/Callout.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { AuthService } from "../../services/auth/authService"
import { errorMessage } from "../../utils/errors"
import type { AuthExposure, ExposureWebhook } from "../../types/auth"
import { explainWebhookProblem } from "../../constants/webhookProblems"

// Settings · Sign-in · Exposure: where the server listens and what protects it, with each item that needs attention saying
// what to do. It holds no secret, and it reads only what the server reports.
// "open-guide" asks the page to open the Set up HTTPS guide, which it hosts so the guide stays open when this card re-reads.
const emit = defineEmits<{ (e: "open-guide"): void }>()
const exposure = ref<AuthExposure | null>(null)
const error = ref("")

onMounted(async () => {
  try {
    exposure.value = await AuthService.exposure()
  } catch (err) {
    error.value = errorMessage(err, "The exposure summary could not be read.")
  }
})

// One line per connector, from what the server already knows: nothing here calls Telegram.
function webhookLine(w: ExposureWebhook): string {
  const bad = explainWebhookProblem(w.address_problem)
  if (bad) return `${bad.title}.`
  const parts: string[] = []
  parts.push(w.last_delivery ? `last message ${new Date(w.last_delivery).toLocaleString()}` : "no message since the app started")
  if (w.verified) {
    const v = explainWebhookProblem(w.verified.code)
    parts.push(v ? `Telegram reported: ${v.title.toLowerCase()}` : "Telegram reported no problem when last verified")
    if (!w.verified.buttons) parts.push("approval buttons need Register again")
  }
  return parts.join(" · ")
}

const yesNo = (on: boolean, yes: string, no: string) => (on ? yes : no)
</script>

<template>
  <Panel title="Exposure" preserve-case data-test="exposure">
    <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="exposure-error">{{ error }}</p>
    <div v-else-if="exposure" class="flex flex-col gap-4">
      <div v-if="exposure.attention.length" class="flex flex-col gap-2" data-test="exposure-attention">
        <Callout v-for="a in exposure.attention" :key="a.id" tone="warning" :title="a.text">{{ a.fix }}</Callout>
      </div>
      <p v-else class="m-0 text-[length:var(--text-small)] text-secondary" data-test="exposure-ok">Nothing needs attention.</p>
      <!-- The payoff of the guide: the person came back through their proxy, and one click finishes the setup. -->
      <Callout v-if="exposure.connection?.can_trust_peer" tone="info" title="This page came through a proxy that says https" data-test="exposure-trust-offer">
        Trust it so the server counts this connection as encrypted.
        <template #actions><BaseButton variant="primary" icon="check" class-name="max-sm:!h-11" @click="emit('open-guide')">Review and trust</BaseButton></template>
      </Callout>

      <dl class="m-0 grid grid-cols-[max-content_minmax(0,1fr)] items-baseline gap-x-4 gap-y-2" data-test="exposure-facts">
        <dt><MicroLabel>Listening on</MicroLabel></dt>
        <dd class="m-0 break-words"><span class="font-mono">{{ exposure.listening.address }}</span> · {{ yesNo(exposure.listening.network, "other machines can connect", "this machine only") }}</dd>
        <dt><MicroLabel>Connection</MicroLabel></dt>
        <dd class="m-0 flex flex-wrap items-center gap-x-3 gap-y-1">
          <span>{{ yesNo(exposure.encrypted, "Encrypted (HTTPS)", "Not encrypted") }}</span>
          <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="open-https-guide" @click="emit('open-guide')">{{ exposure.encrypted ? "HTTPS guide" : "Set up HTTPS" }}</BaseButton>
        </dd>
        <dt><MicroLabel>Model proxy key</MicroLabel></dt>
        <dd class="m-0">{{ yesNo(exposure.inference_key_required, "Required for /v1", "Not required: /v1 is open") }}</dd>
        <dt><MicroLabel>Webhook secrets</MicroLabel></dt>
        <dd class="m-0">{{ exposure.webhooks.inbound ? `${exposure.webhooks.with_secret} of ${exposure.webhooks.inbound} connectors that receive messages` : "No connector receives messages" }}</dd>
        <template v-for="w in exposure.webhooks.connectors ?? []" :key="w.name">
          <dt><MicroLabel>Webhook · {{ w.name }}</MicroLabel></dt>
          <dd class="m-0 break-words" data-test="exposure-webhook"><span class="font-mono">{{ w.address }}</span> · {{ webhookLine(w) }}</dd>
        </template>
        <dt><MicroLabel>Agent sandbox</MicroLabel></dt>
        <dd class="m-0">{{ exposure.sandbox.enabled ? `On · files: ${exposure.sandbox.filesystem}` : "Off" }}</dd>
      </dl>
    </div>
  </Panel>
</template>
