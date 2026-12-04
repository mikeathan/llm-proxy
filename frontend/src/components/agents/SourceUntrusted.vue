<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import {
  SOURCE_CERT_FIELDS, SOURCE_CERT_SELF, SOURCE_UNTRUSTED_CHANGED_TITLE, SOURCE_UNTRUSTED_CHANGED_WHY, SOURCE_UNTRUSTED_TITLE, SOURCE_UNTRUSTED_TRUST, SOURCE_UNTRUSTED_WHY,
  sourceCertExpiry,
} from "../../constants/panels"
import type { SourceCertificate, SourceUntrusted } from "../../types/panels"

// A read failed on the service's certificate (ADR-0111). The server hands on the certificate the service presented, so the owner can look at it
// and trust it with one press: the page then tries the read again. Nothing is trusted until this button is pressed, and the sign-in value was
// never sent (the handshake failed before any request). The text is the certificate's own, shown as text.
defineProps<{ untrusted: SourceUntrusted }>()
const emit = defineEmits<{ trust: [certificate: SourceCertificate] }>()
</script>

<template>
  <div class="flex flex-col gap-2 border-l-2 border-state-running px-3 py-2" data-test="source-untrusted">
    <p class="m-0 text-[length:var(--text-small)] font-semibold text-primary">{{ untrusted.changed ? SOURCE_UNTRUSTED_CHANGED_TITLE : SOURCE_UNTRUSTED_TITLE }}</p>
    <p class="m-0 text-[length:var(--text-small)] text-secondary">{{ untrusted.changed ? SOURCE_UNTRUSTED_CHANGED_WHY : SOURCE_UNTRUSTED_WHY }}</p>
    <dl class="m-0 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
      <dt class="text-muted">{{ SOURCE_CERT_FIELDS.subject }}</dt>
      <dd class="m-0 break-words text-primary">{{ untrusted.certificate.subject || untrusted.certificate.names?.join(", ") }}</dd>
      <dt class="text-muted">{{ SOURCE_CERT_FIELDS.issuer }}</dt>
      <dd class="m-0 break-words text-primary">{{ untrusted.certificate.self_signed ? SOURCE_CERT_SELF : untrusted.certificate.issuer }}</dd>
      <dt class="text-muted">{{ SOURCE_CERT_FIELDS.expires }}</dt>
      <dd class="m-0 text-primary" :class="untrusted.certificate.expired ? 'text-state-error' : ''">{{ sourceCertExpiry(untrusted.certificate.expires, !!untrusted.certificate.expired) }}</dd>
      <dt class="text-muted">{{ SOURCE_CERT_FIELDS.fingerprint }}</dt>
      <dd class="m-0 break-all font-mono text-[length:var(--text-micro)] text-primary" data-test="source-untrusted-fingerprint">{{ untrusted.certificate.fingerprint }}</dd>
    </dl>
    <div><BaseButton variant="secondary" size="sm" class-name="min-h-11" data-test="source-untrusted-trust" @click="emit('trust', untrusted.certificate)">{{ SOURCE_UNTRUSTED_TRUST }}</BaseButton></div>
  </div>
</template>
