<script setup lang="ts">
import { computed, onMounted, toRef } from 'vue'
import { RouterLink } from 'vue-router'
import BaseButton from '../../common/buttons/BaseButton.vue'
import { useScanRangeSetup } from '../../../composables/assistant/useScanRangeSetup'
import { toNetworkSettings } from '../../../router/routes'
import type { SetupCard } from '../../../types/setup'

// A tool was refused something only the owner can grant, and the chat offers the grant here: exactly what would change, one button
// that asks for the passphrase (the app's one confirm dialog), and "Not now". The model cannot press it, and what it shows comes from
// the server's preview, never from the model's words. After it is added the composer gets "Scan <block> again": the tool that was
// refused is off for the rest of that run, so the retry is a new message, not an automatic one.
const props = defineProps<{ card: SetupCard }>()
const emit = defineEmits<{ dismiss: []; retry: [text: string] }>()

const LABEL = 'Needs your OK'
const target = computed(() => props.card.target ?? '')
const { state, preview, message, busy, hosts, tooBigForOneScan, load, add } = useScanRangeSetup(toRef(() => target.value))

const retryText = computed(() => `Scan ${target.value} again`)
const hostsText = computed(() => `${hosts.value.toLocaleString()} ${hosts.value === 1 ? 'address' : 'addresses'}`)
onMounted(load)
</script>

<template>
  <section class="setup-card" role="group" :aria-label="LABEL" data-test="setup-card" :data-state="state">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)] text-state-running">{{ LABEL }}</p>

    <template v-if="state === 'loading'">
      <p class="m-0 text-muted" role="status">Checking what adding {{ target }} would change…</p>
    </template>

    <template v-else-if="state === 'scanning-off'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary">Scanning is off</p>
      <p class="m-0 text-secondary">No scan range has been set, so nothing can be scanned yet. You choose which networks the assistant may scan.</p>
      <div class="flex flex-wrap gap-2">
        <RouterLink :to="toNetworkSettings('scanning')" class="card-link" data-test="setup-settings">Open scan settings</RouterLink>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'error'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary">Scan {{ target }}</p>
      <p class="m-0 text-state-error" role="alert">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="secondary" size="sm" class-name="min-h-11" @click="load">Try again</BaseButton>
        <RouterLink :to="toNetworkSettings('scanning')" class="card-link">Open scan settings</RouterLink>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'refused'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary">Scan {{ target }}</p>
      <p class="m-0 text-secondary" data-test="setup-refused">This cannot be added as a scan range: {{ preview?.refused }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'added'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary" data-test="setup-added">{{ target }} is in your scan ranges</p>
      <p class="m-0 text-secondary">The scan that was refused did not run. Ask again to run it.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="setup-retry" @click="emit('retry', retryText)">{{ retryText }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary">Scan {{ target }}</p>
      <p class="m-0 text-secondary">That range is outside the ones you allowed. Only you can add it; the assistant cannot.</p>
      <dl class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
        <dt class="text-muted">Scan ranges</dt>
        <dd class="m-0 break-words">
          <span v-if="preview?.ranges.length" class="font-mono">{{ preview.ranges.join(', ') }}</span>
          <span v-else class="text-muted">none yet</span>
          <span class="font-mono text-state-success" data-test="setup-added-block"> + {{ target }}</span>
        </dd>
        <dt class="text-muted">Covers</dt>
        <dd class="m-0">{{ hostsText }}</dd>
        <dt class="text-muted">What it sends</dt>
        <dd class="m-0">Scans of those addresses, from this computer, each time you or an automation asks for one</dd>
      </dl>
      <p v-if="tooBigForOneScan" class="m-0 text-[length:var(--text-small)] text-state-running" data-test="setup-too-big">
        One scan covers at most 1,024 addresses, so a block this size has to be scanned in parts.
      </p>
      <p v-if="message" class="m-0 text-[length:var(--text-small)] text-muted" role="status" data-test="setup-message">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="busy" data-test="setup-add" @click="add">Add range · passphrase</BaseButton>
        <RouterLink :to="toNetworkSettings('scanning')" class="card-link" data-test="setup-settings">Open scan settings</RouterLink>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="busy" data-test="setup-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.setup-card { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.card-link { @apply inline-flex min-h-11 items-center rounded-[var(--radius-sm)] border border-control px-3 font-mono text-[length:var(--text-small)] font-medium text-primary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2; }
</style>
