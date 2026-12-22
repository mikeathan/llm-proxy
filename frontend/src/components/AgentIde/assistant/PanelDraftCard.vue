<script setup lang="ts">
import { computed, toRef, watch } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import PanelPieces from "../../panels/PanelPieces.vue"
import { usePanelDraftActions } from "../../../composables/panels/usePanelDraftActions"
import { argsText } from "../../../domain/panels"
import { HOME_BOARD_ID } from "../../../constants/dashboard"
import { PANEL_DRAFT_ACTIONS, panelDraftAsks } from "../../../constants/panels"
import { toDashboard } from "../../../router/routes"
import type { PanelDraftCard } from "../../../types/panels"

// A dashboard panel the assistant proposes. Everything on it is the tool's checked panel (never the model's words), shown as text. Nothing
// is saved until the owner presses Add, with the passphrase; Preview reads the tools once and saves nothing. The model cannot press either.
const props = defineProps<{ card: PanelDraftCard }>()
const emit = defineEmits<{ dismiss: []; added: [] }>()

const router = useRouter()
const replacing = computed(() => !!props.card.replaces)
const { state, preview, message, showPreview, add } = usePanelDraftActions(toRef(() => props.card.panel), replacing)
const added = computed(() => state.value === "added" || !!props.card.added)
watch(added, (now) => { if (now) emit("added") })
const label = computed(() => (added.value ? (replacing.value ? "Replaced" : "Added") : replacing.value ? "Changed panel · not saved yet" : "Panel draft · not saved yet"))
const busy = computed(() => state.value === "adding" || state.value === "previewing")
const KIND_WORDS: Record<string, string> = { number: "Number", status: "Status", text: "Text", list: "List", table: "Table", chart: "Line chart" }
</script>

<template>
  <section class="panel-draft" :class="{ 'is-added': added }" role="group" :aria-label="label" data-test="panel-draft-card" :data-state="state">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="added ? 'text-state-success' : 'text-state-running'">{{ label }}</p>
    <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="panel-draft-title">{{ card.panel.title }}</p>
    <p v-if="card.replaces && !added" class="m-0 text-secondary" data-test="panel-draft-replaces">Replaces your panel “{{ card.replaces.title }}” in place.</p>

    <template v-if="added">
      <p class="m-0 text-secondary">{{ replacing ? "Its card shows the new version where it was." : "It is on your Home board and refreshes while it is on screen." }}</p>
      <p v-if="message" class="m-0 text-state-error" role="alert">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="panel-draft-open" @click="router.push(toDashboard(HOME_BOARD_ID))">Open the dashboard</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <p class="m-0 text-secondary">Once added, it makes these calls on its own while on screen. Nothing is saved until you add it; the assistant cannot add it for you.</p>
      <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]" data-test="panel-draft-pieces">
        <li v-for="(p, i) in card.panel.pieces" :key="i" class="flex flex-wrap gap-x-2">
          <span class="text-primary break-words">{{ p.title }}</span>
          <span class="text-muted">{{ KIND_WORDS[p.kind] ?? p.kind }} from</span>
          <span class="font-mono text-secondary break-all">{{ p.tool }}</span>
          <span v-if="argsText(p.args)" class="w-full font-mono text-muted break-all" data-test="panel-draft-args">with {{ argsText(p.args) }}</span>
        </li>
      </ul>
      <template v-if="card.panel.actions?.length">
        <p class="m-0 text-secondary">{{ PANEL_DRAFT_ACTIONS }}</p>
        <ul class="m-0 flex list-none flex-col gap-1 p-0 text-[length:var(--text-small)]" data-test="panel-draft-actions">
          <li v-for="(a, i) in card.panel.actions" :key="i" class="flex flex-wrap gap-x-2">
            <span class="text-primary break-words">{{ a.label }}</span>
            <span class="text-muted">runs</span>
            <span class="font-mono text-secondary break-all">{{ a.tool }}</span>
            <span v-if="argsText(a.args)" class="w-full font-mono text-muted break-all">with {{ argsText(a.args) }}</span>
            <span v-if="a.inputs?.length" class="w-full text-muted" data-test="panel-draft-inputs">{{ panelDraftAsks(a.inputs.map((x) => x.label)) }}</span>
          </li>
        </ul>
      </template>
      <PanelPieces v-if="preview" :pieces="preview.pieces" :heading="card.panel.title" />
      <p v-if="message" class="m-0 text-state-error" role="alert" data-test="panel-draft-error">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="busy" data-test="panel-draft-add" @click="add">{{ replacing ? "Replace" : "Add to Home" }}</BaseButton>
        <BaseButton variant="secondary" size="sm" class-name="min-h-11" :disabled="busy" data-test="panel-draft-preview" @click="showPreview">{{ preview ? "Preview again" : "Preview" }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="busy" data-test="panel-draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.panel-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.panel-draft.is-added { border-left-color: rgb(var(--state-success)); }
</style>
