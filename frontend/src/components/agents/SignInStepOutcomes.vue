<script setup lang="ts">
import StatusTag from "../common/display/StatusTag.vue"
import { SIGN_IN_STEP_FAILED, SIGN_IN_STEP_OK, SIGN_IN_TEST_TITLE, signInFound } from "../../constants/signIn"
import type { SignInStepOutcome } from "../../types/panels"

// How each sign-in step went on a test: worked or failed, what it kept (by name only), the values of its plain results, and the failure in the
// server's fixed words or the owner's own. A secret result is named, never shown: the server sends no value for it.
defineProps<{ steps: readonly SignInStepOutcome[] }>()
</script>

<template>
  <section class="flex flex-col gap-1.5" data-test="sign-in-outcomes" :aria-label="SIGN_IN_TEST_TITLE">
    <h5 class="m-0 text-[length:var(--text-micro)] font-semibold uppercase tracking-wide text-faint">{{ SIGN_IN_TEST_TITLE }}</h5>
    <ol class="m-0 flex list-none flex-col gap-1.5 p-0">
      <li v-for="(s, i) in steps" :key="i" class="flex min-w-0 flex-col gap-1 rounded-[var(--radius-md)] bg-canvas px-3 py-2" :data-test="`sign-in-outcome-${i}`" :data-ok="s.ok">
        <p class="m-0 flex flex-wrap items-center gap-2 text-[length:var(--text-small)]">
          <StatusTag :state="s.ok ? 'success' : 'error'" :label="s.ok ? SIGN_IN_STEP_OK : SIGN_IN_STEP_FAILED" />
          <span class="font-mono text-primary">{{ i + 1 }}. {{ s.name }}</span>
          <span v-if="s.ok && s.found?.length" class="text-muted">{{ signInFound(s.found) }}</span>
        </p>
        <p v-if="s.error" class="m-0 break-words text-[length:var(--text-small)] text-state-error">{{ s.error }}</p>
        <dl v-if="s.plain && Object.keys(s.plain).length" class="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[length:var(--text-small)]">
          <div v-for="(value, name) in s.plain" :key="name" class="flex min-w-0 gap-2">
            <dt class="text-muted">{{ name }}</dt>
            <dd class="m-0 break-all font-mono text-primary">{{ value }}</dd>
          </div>
        </dl>
      </li>
    </ol>
  </section>
</template>
