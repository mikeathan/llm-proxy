<script setup lang="ts">
import { computed, reactive, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import ChipInput from "../common/forms/ChipInput.vue"
import Disclosure from "../common/layout/Disclosure.vue"
import FormField from "../common/forms/FormField.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import SelectInput from "../common/forms/SelectInput.vue"
import SignInRows from "./SignInRows.vue"
import SignInStepCard from "./SignInStepCard.vue"
import { blankStep, moveStep, secretHosts, secretInputKind } from "../../domain/signInSteps"
import {
  SIGN_IN_ACCOUNT, SIGN_IN_ACCOUNT_HINT, SIGN_IN_ADD_STEP, SIGN_IN_HOW, SIGN_IN_HOW_HINT, SIGN_IN_LIMITED, SIGN_IN_LIMITED_HINT, SIGN_IN_MAX_PAIRS, SIGN_IN_MAX_STEPS,
  SIGN_IN_PAIR_NAME, SIGN_IN_PAIR_VALUE, SIGN_IN_SECRETS, SIGN_IN_SECRETS_HINT, SIGN_IN_SEND, SIGN_IN_SEND_HINT, SIGN_IN_STEPS_FULL, SIGN_IN_VALUES, SIGN_IN_VALUES_HINT,
  SIGN_IN_HIDE, SIGN_IN_SHOW, signInHowSummary, signInSecretLabel, signInSentTo, signInShowLabel,
} from "../../constants/signIn"
import type { SignInPair, SignInStep, SignInValue, SourceSignIn } from "../../types/panels"
import type { SignInColumn } from "../../types/signIn"

// A source's sign-in steps (ADR-0149), as two parts. Your account comes first: a box for each secret (an email shows as one; anything else is
// masked, with Show), the hosts each one is sent to, and the plain values that have choices (a region). How it signs in is folded below: the
// steps as cards, the headers every read sends, and the names behind the boxes. A preset fills it all; the owner types only the account.
const props = defineProps<{ signIn: SourceSignIn; secrets: Record<string, string>; hint: string; error?: string; stepsError?: string }>()
const emit = defineEmits<{ (e: "update:signIn", signIn: SourceSignIn): void; (e: "update:secrets", secrets: Record<string, string>): void }>()

const how = ref(props.signIn.steps.length === 0 || props.signIn.steps.some((s) => s.url === ""))
const shown = reactive<Record<string, boolean>>({})
const set = <K extends keyof SourceSignIn>(key: K, value: SourceSignIn[K]) => emit("update:signIn", { ...props.signIn, [key]: value })
const hosts = computed(() => secretHosts(props.signIn))
const allHosts = computed(() => [...new Set(Object.values(hosts.value).flat())].sort())
const chosen = computed(() => (props.signIn.values ?? []).filter((v) => (v.choices?.length ?? 0) > 0))
const setSecret = (name: string, value: string) => emit("update:secrets", { ...props.secrets, [name]: value })
const setValue = (name: string, value: string) => set("values", (props.signIn.values ?? []).map((v) => (v.name === name ? { ...v, value } : v)))
const setStep = (i: number, step: SignInStep) => set("steps", props.signIn.steps.map((s, j) => (j === i ? step : s)))
const full = computed(() => props.signIn.steps.length >= SIGN_IN_MAX_STEPS)
const limited = computed({
  get: () => (props.signIn.limited ?? []).map(String),
  set: (codes: string[]) => set("limited", codes.map(Number)),
})
const isStatus = (text: string) => /^[1-5][0-9]{2}$/.test(text)
const PAIR_COLUMNS: SignInColumn[] = [{ key: "name", label: SIGN_IN_PAIR_NAME, width: "minmax(0,1fr)" }, { key: "value", label: SIGN_IN_PAIR_VALUE, width: "minmax(0,2fr)" }]
const blankPair = (): SignInPair => ({ name: "", value: "" })
const blankValue = (): SignInValue => ({ name: "", value: "" })
const choiceOptions = (v: SignInValue) => (v.choices ?? []).map((c) => ({ value: c, label: c }))
</script>

<template>
  <div class="flex flex-col gap-3" data-test="source-sign-in">
    <fieldset class="m-0 flex min-w-0 flex-col gap-3 rounded-[var(--radius-md)] border border-hairline p-3" data-test="sign-in-account">
      <legend class="px-1 text-[length:var(--text-small)] font-medium text-secondary">{{ SIGN_IN_ACCOUNT }}</legend>
      <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SIGN_IN_ACCOUNT_HINT }} {{ hint }}</p>
      <div class="grid gap-3 md:grid-cols-2">
        <FormField v-for="name in signIn.secrets" :key="name" :label="signInSecretLabel(name)" :hint="signInSentTo(hosts[name] ?? [])" :error="error && !secrets[name] ? error : undefined">
          <template #default="{ id, describedBy }">
            <div class="flex min-w-0 gap-2">
              <input
                :id="id"
                :value="secrets[name] ?? ''"
                :type="secretInputKind(name) === 'email' || shown[name] ? 'text' : 'password'"
                :inputmode="secretInputKind(name) === 'email' ? 'email' : undefined"
                class="form-control min-w-0 flex-1 !h-11 sm:!h-9"
                :autocomplete="secretInputKind(name) === 'email' ? 'off' : 'new-password'"
                spellcheck="false"
                :aria-describedby="describedBy"
                :aria-invalid="error && !secrets[name] ? 'true' : undefined"
                :data-test="`sign-in-secret-${name}`"
                @input="setSecret(name, ($event.target as HTMLInputElement).value)"
              />
              <BaseButton v-if="secretInputKind(name) === 'password'" variant="ghost" size="sm" :label="signInShowLabel(name, !!shown[name])" :aria-pressed="!!shown[name]" class-name="flex-none max-sm:!h-11" :data-test="`sign-in-show-${name}`" @click="shown[name] = !shown[name]">{{ shown[name] ? SIGN_IN_HIDE : SIGN_IN_SHOW }}</BaseButton>
            </div>
          </template>
        </FormField>
      </div>
      <div v-for="v in chosen" :key="v.name" class="flex flex-col gap-1">
        <span class="text-[length:var(--text-small)] font-medium text-secondary" aria-hidden="true">{{ signInSecretLabel(v.name) }}</span>
        <SegmentedControl v-if="v.choices!.length <= 4" :model-value="v.value" :options="choiceOptions(v)" :label="v.name" variant="compact" @update:model-value="setValue(v.name, $event)" />
        <SelectInput v-else :model-value="v.value" :options="choiceOptions(v)" :label="v.name" class="sm:max-w-xs" @update:model-value="setValue(v.name, $event)" />
      </div>
    </fieldset>

    <Disclosure v-model:open="how" quiet :title="SIGN_IN_HOW" :summary="signInHowSummary(signIn.steps.length, allHosts)">
      <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ SIGN_IN_HOW_HINT }}</p>
      <p v-if="stepsError" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="sign-in-steps-error">{{ stepsError }}</p>
      <ol class="m-0 flex flex-col gap-2 p-0" data-test="sign-in-steps">
        <SignInStepCard
          v-for="(step, i) in signIn.steps"
          :key="i"
          :step="step"
          :index="i"
          :count="signIn.steps.length"
          @update:step="setStep(i, $event)"
          @move="set('steps', moveStep(signIn.steps, i, $event))"
          @remove="set('steps', signIn.steps.filter((_, j) => j !== i))"
        />
      </ol>
      <div class="flex flex-wrap items-center gap-2">
        <BaseButton variant="secondary" size="sm" icon="plus" :disabled="full" class-name="max-sm:!h-11" data-test="sign-in-add-step" @click="set('steps', [...signIn.steps, blankStep(signIn.steps)])">{{ SIGN_IN_ADD_STEP }}</BaseButton>
        <span v-if="full" class="text-[length:var(--text-micro)] text-muted" data-test="sign-in-steps-full">{{ SIGN_IN_STEPS_FULL }}</span>
      </div>
      <SignInRows :title="SIGN_IN_SEND" :hint="SIGN_IN_SEND_HINT" :rows="signIn.send" :columns="PAIR_COLUMNS" :blank="blankPair" :max="4" test-id="sign-in-send" @update:rows="set('send', $event)" />
      <div class="grid gap-3 md:grid-cols-2">
        <FormField :label="SIGN_IN_SECRETS" :hint="SIGN_IN_SECRETS_HINT">
          <template #default="{ id, describedBy }">
            <ChipInput :id="id" :described-by="describedBy" :model-value="signIn.secrets" :label="SIGN_IN_SECRETS" lower placeholder="password" :accept="(t) => /^[a-z][a-z0-9_]{0,31}$/.test(t)" @update:model-value="set('secrets', $event)" />
          </template>
        </FormField>
        <FormField :label="SIGN_IN_LIMITED" :hint="SIGN_IN_LIMITED_HINT">
          <template #default="{ id, describedBy }">
            <ChipInput :id="id" :described-by="describedBy" :model-value="limited" :label="SIGN_IN_LIMITED" placeholder="229" :accept="isStatus" @update:model-value="limited = $event" />
          </template>
        </FormField>
      </div>
      <SignInRows :title="SIGN_IN_VALUES" :hint="SIGN_IN_VALUES_HINT" :rows="signIn.values ?? []" :columns="PAIR_COLUMNS" :blank="blankValue" :max="SIGN_IN_MAX_PAIRS" test-id="sign-in-values" @update:rows="set('values', $event)" />
    </Disclosure>
  </div>
</template>
