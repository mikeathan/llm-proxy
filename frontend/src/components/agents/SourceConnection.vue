<script setup lang="ts">
import { computed } from "vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import ToggleField from "../common/forms/ToggleField.vue"
import SourceCertificate from "./SourceCertificate.vue"
import SourceSignIn from "./SourceSignIn.vue"
import {
  SOURCE_AUTH_LABEL, SOURCE_AUTH_LABELS, SOURCE_FIELD_ABOUT, SOURCE_FIELD_ABOUT_HINT, SOURCE_FIELD_HEADER, SOURCE_FIELD_PARAM, SOURCE_PARAM_HINT, SOURCE_FIELD_NAME, SOURCE_FIELD_NAME_HINT, SOURCE_FIELD_SECRET, SOURCE_FIELD_SECRET_BASIC, SOURCE_SECRET_BASIC_HINT,
  SOURCE_FIELD_URL, SOURCE_FIELD_URL_HINT, SOURCE_FIELD_TOKEN_PATH, SOURCE_FIELD_TOKEN_SCHEME, SOURCE_TOKEN_HINT,
  SOURCE_CATEGORIES, SOURCE_CATEGORY_HINT, SOURCE_CATEGORY_LABEL, SOURCE_USE, SOURCE_EVERY_LABEL, SOURCE_EVERY_HINT, SOURCE_EVERY_OPTIONS, SOURCE_CHAT_LABEL, SOURCE_CHAT_HINT, SOURCE_CHAT_DETAILS,
} from "../../constants/panels"
import { blankStep } from "../../domain/signInSteps"
import type { SourceAuthKind, SourceCategory, SourceForm } from "../../types/panels"
import type { ChoiceOption } from "../../types/ui"

// The Connection section of a source: what it is called, where it is, and how it signs in. The key is typed here and sent once: the server seals
// it and never sends it back (the rules for keeping or asking again are the detail's, which tells this part what to say in `secretHint`).
const props = defineProps<{ modelValue: SourceForm; editing: boolean; secretHint: string; errors?: Partial<Record<"name" | "url" | "header" | "token" | "secret" | "cert" | "steps", string>> }>()
const emit = defineEmits<{ (e: "update:modelValue", form: SourceForm): void }>()

const set = <K extends keyof SourceForm>(key: K, value: SourceForm[K]) => emit("update:modelValue", { ...props.modelValue, [key]: value })
const text = (key: "name" | "about" | "url" | "auth_header" | "token_path" | "token_scheme" | "secret") => computed({ get: () => props.modelValue[key], set: (v: string) => set(key, v) })
const name = text("name"), about = text("about"), url = text("url"), header = text("auth_header"), secret = text("secret")
const tokenPath = text("token_path"), tokenScheme = text("token_scheme")
const AUTH_OPTIONS: ChoiceOption[] = (["none", "bearer", "basic", "header", "query", "exchange", "steps"] as const).map((value) => ({ value, label: SOURCE_AUTH_LABELS[value] }))
// Choosing sign-in steps by hand starts from one empty step: a cloud service's preset fills them all instead.
const setAuth = (kind: SourceAuthKind) => emit("update:modelValue", {
  ...props.modelValue, auth_kind: kind,
  ...(kind === "steps" && !props.modelValue.sign_in ? { sign_in: { secrets: ["email", "password"], values: [], steps: [blankStep([])], send: [{ name: "Authorization", value: "Bearer {step:access_token}" }] } } : {}),
})
// A floor saved some other way than the list offers (by an edit of the settings) is kept and shown as it is.
const EVERY_OPTIONS = computed<ChoiceOption[]>(() => {
  const base = SOURCE_EVERY_OPTIONS.map((o) => ({ value: String(o.value), label: o.label }))
  return base.some((o) => o.value === String(props.modelValue.every)) ? base : [...base, { value: String(props.modelValue.every), label: `Every ${props.modelValue.every} seconds` }]
})
// Unset shows as Other, the heading it is listed under; it is sent only once chosen.
const CATEGORY_OPTIONS: ChoiceOption[] = SOURCE_CATEGORIES.map((c) => ({ value: c.id, label: c.label }))
const category = computed(() => props.modelValue.category || "other")
const needsSecret = computed(() => props.modelValue.auth_kind !== "none" && props.modelValue.auth_kind !== "steps")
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
    <div class="grid gap-3 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
      <FormField :label="SOURCE_FIELD_ABOUT" :hint="SOURCE_FIELD_ABOUT_HINT">
        <template #default="{ id, describedBy }">
          <input :id="id" v-model="about" type="text" class="form-control" maxlength="200" placeholder="The home media server" autocomplete="off" :aria-describedby="describedBy" data-test="source-about" />
        </template>
      </FormField>
      <div class="flex min-w-0 flex-col gap-1">
        <span class="text-[length:var(--text-small)] font-medium text-secondary" aria-hidden="true">{{ SOURCE_CATEGORY_LABEL }}</span>
        <SelectInput :model-value="category" :options="CATEGORY_OPTIONS" :label="SOURCE_CATEGORY_LABEL" class="w-full sm:!h-9" data-test="source-category" @update:model-value="set('category', $event as SourceCategory)" />
        <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_CATEGORY_HINT }}</p>
      </div>
    </div>
    <div class="flex flex-col gap-1.5">
      <span class="text-[length:var(--text-small)] font-medium text-secondary" aria-hidden="true">{{ SOURCE_AUTH_LABEL }}</span>
      <!-- Seven ways to sign in do not fit a phone's width as a row: a phone gets a menu. -->
      <SelectInput :model-value="modelValue.auth_kind" :options="AUTH_OPTIONS" :label="SOURCE_AUTH_LABEL" class="!h-11 w-full sm:!hidden" data-test="source-auth-select" @update:model-value="setAuth($event as SourceAuthKind)" />
      <SegmentedControl :model-value="modelValue.auth_kind" :options="AUTH_OPTIONS" :label="SOURCE_AUTH_LABEL" variant="compact" class="max-sm:!hidden" @update:model-value="setAuth($event as SourceAuthKind)" />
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
    <SourceSignIn v-if="modelValue.auth_kind === 'steps' && modelValue.sign_in" :class="modelValue.preset ? '-order-1' : ''" :sign-in="modelValue.sign_in" :secrets="modelValue.secrets" :hint="secretHint" :error="errors?.secret" :steps-error="errors?.steps" @update:sign-in="set('sign_in', $event)" @update:secrets="set('secrets', $event)" />
    <div v-if="modelValue.auth_kind === 'exchange'" class="flex flex-col gap-1" data-test="source-exchange">
      <div class="grid gap-3 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <FormField :label="SOURCE_FIELD_TOKEN_PATH" :error="errors?.token">
          <template #default="{ id, describedBy }">
            <input :id="id" v-model="tokenPath" type="text" class="form-control font-mono" placeholder="/oauth/token" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" :aria-invalid="errors?.token ? 'true' : undefined" data-test="source-token-path" />
          </template>
        </FormField>
        <FormField :label="SOURCE_FIELD_TOKEN_SCHEME">
          <template #default="{ id, describedBy }">
            <input :id="id" v-model="tokenScheme" type="text" class="form-control font-mono" placeholder="ApiKey" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" data-test="source-token-scheme" />
          </template>
        </FormField>
      </div>
      <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_TOKEN_HINT }}</p>
    </div>
    <SourceCertificate :model-value="modelValue" :error="errors?.cert" @update:model-value="emit('update:modelValue', $event)" />
    <fieldset class="m-0 flex flex-col gap-2 border-0 border-t border-hairline p-0 pt-3" data-test="source-use">
      <legend class="mb-1 p-0 text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_USE }}</legend>
      <div class="flex flex-col gap-1 sm:max-w-xs">
        <span class="text-[length:var(--text-small)] text-secondary" aria-hidden="true">{{ SOURCE_EVERY_LABEL }}</span>
        <SelectInput :model-value="String(modelValue.every)" :options="EVERY_OPTIONS" :label="SOURCE_EVERY_LABEL" data-test="source-every" @update:model-value="set('every', Number($event))" />
        <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_EVERY_HINT }}</p>
      </div>
      <ToggleField :model-value="!modelValue.panels_only" :label="SOURCE_CHAT_LABEL" :hint="SOURCE_CHAT_HINT" :details="SOURCE_CHAT_DETAILS" data-test="source-chat" @update:model-value="set('panels_only', !$event)" />
    </fieldset>
  </div>
</template>
