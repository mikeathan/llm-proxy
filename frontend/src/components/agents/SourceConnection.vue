<script setup lang="ts">
import { computed } from "vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SourceCertificate from "./SourceCertificate.vue"
import {
  SOURCE_AUTH_LABEL, SOURCE_AUTH_LABELS, SOURCE_FIELD_ABOUT, SOURCE_FIELD_ABOUT_HINT, SOURCE_FIELD_HEADER, SOURCE_FIELD_PARAM, SOURCE_PARAM_HINT, SOURCE_FIELD_NAME, SOURCE_FIELD_NAME_HINT, SOURCE_FIELD_SECRET, SOURCE_FIELD_SECRET_BASIC, SOURCE_SECRET_BASIC_HINT,
  SOURCE_FIELD_URL, SOURCE_FIELD_URL_HINT,
} from "../../constants/panels"
import type { SourceAuthKind, SourceForm } from "../../types/panels"
import type { ChoiceOption } from "../../types/ui"

// The Connection section of a source: what it is called, where it is, and how it signs in. The key is typed here and sent once: the server seals
// it and never sends it back (the rules for keeping or asking again are the detail's, which tells this part what to say in `secretHint`).
const props = defineProps<{ modelValue: SourceForm; editing: boolean; secretHint: string; errors?: Partial<Record<"name" | "url" | "header" | "secret" | "cert", string>> }>()
const emit = defineEmits<{ (e: "update:modelValue", form: SourceForm): void }>()

const set = <K extends keyof SourceForm>(key: K, value: SourceForm[K]) => emit("update:modelValue", { ...props.modelValue, [key]: value })
const text = (key: "name" | "about" | "url" | "auth_header" | "secret") => computed({ get: () => props.modelValue[key], set: (v: string) => set(key, v) })
const name = text("name"), about = text("about"), url = text("url"), header = text("auth_header"), secret = text("secret")
const AUTH_OPTIONS: ChoiceOption[] = (["none", "bearer", "basic", "header", "query"] as const).map((value) => ({ value, label: SOURCE_AUTH_LABELS[value] }))
const needsSecret = computed(() => props.modelValue.auth_kind !== "none")
const named = computed(() => props.modelValue.auth_kind === "header" || props.modelValue.auth_kind === "query")
const secretNote = computed(() => (props.modelValue.auth_kind === "basic" ? `${props.secretHint} ${SOURCE_SECRET_BASIC_HINT}` : props.modelValue.auth_kind === "query" ? `${props.secretHint} ${SOURCE_PARAM_HINT}` : props.secretHint))
const secretLabel = computed(() => (props.modelValue.auth_kind === "basic" ? SOURCE_FIELD_SECRET_BASIC : SOURCE_FIELD_SECRET))
</script>

<template>
  <div class="flex flex-col gap-3" data-test="source-connection">
    <div class="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
      <FormField :label="SOURCE_FIELD_NAME" :hint="SOURCE_FIELD_NAME_HINT" :error="errors?.name">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="name" type="text" class="form-control font-mono" placeholder="pihole" autocomplete="off" spellcheck="false" :disabled="editing" :aria-describedby="describedBy" :aria-invalid="errors?.name ? 'true' : undefined" data-test="source-name" />
        </template>
      </FormField>
      <FormField :label="SOURCE_FIELD_URL" :hint="SOURCE_FIELD_URL_HINT" :error="errors?.url">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="url" type="url" class="form-control font-mono" placeholder="http://192.168.50.10:8096" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" :aria-invalid="errors?.url ? 'true' : undefined" data-test="source-url" />
        </template>
      </FormField>
    </div>
    <FormField :label="SOURCE_FIELD_ABOUT" :hint="SOURCE_FIELD_ABOUT_HINT">
      <template #default="{ id, describedBy }">
        <input :id="id" v-model="about" type="text" class="form-control" maxlength="200" placeholder="The home media server" autocomplete="off" :aria-describedby="describedBy" data-test="source-about" />
      </template>
    </FormField>
    <div class="flex flex-col gap-1.5">
      <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_AUTH_LABEL }}</span>
      <SegmentedControl :model-value="modelValue.auth_kind" :options="AUTH_OPTIONS" :label="SOURCE_AUTH_LABEL" variant="compact" @update:model-value="set('auth_kind', $event as SourceAuthKind)" />
    </div>
    <div v-if="needsSecret" class="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
      <FormField v-if="named" :label="modelValue.auth_kind === 'query' ? SOURCE_FIELD_PARAM : SOURCE_FIELD_HEADER" :error="errors?.header">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="header" type="text" class="form-control font-mono" :placeholder="modelValue.auth_kind === 'query' ? 'X-Plex-Token' : 'X-API-Key'" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" :aria-invalid="errors?.header ? 'true' : undefined" data-test="source-header" />
        </template>
      </FormField>
      <FormField :label="secretLabel" :hint="secretNote" :error="errors?.secret" :class="named ? '' : 'md:col-span-2'">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="secret" type="password" class="form-control font-mono" autocomplete="new-password" spellcheck="false" :placeholder="modelValue.auth_kind === 'basic' ? 'user:password' : undefined" :aria-describedby="describedBy" :aria-invalid="errors?.secret ? 'true' : undefined" data-test="source-secret" />
        </template>
      </FormField>
    </div>
    <SourceCertificate :model-value="modelValue" :error="errors?.cert" @update:model-value="emit('update:modelValue', $event)" />
  </div>
</template>
