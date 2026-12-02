<script setup lang="ts">
import { computed, toRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import BaseButton from '../../common/buttons/BaseButton.vue'
import { useDraftSetup } from '../../../composables/assistant/useDraftSetup'
import { handOffDraft } from '../../../composables/assistant/useDraftHandoff'
import { MAY_USE_LABEL } from '../../../constants/labels'
import { toAutomationNew, toAutomations } from '../../../router/routes'
import { describeSchedule, fromTrigger } from '../../../utils/automation/schedule'
import type { DraftCard } from '../../../types/setup'

// A checked draft of an automation the assistant proposes. Every field comes from the tool's own check (never the model's words) and is
// shown as text. Nothing exists until the owner presses Save, which does what the Automations page does; the model cannot press it.
const props = defineProps<{ card: DraftCard }>()
const emit = defineEmits<{ dismiss: []; saved: [] }>()

const router = useRouter()
const { state, message, save, runNow } = useDraftSetup(toRef(() => props.card))
const when = computed(() => describeSchedule(fromTrigger(props.card.trigger.type, props.card.trigger.value)))
// Saved here, or before a reload (the stored card says so): either way the automation exists and Save is not offered again.
const saved = computed(() => state.value === 'saved' || !!props.card.saved)
// The chat freezes a saved card, so a redraft of the same name cannot swap the text under an automation that already exists.
watch(saved, (now) => { if (now) emit('saved') })
const label = computed(() => (saved.value ? 'Saved' : 'Draft · not saved yet'))
// "Change it": the new-automation form opens with this draft filled in; nothing is saved until the owner creates it there.
const change = () => router.push(toAutomationNew({ workspace: props.card.workspace_id, draft: handOffDraft(props.card) }))
</script>

<template>
  <section class="draft-card" :class="{ 'is-saved': saved }" role="group" :aria-label="label" data-test="draft-card" :data-state="state">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="saved ? 'text-state-success' : 'text-state-running'">{{ label }}</p>

    <template v-if="saved">
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="draft-saved">{{ card.name }} is on</p>
      <p class="m-0 text-secondary">It runs: {{ when.toLowerCase() }}. You can change it or turn it off in Automations.</p>
      <p v-if="message" class="m-0 text-state-error" role="alert">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="draft-run" @click="runNow">Run it now</BaseButton>
        <BaseButton variant="secondary" size="sm" class-name="min-h-11" data-test="draft-open" @click="router.push(toAutomations())">Open in Automations</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="draft-name">{{ card.name }}</p>
      <p class="m-0 text-secondary">Nothing exists until you save it. The assistant cannot save it for you.</p>
      <dl class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
        <dt class="text-muted">Runs</dt>
        <dd class="m-0" data-test="draft-when">{{ when }}</dd>
        <dt class="text-muted">Does</dt>
        <dd class="m-0 break-words" data-test="draft-task">{{ card.task }}</dd>
        <dt class="text-muted">{{ MAY_USE_LABEL }}</dt>
        <dd class="m-0 break-words font-mono" data-test="draft-tools">{{ card.tools.join(', ') }}</dd>
        <dt class="text-muted">Where</dt>
        <dd class="m-0">{{ card.workspace_id }}</dd>
      </dl>
      <p v-for="note in card.notes ?? []" :key="note" class="m-0 text-[length:var(--text-small)] text-state-running" data-test="draft-note">{{ note }}</p>
      <p v-if="message" class="m-0 text-state-error" role="alert" data-test="draft-error">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="state === 'saving'" data-test="draft-save" @click="save">Save automation</BaseButton>
        <BaseButton variant="secondary" size="sm" class-name="min-h-11" :disabled="state === 'saving'" data-test="draft-change" @click="change">Change it</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="state === 'saving'" data-test="draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.draft-card { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.draft-card.is-saved { border-left-color: rgb(var(--state-success)); }
</style>
