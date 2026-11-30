<script setup lang="ts">
import { computed, onMounted, toRef } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import { useFolderSetup } from '../../../composables/assistant/useFolderSetup'
import type { GrantMode } from '../../../types/grants'
import type { SetupCard } from '../../../types/setup'

// A file tool was refused a place outside the workspace and the granted folders, and the chat offers the grant here: the exact folder
// (found on disk by the server, never the model's words), whether the assistant may read or change it, one button that asks for the
// passphrase (the app's one confirm dialog), and "Not now". The model cannot press it. After it is added the composer gets a line to
// send again: the call that was refused did not run, so the retry is a new message, not an automatic one.
const props = defineProps<{ card: SetupCard }>()
const emit = defineEmits<{ dismiss: []; retry: [text: string] }>()

const LABEL = 'Needs your OK'
const folder = computed(() => props.card.target ?? '')
const mode = computed<GrantMode>(() => (props.card.mode === 'write' ? 'write' : 'read'))
const { state, message, busy, load, add } = useFolderSetup(toRef(() => props.card.workspace_id), folder, mode)

const verb = computed(() => (mode.value === 'write' ? 'read and change files in' : 'read files in'))
const retryText = computed(() => `I allowed ${mode.value === 'write' ? 'changes in' : 'reading in'} ${folder.value}. Please try that again.`)
onMounted(load)
</script>

<template>
  <section class="setup-card" role="group" :aria-label="LABEL" data-test="setup-card" data-kind="folder" :data-state="state">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)] text-state-running">{{ LABEL }}</p>

    <template v-if="state === 'loading'">
      <p class="m-0 text-muted" role="status">Checking what allowing {{ folder }} would change…</p>
    </template>

    <template v-else-if="state === 'error'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words">{{ folder }}</p>
      <p class="m-0 text-state-error" role="alert">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="secondary" size="sm" class-name="min-h-11" @click="load">Try again</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'refused'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words">{{ folder }}</p>
      <p class="m-0 text-secondary" data-test="setup-refused">This folder can never be given to the assistant: {{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else-if="state === 'added'">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="setup-added">The assistant may {{ verb }} {{ folder }}</p>
      <p class="m-0 text-secondary">The step that was refused did not run. Ask again to run it.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="setup-retry" @click="emit('retry', retryText)">Try that again</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary">Let the assistant use a folder</p>
      <p class="m-0 text-secondary">That place is outside the workspace and your granted folders. Only you can allow it; the assistant cannot.</p>
      <dl class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
        <dt class="text-muted">Folder</dt>
        <dd class="m-0 break-all font-mono text-state-success" data-test="setup-folder">{{ folder }}</dd>
        <dt class="text-muted">It may</dt>
        <dd class="m-0" data-test="setup-mode">{{ verb }} this folder and everything inside it</dd>
        <dt class="text-muted">It never</dt>
        <dd class="m-0">reaches keys, passwords or this program's own data, even inside it</dd>
      </dl>
      <p v-if="message" class="m-0 text-[length:var(--text-small)] text-muted" role="status" data-test="setup-message">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="busy" data-test="setup-add" @click="add">Allow folder · passphrase</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="busy" data-test="setup-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.setup-card { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
</style>
