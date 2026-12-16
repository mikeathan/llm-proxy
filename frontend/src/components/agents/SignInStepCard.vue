<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import SignInRows from "./SignInRows.vue"
import {
  SIGN_IN_BODY, SIGN_IN_BODY_OPTIONS, SIGN_IN_ERRORS, SIGN_IN_ERRORS_HINT, SIGN_IN_ERROR_EQUALS, SIGN_IN_ERROR_PATH, SIGN_IN_ERROR_SAYS, SIGN_IN_FIELDS,
  SIGN_IN_FROM_OPTIONS, SIGN_IN_HEADERS, SIGN_IN_MAX_PAIRS, SIGN_IN_MAX_RESULTS, SIGN_IN_METHOD, SIGN_IN_PAIR_NAME, SIGN_IN_PAIR_VALUE, SIGN_IN_PLAIN,
  SIGN_IN_RESULTS, SIGN_IN_RESULTS_HINT, SIGN_IN_RESULT_PATH, SIGN_IN_STEP_NAME, SIGN_IN_URL, signInMoveLabel, signInRemoveLabel,
} from "../../constants/signIn"
import type { SignInBody, SignInError, SignInPair, SignInResult, SignInStep } from "../../types/panels"
import type { SignInColumn } from "../../types/signIn"
import type { ChoiceOption } from "../../types/ui"

// One request of a sign-in, folded to a line (its number, name, method and host) with Up, Down and Remove beside it. Open, it is the request
// itself: method, address, how it sends its fields, its fields and headers, what it keeps from the answer, and the answers the owner gave words to.
const props = defineProps<{ step: SignInStep; index: number; count: number }>()
const emit = defineEmits<{ (e: "update:step", step: SignInStep): void; (e: "move", by: -1 | 1): void; (e: "remove"): void }>()

const open = ref(props.step.url === "")
const set = <K extends keyof SignInStep>(key: K, value: SignInStep[K]) => emit("update:step", { ...props.step, [key]: value })
const host = computed(() => {
  try {
    return new URL(props.step.url.replace(/\{value:[^{}]*\}/g, "x")).host
  } catch {
    return ""
  }
})
const summary = computed(() => [props.step.method, host.value].filter(Boolean).join(" · "))
const METHODS: ChoiceOption[] = [{ value: "POST", label: "POST" }, { value: "GET", label: "GET" }]
const BODY_OPTIONS: ChoiceOption[] = SIGN_IN_BODY_OPTIONS.map((o) => ({ ...o }))
const PAIR_COLUMNS: SignInColumn[] = [{ key: "name", label: SIGN_IN_PAIR_NAME, width: "minmax(0,1fr)" }, { key: "value", label: SIGN_IN_PAIR_VALUE, width: "minmax(0,2fr)" }]
const RESULT_COLUMNS: SignInColumn[] = [
  { key: "name", label: SIGN_IN_PAIR_NAME, placeholder: "access_token" },
  { key: "from", label: "From", kind: "select", options: SIGN_IN_FROM_OPTIONS.map((o) => ({ ...o })), width: "7rem" },
  { key: "path", label: SIGN_IN_RESULT_PATH, placeholder: "sessionInfo.sessionToken", width: "minmax(0,2fr)" },
  { key: "plain", label: SIGN_IN_PLAIN, kind: "check", width: "auto" },
]
const ERROR_COLUMNS: SignInColumn[] = [
  { key: "path", label: SIGN_IN_ERROR_PATH, placeholder: "errorCode" },
  { key: "equals", label: SIGN_IN_ERROR_EQUALS, placeholder: "206001", width: "7rem" },
  { key: "says", label: SIGN_IN_ERROR_SAYS, mono: false, width: "minmax(0,2fr)" },
]
const blankPair = (): SignInPair => ({ name: "", value: "" })
const blankResult = (): SignInResult => ({ name: "", from: "", path: "" })
const blankError = (): SignInError => ({ path: "", equals: "", says: "" })
const setMethod = (m: string) => emit("update:step", { ...props.step, method: m === "GET" ? "GET" : "POST", ...(m === "GET" ? { body: "", fields: [] } : {}) })
</script>

<template>
  <li class="list-none rounded-[var(--radius-md)] border border-hairline" :data-test="`sign-in-step-${index}`">
    <Disclosure v-model:open="open" quiet :title="`${index + 1}. ${step.name || 'step'}`" :summary="summary">
      <template #aside>
        <div class="flex gap-1 max-sm:hidden">
          <BaseButton variant="ghost" size="sm" icon="arrow-up" icon-only :label="signInMoveLabel(step.name, true)" :disabled="index === 0" class-name="max-sm:!h-11 max-sm:!w-11" data-test="sign-in-step-up" @click="emit('move', -1)" />
          <BaseButton variant="ghost" size="sm" icon="arrow-down" icon-only :label="signInMoveLabel(step.name, false)" :disabled="index === count - 1" class-name="max-sm:!h-11 max-sm:!w-11" data-test="sign-in-step-down" @click="emit('move', 1)" />
          <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="signInRemoveLabel(step.name)" :disabled="count === 1" class-name="max-sm:!h-11 max-sm:!w-11" data-test="sign-in-step-remove" @click="emit('remove')" />
        </div>
      </template>
      <div class="flex gap-1 sm:hidden" data-test="sign-in-step-moves">
          <BaseButton variant="ghost" size="sm" icon="arrow-up" icon-only :label="signInMoveLabel(step.name, true)" :disabled="index === 0" class-name="!h-11 !w-11" data-test="sign-in-step-up" @click="emit('move', -1)" />
          <BaseButton variant="ghost" size="sm" icon="arrow-down" icon-only :label="signInMoveLabel(step.name, false)" :disabled="index === count - 1" class-name="!h-11 !w-11" data-test="sign-in-step-down" @click="emit('move', 1)" />
          <BaseButton variant="ghost" size="sm" icon="trash" icon-only :label="signInRemoveLabel(step.name)" :disabled="count === 1" class-name="!h-11 !w-11" data-test="sign-in-step-remove" @click="emit('remove')" />
      </div>
      <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto]">
        <FormField :label="SIGN_IN_STEP_NAME">
          <template #default="{ id }">
            <input :id="id" :value="step.name" type="text" class="form-control font-mono" autocomplete="off" spellcheck="false" data-test="sign-in-step-name" @input="set('name', ($event.target as HTMLInputElement).value)" />
          </template>
        </FormField>
        <div class="flex flex-col gap-1">
          <span class="text-[length:var(--text-small)] font-medium text-secondary" aria-hidden="true">{{ SIGN_IN_METHOD }}</span>
          <SegmentedControl :model-value="step.method" :options="METHODS" :label="SIGN_IN_METHOD" variant="compact" @update:model-value="setMethod" />
        </div>
      </div>
      <FormField :label="SIGN_IN_URL">
        <template #default="{ id }">
          <input :id="id" :value="step.url" type="text" inputmode="url" class="form-control font-mono" placeholder="https://accounts.example.com/login" autocomplete="off" spellcheck="false" data-test="sign-in-step-url" @input="set('url', ($event.target as HTMLInputElement).value)" />
        </template>
      </FormField>
      <template v-if="step.method === 'POST'">
        <div class="flex flex-col gap-1 sm:max-w-xs">
          <span class="text-[length:var(--text-small)] font-medium text-secondary" aria-hidden="true">{{ SIGN_IN_BODY }}</span>
          <SelectInput :model-value="step.body ?? ''" :options="BODY_OPTIONS" :label="SIGN_IN_BODY" data-test="sign-in-step-body" @update:model-value="set('body', $event as SignInBody)" />
        </div>
        <SignInRows v-if="step.body" :title="SIGN_IN_FIELDS" :rows="step.fields ?? []" :columns="PAIR_COLUMNS" :blank="blankPair" :max="SIGN_IN_MAX_PAIRS" test-id="sign-in-fields" @update:rows="set('fields', $event)" />
      </template>
      <SignInRows :title="SIGN_IN_HEADERS" :rows="step.headers ?? []" :columns="PAIR_COLUMNS" :blank="blankPair" :max="SIGN_IN_MAX_PAIRS" test-id="sign-in-headers" @update:rows="set('headers', $event)" />
      <SignInRows :title="SIGN_IN_RESULTS" :hint="SIGN_IN_RESULTS_HINT" :rows="step.results" :columns="RESULT_COLUMNS" :blank="blankResult" :max="SIGN_IN_MAX_RESULTS" test-id="sign-in-results" @update:rows="set('results', $event)" />
      <SignInRows :title="SIGN_IN_ERRORS" :hint="SIGN_IN_ERRORS_HINT" :rows="step.errors ?? []" :columns="ERROR_COLUMNS" :blank="blankError" :max="SIGN_IN_MAX_RESULTS" test-id="sign-in-errors" @update:rows="set('errors', $event)" />
    </Disclosure>
  </li>
</template>
