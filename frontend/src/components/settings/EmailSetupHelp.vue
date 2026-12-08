<script setup lang="ts">
import type { EmailProviderPreset } from '../../types/admin'
import { EMAIL_PROVIDER_PRESETS, EMAIL_UNSUPPORTED_PROVIDERS } from '../../constants/emailProviders'
import BaseButton from '../common/buttons/BaseButton.vue'

// How to get the values the email form asks for, one stacked block per provider (stacked, not a table, so it fits a
// phone). "Use these settings" only reports the preset; the parent decides what it fills.
defineEmits<{ (e: 'apply', preset: EmailProviderPreset): void }>()

const SECURITY_WORDS = { tls: 'TLS', starttls: 'STARTTLS' } as const
const UNSUPPORTED_LIST = EMAIL_UNSUPPORTED_PROVIDERS.join(' and ')
</script>

<template>
  <details class="col-span-full text-[length:var(--text-small)] text-muted">
    <summary class="cursor-pointer text-secondary focus-visible:outline-none focus-visible:ring-2">How to get your email settings</summary>
    <div class="mt-3 flex flex-col gap-4">
      <p class="m-0">
        These providers sign in with an app password: a separate password made for one app, which you can revoke without changing your main one.
        Create it first, then paste it into Password.
      </p>
      <div
        v-for="preset in EMAIL_PROVIDER_PRESETS"
        :key="preset.id"
        :data-testid="`email-provider-${preset.id}`"
        class="flex flex-col gap-2 border-t border-hairline pt-3"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <strong class="text-secondary">{{ preset.name }}</strong>
          <BaseButton size="sm" variant="secondary" :data-testid="`use-settings-${preset.id}`" @click="$emit('apply', preset)">Use these settings</BaseButton>
        </div>
        <code class="break-all font-mono">{{ preset.host }} · {{ SECURITY_WORDS[preset.security] }} · port {{ preset.port }}</code>
        <p class="m-0">
          {{ preset.passwordSteps }}
          <a v-if="preset.passwordUrl" :href="preset.passwordUrl" target="_blank" rel="noopener noreferrer" class="text-accent-brand underline">{{ preset.passwordUrlLabel }}</a>
        </p>
        <p class="m-0">{{ preset.note }}</p>
      </div>
      <p class="m-0 border-t border-hairline pt-3">
        <strong class="text-secondary">{{ UNSUPPORTED_LIST }}</strong>: not supported yet. They need a sign-in method this connector does not have.
      </p>
      <p class="m-0 border-t border-hairline pt-3">
        <strong class="text-secondary">Another provider or a sending service:</strong>
        use its SMTP server name, an encrypted port (465 for TLS, 587 for STARTTLS) and the app password or SMTP key it gives you.
      </p>
    </div>
  </details>
</template>
