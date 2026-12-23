<script setup lang="ts">
import { computed, toRef, watch } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { useBoardDraftActions } from "../../../composables/panels/useBoardDraftActions"
import { toDashboard } from "../../../router/routes"
import { HOME_BOARD_ID } from "../../../constants/dashboard"
import type { BoardDraftCard } from "../../../types/panels"

// A dashboard board the assistant proposes: sections of panels. Everything on it is the tool's checked board (never the model's words), shown as text.
// Nothing is saved until the owner presses Add board; the assistant cannot press it. Each panel is saved, then the board is laid out beside the others.
const props = defineProps<{ card: BoardDraftCard }>()
const emit = defineEmits<{ dismiss: []; added: [] }>()

const router = useRouter()
const { state, message, boardId, add } = useBoardDraftActions(toRef(() => props.card.board))
const added = computed(() => state.value === "added" || !!props.card.added)
watch(added, (now) => { if (now) emit("added") })
const busy = computed(() => state.value === "adding")
const count = computed(() => props.card.board.sections.reduce((n, s) => n + s.panels.length, 0))
const label = computed(() => (added.value ? "Added" : "Board draft · not saved yet"))
const panelWord = (n: number) => (n === 1 ? "1 panel" : `${n} panels`)
</script>

<template>
  <section class="board-draft" :class="{ 'is-added': added }" role="group" :aria-label="label" data-test="board-draft-card" :data-state="state">
    <p class="m-0 font-mono text-[length:var(--text-micro)] font-medium uppercase tracking-[var(--tracking-micro)]" :class="added ? 'text-state-success' : 'text-state-running'">{{ label }}</p>
    <p class="m-0 text-[length:var(--text-body)] font-semibold text-primary break-words" data-test="board-draft-title">{{ card.board.title }}</p>

    <ol class="m-0 flex list-none flex-col gap-2 p-0" aria-label="Sections">
      <li v-for="(s, i) in card.board.sections" :key="i" class="flex flex-col gap-1" data-test="board-draft-section">
        <span v-if="s.title" class="text-[length:var(--text-small)] text-secondary break-words">{{ s.title }}</span>
        <ul class="m-0 grid list-none gap-1 p-0" :style="{ gridTemplateColumns: `repeat(${s.panels.length}, minmax(0, 1fr))` }">
          <li v-for="p in s.panels" :key="p.id" class="board-draft-panel min-w-0 break-words" data-test="board-draft-panel">{{ p.title }}</li>
        </ul>
      </li>
    </ol>

    <template v-if="added">
      <p class="m-0 text-secondary" data-test="board-draft-added">The board is on your dashboard. Each panel reads its tools on its own while it is on screen.</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" data-test="board-draft-open" @click="router.push(toDashboard(boardId ?? HOME_BOARD_ID))">{{ boardId ? "Open the board" : "Open the dashboard" }}</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" @click="emit('dismiss')">Close</BaseButton>
      </div>
    </template>

    <template v-else>
      <p v-if="card.note" class="m-0 text-secondary break-words" data-test="board-draft-note">{{ card.note }}</p>
      <p class="m-0 text-secondary">Adds {{ panelWord(count) }} and a board. Nothing is saved until you add it; the assistant cannot add it for you.</p>
      <p v-if="message" class="m-0 text-state-error" role="alert" data-test="board-draft-error">{{ message }}</p>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="primary" size="sm" class-name="min-h-11" :disabled="busy" data-test="board-draft-add" @click="add">Add board</BaseButton>
        <BaseButton variant="ghost" size="sm" class-name="min-h-11" :disabled="busy" data-test="board-draft-dismiss" @click="emit('dismiss')">Not now</BaseButton>
      </div>
    </template>
  </section>
</template>

<style scoped>
.board-draft { @apply flex flex-col gap-2 rounded-[var(--radius-md)] border border-strong bg-surface p-3 text-[length:var(--text-body)]; border-left: 3px solid rgb(var(--state-running)); }
.board-draft.is-added { border-left-color: rgb(var(--state-success)); }
.board-draft-panel { @apply rounded-[var(--radius-sm)] border border-strong bg-canvas px-2 py-1 text-[length:var(--text-small)] text-primary; }
</style>
