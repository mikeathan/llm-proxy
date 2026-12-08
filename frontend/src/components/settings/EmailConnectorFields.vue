<script setup lang="ts">
import { computed } from "vue"
import type { ConnectorForm, EmailProviderPreset } from "../../types/admin"
import EmailSetupHelp from "./EmailSetupHelp.vue"
import FormField from "../common/forms/FormField.vue"

// The email-specific fields of the connector form. The password is the form's `token` (a stored secret, write-only).
// The only connection modes are encrypted ones: there is no plain option, and no way to skip checking the server's
// certificate.
const props = defineProps<{
  form: ConnectorForm
  isEditing: boolean
  passwordPlaceholder: string
  passwordStatus: string
}>()
const emit = defineEmits<{ (e: "update:form", form: ConnectorForm): void }>()

const SECURITY_OPTIONS = [
  { value: "tls", label: "Encrypted from the start (TLS)", port: "465" },
  { value: "starttls", label: "Upgrades to encrypted (STARTTLS)", port: "587" },
] as const

const defaultPort = computed(() => SECURITY_OPTIONS.find((o) => o.value === props.form.security)?.port ?? "465")

// A provider preset fills the connection only; the account, password and recipient stay as typed.
function applyPreset(preset: EmailProviderPreset) {
  emit("update:form", { ...props.form, host: preset.host, security: preset.security, port: preset.port })
}

function set(key: keyof ConnectorForm, event: Event) {
  emit("update:form", { ...props.form, [key]: (event.target as HTMLInputElement).value })
}
</script>

<template>
  <EmailSetupHelp @apply="applyPreset" />
  <FormField label="SMTP server" hint="The mail server's host name, e.g. smtp.example.com. No port and no https://.">
    <template #default="{ id, describedBy }">
      <input :id="id" :value="form.host" :aria-describedby="describedBy" type="text" class="form-control font-mono" autocomplete="off" @input="set('host', $event)" />
    </template>
  </FormField>
  <FormField label="Connection security" hint="Mail is only ever sent over an encrypted connection, and the server's certificate must be valid. There is no unencrypted option.">
    <template #default="{ id, describedBy }">
      <select :id="id" :value="form.security" :aria-describedby="describedBy" class="form-control" @change="set('security', $event)">
        <option v-for="option in SECURITY_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
      </select>
    </template>
  </FormField>
  <FormField label="Port" :hint="`Leave empty to use ${defaultPort} (TLS is usually 465, STARTTLS 587).`">
    <template #default="{ id, describedBy }">
      <input :id="id" :value="form.port" :placeholder="defaultPort" :aria-describedby="describedBy" type="text" inputmode="numeric" class="form-control font-mono" autocomplete="off" @input="set('port', $event)" />
    </template>
  </FormField>
  <FormField label="Username" hint="The account that signs in to the mail server, usually its email address.">
    <template #default="{ id, describedBy }">
      <input :id="id" :value="form.username" :aria-describedby="describedBy" type="text" class="form-control font-mono" autocomplete="off" @input="set('username', $event)" />
    </template>
  </FormField>
  <FormField
    label="Password"
    :hint="isEditing ? 'Paste a new password to replace it. Leave empty to keep the stored one.' : 'Use an app password or a send-only key made for this alone, not your main password. It is stored encrypted and never shown again.'"
  >
    <template #tag><span class="font-mono text-[length:var(--text-micro)] text-faint">{{ passwordStatus }}</span></template>
    <template #default="{ id, describedBy }">
      <input :id="id" :value="form.token" :placeholder="passwordPlaceholder" :aria-describedby="describedBy" type="password" class="form-control font-mono" autocomplete="new-password" data-1p-ignore data-lpignore="true" @input="set('token', $event)" />
    </template>
  </FormField>
  <FormField label="Send from" hint="The sender address, which the mail server must allow this account to use.">
    <template #default="{ id, describedBy }">
      <input :id="id" :value="form.from" :aria-describedby="describedBy" type="email" class="form-control font-mono" autocomplete="off" @input="set('from', $event)" />
    </template>
  </FormField>
  <FormField label="Send to" hint="Your own address. Messages only ever go here: nothing the assistant writes can change it, and changing it asks for your passphrase.">
    <template #default="{ id, describedBy }">
      <input :id="id" :value="form.to" :aria-describedby="describedBy" type="email" class="form-control font-mono" autocomplete="off" @input="set('to', $event)" />
    </template>
  </FormField>
</template>
