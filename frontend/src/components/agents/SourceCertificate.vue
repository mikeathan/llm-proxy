<script setup lang="ts" generic="T extends CertificateTarget">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import {
  SOURCE_CERT_FIELDS, SOURCE_CERT_LABEL, SOURCE_CERT_NONE, SOURCE_CERT_ONLY, SOURCE_CERT_PASTE, SOURCE_CERT_PASTE_HINT, SOURCE_CERT_PASTE_LABEL, SOURCE_CERT_REMOVE, SOURCE_CERT_SELF,
  sourceCertExpiry,
} from "../../constants/panels"
import type { CertificateTarget } from "../../types/panels"

// The Connection's certificate (ADR-0111), only for an https address. Either the source trusts none (the system's certificates are used) or it trusts
// one: the form holds its text, and `cert_info` says who it names when the server or a "Trust this certificate" button gave it. A certificate pasted by
// hand is not described until it is saved, because only the server reads it for real.
const props = defineProps<{ modelValue: T; error?: string }>()
const emit = defineEmits<{ (e: "update:modelValue", form: T): void }>()

const https = computed(() => /^https:/i.test(props.modelValue.url.trim()))
const info = computed(() => (props.modelValue.cert_info && props.modelValue.cert_info.pem.trim() === props.modelValue.cert_pem.trim() ? props.modelValue.cert_info : null))
const pem = computed({
  get: () => props.modelValue.cert_pem,
  set: (v: string) => emit("update:modelValue", { ...props.modelValue, cert_pem: v, cert_info: undefined }),
})
const clear = () => emit("update:modelValue", { ...props.modelValue, cert_pem: "", cert_info: undefined })
</script>

<template>
  <div v-if="https" class="flex flex-col gap-1.5" data-test="source-certificate">
    <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_CERT_LABEL }}</span>
    <template v-if="info">
      <dl class="m-0 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
        <dt class="text-muted">{{ SOURCE_CERT_FIELDS.subject }}</dt>
        <dd class="m-0 break-words text-primary">{{ info.subject || info.names?.join(", ") }}</dd>
        <dt class="text-muted">{{ SOURCE_CERT_FIELDS.issuer }}</dt>
        <dd class="m-0 break-words text-primary">{{ info.self_signed ? SOURCE_CERT_SELF : info.issuer }}</dd>
        <dt class="text-muted">{{ SOURCE_CERT_FIELDS.expires }}</dt>
        <dd class="m-0" :class="info.expired ? 'text-state-error' : 'text-primary'">{{ sourceCertExpiry(info.expires, !!info.expired) }}</dd>
        <dt class="text-muted">{{ SOURCE_CERT_FIELDS.fingerprint }}</dt>
        <dd class="m-0 break-all font-mono text-[length:var(--text-micro)] text-primary" data-test="source-cert-fingerprint">{{ info.fingerprint }}</dd>
      </dl>
      <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_CERT_ONLY }}</p>
      <div><BaseButton variant="ghost" size="sm" data-test="source-cert-remove" @click="clear">{{ SOURCE_CERT_REMOVE }}</BaseButton></div>
    </template>
    <template v-else>
      <p v-if="!pem" class="m-0 text-[length:var(--text-small)] text-muted">{{ SOURCE_CERT_NONE }}</p>
      <details :open="!!pem" class="text-[length:var(--text-small)]">
        <summary class="cursor-pointer text-secondary">{{ SOURCE_CERT_PASTE }}</summary>
        <textarea
          v-model="pem" rows="5" class="form-control mt-2 font-mono text-[length:var(--text-micro)]" spellcheck="false" autocomplete="off" :aria-label="SOURCE_CERT_PASTE_LABEL"
          :aria-invalid="error ? 'true' : undefined" data-test="source-cert-text"
        ></textarea>
        <p class="m-0 mt-1 text-[length:var(--text-micro)]" :class="error ? 'text-state-error' : 'text-faint'" :role="error ? 'alert' : undefined">{{ error || SOURCE_CERT_PASTE_HINT }}</p>
      </details>
    </template>
  </div>
</template>
