<script setup lang="ts">
import { computed } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { BUILDER_KIND_LABELS, BUILDER_PIECE_KIND, BUILDER_PIECE_TITLE, BUILDER_PIECE_UNIT, builderMoveDown, builderMoveUp, builderRemovePiece } from "../../constants/panels"
import { argsText, rankWords } from "../../domain/panels"
import { originLabel } from "../../domain/panelBuilder"
import type { PanelPiece, PieceKind } from "../../types/panels"

// One piece of the panel in the builder: its label, how it shows, its unit (a number's), where it reads from (`garmin · sleep`, then its path), and buttons to move it or remove it.
// A piece of one value can show as a number, a status or a text; a piece of a list (a chart or list made from a table column) as a chart or a
// list. A total, a table, a picture or a button made in a chat keep their kind.
const props = defineProps<{ piece: PanelPiece; index: number; count: number }>()
const emit = defineEmits<{ change: [piece: PanelPiece]; move: [by: -1 | 1]; remove: [] }>()

const ONE_VALUE: readonly PieceKind[] = ["number", "status", "text"]
const A_LIST: readonly PieceKind[] = ["chart", "list"]
const kinds = computed<readonly PieceKind[]>(() => (props.piece.total ? [props.piece.kind] : ONE_VALUE.includes(props.piece.kind) ? ONE_VALUE : A_LIST.includes(props.piece.kind) ? A_LIST : [props.piece.kind]))
const name = computed(() => props.piece.title || props.piece.path || `piece ${props.index + 1}`)

function setKind(kind: PieceKind) {
  const p = props.piece
  if (kind === "list") return emit("change", { ...p, kind, label: p.x || p.value, value: p.value })
  if (kind === "chart") return emit("change", { ...p, kind, x: p.label !== p.value ? p.label : undefined, value: p.value })
  emit("change", { ...p, kind, ...(kind === "number" ? {} : { unit: undefined }) })
}
</script>

<template>
  <li class="flex flex-col gap-2 rounded-[var(--radius-md)] border border-hairline bg-surface p-2" data-test="builder-piece">
    <div class="grid grid-cols-[minmax(0,1fr)_8rem_5rem] gap-2 max-sm:grid-cols-[minmax(0,1fr)_7rem]">
      <input
        :value="piece.title" type="text" class="form-control" :aria-label="`${BUILDER_PIECE_TITLE} of ${name}`" maxlength="60" autocomplete="off"
        data-test="builder-piece-title" @input="emit('change', { ...piece, title: ($event.target as HTMLInputElement).value })"
      />
      <select :value="piece.kind" class="form-control" :aria-label="`${BUILDER_PIECE_KIND} of ${name}`" :disabled="kinds.length < 2" data-test="builder-piece-kind" @change="setKind(($event.target as HTMLSelectElement).value as PieceKind)">
        <option v-for="k in kinds" :key="k" :value="k">{{ BUILDER_KIND_LABELS[k] }}</option>
      </select>
      <input
        v-if="piece.kind === 'number'" :value="piece.unit ?? ''" type="text" class="form-control max-sm:col-span-2" :aria-label="`${BUILDER_PIECE_UNIT} of ${name}`" :placeholder="BUILDER_PIECE_UNIT"
        autocomplete="off" spellcheck="false" data-test="builder-piece-unit" @input="emit('change', { ...piece, unit: ($event.target as HTMLInputElement).value || undefined })"
      />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <span class="rounded-[var(--radius-sm)] bg-surface-hover px-1.5 py-0.5 font-mono text-[length:var(--text-micro)] text-secondary" data-test="builder-piece-origin">{{ originLabel(piece) }}</span>
      <span class="min-w-0 flex-1 truncate font-mono text-[length:var(--text-micro)] text-faint" :title="`${piece.tool} ${argsText(piece.args)} ${piece.path ?? ''}`">{{ [piece.path, rankWords(piece)].filter(Boolean).join(' · ') }}</span>
      <BaseButton variant="ghost" size="sm" icon="chevron-up" icon-only :label="builderMoveUp(name)" :disabled="index === 0" @click="emit('move', -1)" />
      <BaseButton variant="ghost" size="sm" icon="chevron-down" icon-only :label="builderMoveDown(name)" :disabled="index === count - 1" @click="emit('move', 1)" />
      <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="builderRemovePiece(name)" data-test="builder-piece-remove" @click="emit('remove')" />
    </div>
  </li>
</template>
