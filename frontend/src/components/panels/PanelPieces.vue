<script setup lang="ts">
import { ref } from "vue"
import { chartPoints, formatNumber, nextSort, readingTime, sortedRows } from "../../domain/panels"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { PIECE_KEPT_AGE, PIECE_KEPT_NOTHING } from "../../constants/panels"
import type { PieceView, TableSort } from "../../types/panels"

// What a panel shows: each piece as plain text, numbers and a line. Everything here came from a tool or an address the owner saved, so it is
// drawn as text only (never as HTML), and a piece that could not be read says why in its own place while the others still show.
defineProps<{ pieces: readonly PieceView[] }>()
// A card may add something under a piece (the dashboard card's Watch this); the preview in a chat draft adds nothing.
defineSlots<{ "piece-extra"?(props: { piece: PieceView; index: number }): unknown }>()

// A table sorts in the card, by the heading the owner clicks (ascending, descending, as it came); it is not saved, and a refresh keeps it.
const sorts = ref<Record<number, TableSort | undefined>>({})
const clickHeading = (piece: number, col: number) => { sorts.value = { ...sorts.value, [piece]: nextSort(sorts.value[piece], col) } }
const ariaSort = (piece: number, col: number) => { const s = sorts.value[piece]; return s?.col === col ? (s.dir === "asc" ? "ascending" : "descending") : "none" }
const arrow = (piece: number, col: number) => { const s = sorts.value[piece]; return s?.col === col ? (s.dir === "asc" ? "▲" : "▼") : "" }

// The reading's own time, when the piece names one: "as of 5 min ago", the full time on hover; a time that cannot be read is shown as given.
const asOf = (at: string) => {
  const iso = readingTime(at)
  return iso ? { text: formatRelativeTime(iso), title: formatAbsoluteTime(iso) } : { text: at, title: at }
}

// A kept reading says how old it is when the card knows (a service that did not answer), and why: "Last good reading, 12 min ago. The source could not be reached."
const keptNote = (p: PieceView) =>
  p.kept_at ? `${PIECE_KEPT_AGE(formatRelativeTime(p.kept_at))} ${p.kept}` : `${PIECE_KEPT_NOTHING} ${p.kept}`

const CHART_W = 100
const CHART_H = 32
const chartLabel = (p: PieceView) => {
  const pts = p.points ?? []
  if (!pts.length) return `${p.title}: no points`
  const first = pts[0]!
  const last = pts[pts.length - 1]!
  return `${p.title}: ${pts.length} points, from ${formatNumber(first.y)} at ${first.x} to ${formatNumber(last.y)} at ${last.x}`
}
</script>

<template>
  <ul class="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3 p-0" data-test="panel-pieces">
    <li
      v-for="(p, i) in pieces"
      :key="i"
      :class="['flex min-w-0 flex-col gap-1', p.kind === 'table' || p.kind === 'chart' || p.kind === 'list' ? 'col-span-full' : '']"
      :data-kind="p.kind"
      data-test="panel-piece"
    >
      <p class="m-0 truncate font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted">{{ p.title }}</p>
      <p v-if="p.problem" class="m-0 text-[length:var(--text-small)] text-state-error break-words" data-test="piece-problem">{{ p.problem }}</p>

      <p v-else-if="p.kind === 'number'" class="m-0 text-[length:var(--text-numeral)] font-semibold text-primary tabular-nums">
        {{ p.number !== undefined ? formatNumber(p.number) : (p.value ?? "—") }}<span v-if="p.unit" class="ml-1 text-[length:var(--text-small)] font-normal text-muted">{{ p.unit }}</span>
      </p>

      <p v-else-if="p.kind === 'status'" class="m-0 flex items-center gap-2 text-primary">
        <span
          aria-hidden="true"
          :class="['inline-block size-2 shrink-0 rounded-full', p.ok === true ? 'bg-state-success' : p.ok === false ? 'bg-state-error' : 'bg-state-running']"
        />
        <span class="break-words">{{ p.value ?? "—" }}</span>
        <span class="sr-only">{{ p.ok === true ? "(good)" : p.ok === false ? "(needs a look)" : "" }}</span>
      </p>

      <p v-else-if="p.kind === 'text'" class="m-0 whitespace-pre-line break-words text-primary">{{ p.value ?? "—" }}</p>

      <template v-else-if="p.kind === 'list'">
        <ul class="m-0 flex max-h-80 list-none flex-col divide-y divide-hairline overflow-y-auto p-0 text-[length:var(--text-small)]">
          <li v-for="(item, j) in p.items ?? []" :key="j" class="flex justify-between gap-3 py-1">
            <span class="min-w-0 break-words text-primary">{{ item.label }}</span>
            <span v-if="item.value" class="shrink-0 tabular-nums text-secondary">{{ item.value }}</span>
          </li>
        </ul>
        <p v-if="!(p.items ?? []).length" class="m-0 text-muted">Nothing to show.</p>
      </template>

      <div v-else-if="p.kind === 'table'" class="max-h-80 overflow-auto" data-test="panel-table-scroll">
        <table class="w-full border-collapse text-left text-[length:var(--text-small)]">
          <thead>
            <tr><th v-for="(c, j) in p.columns ?? []" :key="j" scope="col" :aria-sort="ariaSort(i, j)" class="sticky top-0 border-b border-hairline bg-surface py-1 pr-3 font-medium text-muted">
              <button type="button" class="m-0 cursor-pointer border-0 bg-transparent p-0 text-left font-medium text-inherit hover:text-primary" data-test="table-sort" @click="clickHeading(i, j)">{{ c }}<span v-if="arrow(i, j)" class="ml-1" aria-hidden="true">{{ arrow(i, j) }}</span></button>
            </th></tr>
          </thead>
          <tbody>
            <tr v-for="j in sortedRows(p.rows ?? [], p.keys, sorts[i])" :key="j">
              <td v-for="(cell, k) in p.rows![j]" :key="k" class="border-b border-hairline py-1 pr-3 break-words text-primary">{{ cell }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <svg
        v-else-if="p.kind === 'chart'"
        :viewBox="`0 0 ${CHART_W} ${CHART_H}`"
        preserveAspectRatio="none"
        class="h-16 w-full text-accent-info-text"
        role="img"
        :aria-label="chartLabel(p)"
      >
        <polyline :points="chartPoints(p.points ?? [], CHART_W, CHART_H)" fill="none" stroke="currentColor" stroke-width="1.5" vector-effect="non-scaling-stroke" />
      </svg>

      <p v-if="p.more" class="m-0 text-[length:var(--text-small)] text-muted">and {{ p.more }} more</p>
      <p v-if="p.at && !p.problem" class="m-0 text-[length:var(--text-micro)] text-faint" :title="asOf(p.at).title" data-test="piece-at">as of {{ asOf(p.at).text }}</p>
      <p v-if="p.kept" class="m-0 text-[length:var(--text-micro)] text-faint" :title="p.kept_at ? formatAbsoluteTime(p.kept_at) : undefined" data-test="piece-kept">{{ keptNote(p) }}</p>
      <slot name="piece-extra" :piece="p" :index="i" />
    </li>
  </ul>
</template>
