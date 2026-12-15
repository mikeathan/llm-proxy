<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { cellText, chartPoints, chartAxis, chartSummary, clampedText, displayOrder, isLongText, readableTime, formatNumber, listBars, meterFraction, nextSort, numericColumns, readingNumber, readingTime, sortedRows, statColumns, textTime } from "../../domain/panels"
import { useCardSize } from "../../composables/dashboard/useCardSize"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import { PIECE_KEPT_AGE, PIECE_KEPT_NOTHING, PIECE_SHOW_ALL, PIECE_SHOW_LESS, PIECE_TEXT_CLAMP, pieceRemoveLabel, TABLE_ROWS_SHOWN, TABLE_SHOW_ALL, TABLE_SHOW_FEWER } from "../../constants/panels"
import type { PieceView, TableSort } from "../../types/panels"

// What a panel shows: each piece as plain text, numbers and a line. Everything here came from a tool or an address the owner saved, so it is
// drawn as text only (never as HTML), and a piece that could not be read says why in its own place while the others still show.
// `removable` draws one small control on each piece (the dashboard card while its board is being edited); the card decides what pressing it does.
const props = defineProps<{ pieces: readonly PieceView[]; removable?: boolean }>()
const emit = defineEmits<{ (e: "remove", index: number): void }>()
// A card may add something under a piece (the dashboard card's Watch this); the preview in a chat draft adds nothing.
defineSlots<{ "piece-extra"?(props: { piece: PieceView; index: number }): unknown }>()

// The readings come first, in even rows, then what needs room (charts, lists, tables, long text). Each piece keeps its own index (its watch and sort), whatever its place here.
const ordered = computed(() => displayOrder(props.pieces).map((i) => ({ p: props.pieces[i]!, i })))
const wide = (p: PieceView) => p.kind === "table" || p.kind === "chart" || p.kind === "list" || isLongText(p)
const readingCount = computed(() => props.pieces.filter((p) => !wide(p)).length)
const stripStyle = computed(() => ({ "--stat-cols": statColumns(readingCount.value) }))
// A long table shows a few rows (fewer in a small card) until the owner asks for all of it; the open ones are not saved, and a refresh keeps them.
const cardSize = useCardSize()
const openTable = ref<Record<number, boolean>>({})
const toggleTable = (i: number) => { openTable.value = { ...openTable.value, [i]: !openTable.value[i] } }
const rowLimit = computed(() => TABLE_ROWS_SHOWN[cardSize.value])
const tableRows = (p: PieceView, i: number) => {
  const sorted = sortedRows(p.rows ?? [], p.keys, sorts.value[i])
  return openTable.value[i] ? sorted : sorted.slice(0, rowLimit.value)
}

// A table sorts in the card, by the heading the owner clicks (ascending, descending, as it came); it is not saved, and a refresh keeps it.
const sorts = ref<Record<number, TableSort | undefined>>({})
const clickHeading = (piece: number, col: number) => { sorts.value = { ...sorts.value, [piece]: nextSort(sorts.value[piece], col) } }
const ariaSort = (piece: number, col: number) => { const s = sorts.value[piece]; return s?.col === col ? (s.dir === "asc" ? "ascending" : "descending") : "none" }
const arrow = (piece: number, col: number) => { const s = sorts.value[piece]; return s?.col === col ? (s.dir === "asc" ? "▲" : "▼") : "" }

// Everything a piece adapts to, worked out once per view (never per cell in the template: a table holds up to 500 rows).
const shaped = computed(() =>
  props.pieces.map((p) => ({
    meter: p.kind === "number" ? meterFraction(p) : null,
    bars: p.kind === "list" ? listBars(p.items ?? []) : null,
    numeric: p.kind === "table" ? numericColumns(p.rows ?? [], p.keys) : [],
    chart: p.kind === "chart" ? chartSummary(p.points ?? []) : null,
    axis: p.kind === "chart" ? chartAxis(p.points ?? []) : null,
    longText: isLongText(p),
    clipped: p.kind === "text" ? clampedText(p.value ?? "", PIECE_TEXT_CLAMP).clipped : false,
  })),
)

// Long text stops at a few lines until the owner asks for all of it; the open ones are not saved, and a refresh keeps them.
const openText = ref<Record<number, boolean>>({})
const toggleText = (i: number) => { openText.value = { ...openText.value, [i]: !openText.value[i] } }
const shownText = (p: PieceView, i: number) => (openText.value[i] ? { text: p.value ?? "", clipped: true } : clampedText(p.value ?? "", PIECE_TEXT_CLAMP))
// A text value that is exactly an ISO time reads as how long ago, the full time on hover; any other text is shown as it is.
const timeText = (p: PieceView) => {
  const iso = p.value ? textTime(p.value) : null
  return iso ? { text: formatRelativeTime(iso), title: formatAbsoluteTime(iso) } : null
}

// A cell, label or value that is an ISO time reads as one; anything else is shown as it came. The title carries the full time.
const shown = (s: string | undefined) => { const t = s ? readableTime(s) : null; return t ? { text: t.text, title: t.title } : { text: s ?? "", title: undefined } }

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
  <!-- The readings share rows of --stat-cols columns, and a card too narrow for them fits fewer (7 rem at least each). -->
  <ul class="m-0 grid list-none grid-cols-[repeat(auto-fit,minmax(max(7rem,calc(100%/var(--stat-cols)-1rem)),1fr))] gap-3 p-0" :style="stripStyle" data-test="panel-pieces">
    <li
      v-for="{ p, i } in ordered"
      :key="i"
      :class="['group relative flex min-w-0 flex-col gap-1', wide(p) ? 'col-span-full' : '']"
      :data-kind="p.kind"
      data-test="panel-piece"
    >
      <p :class="['m-0 truncate font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted', removable ? 'pr-8' : '']">{{ p.title }}</p>
      <!-- Faint where there is a pointer until the piece is hovered or focused, full on a touch screen. -->
      <BaseButton
        v-if="removable"
        variant="ghost"
        size="sm"
        icon="close"
        icon-only
        :label="pieceRemoveLabel(p.title)"
        class-name="absolute right-0 top-0 [@media(hover:hover)]:opacity-40 hover:opacity-100 group-hover:opacity-100 focus-visible:opacity-100"
        data-test="piece-remove"
        @click="emit('remove', i)"
      />
      <p v-if="p.problem" class="m-0 text-[length:var(--text-small)] text-state-error break-words" data-test="piece-problem">{{ p.problem }}</p>

      <template v-else-if="p.kind === 'number'">
        <p class="m-0 text-[length:var(--text-numeral)] font-semibold text-primary tabular-nums">
          {{ p.number !== undefined ? readingNumber(p.number) : (p.value ?? "—") }}<span v-if="p.unit" class="ml-1 text-[length:var(--text-small)] font-normal text-muted">{{ p.unit }}</span>
        </p>
        <span
          v-if="shaped[i]!.meter !== null"
          role="meter"
          :aria-label="p.title"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="Math.round(shaped[i]!.meter! * 100)"
          class="block h-1 overflow-hidden rounded-full bg-hairline"
          data-test="piece-meter"
        ><span class="block h-full rounded-full bg-current text-accent-info-text" :style="{ width: `${shaped[i]!.meter! * 100}%` }" /></span>
      </template>

      <p v-else-if="p.kind === 'status'" class="m-0 flex items-center gap-2 text-primary">
        <span
          aria-hidden="true"
          :class="['inline-block size-2 shrink-0 rounded-full', p.ok === true ? 'bg-state-success' : p.ok === false ? 'bg-state-error' : 'bg-state-running']"
        />
        <span class="break-words" :title="shown(p.value).title">{{ p.value === undefined ? "—" : shown(p.value).text }}</span>
        <span class="sr-only">{{ p.ok === true ? "(good)" : p.ok === false ? "(needs a look)" : "" }}</span>
      </p>

      <template v-else-if="p.kind === 'text'">
        <p v-if="timeText(p)" class="m-0 text-primary" :title="timeText(p)!.title" data-test="piece-time">{{ timeText(p)!.text }}</p>
        <template v-else>
          <p class="m-0 whitespace-pre-line break-words text-primary">{{ shownText(p, i).text || "—" }}</p>
          <button
            v-if="shaped[i]!.clipped"
            type="button"
            class="m-0 min-h-11 cursor-pointer self-start border-0 bg-transparent p-0 text-left text-[length:var(--text-small)] text-muted underline decoration-dotted underline-offset-4 hover:text-primary [@media(pointer:fine)]:min-h-7"
            :aria-expanded="!!openText[i]"
            data-test="piece-text-toggle"
            @click="toggleText(i)"
          >{{ openText[i] ? PIECE_SHOW_LESS : PIECE_SHOW_ALL }}</button>
        </template>
      </template>

      <template v-else-if="p.kind === 'list'">
        <ul class="m-0 flex max-h-80 list-none flex-col divide-y divide-hairline overflow-y-auto p-0 text-[length:var(--text-small)]">
          <li v-for="(item, j) in p.items ?? []" :key="j" class="flex flex-col py-1">
            <span class="flex justify-between gap-3">
              <span class="min-w-0 break-words text-primary" :title="shown(item.label).title">{{ shown(item.label).text }}</span>
              <span v-if="item.value" class="shrink-0 text-right tabular-nums text-secondary" :title="shown(item.value).title">{{ shown(item.value).text }}</span>
            </span>
            <span v-if="shaped[i]!.bars" aria-hidden="true" class="mt-0.5 block h-0.5 overflow-hidden rounded-full bg-hairline" data-test="piece-bar"><span class="block h-full rounded-full bg-current text-accent-info-text opacity-60" :style="{ width: `${shaped[i]!.bars![j]! * 100}%` }" /></span>
          </li>
        </ul>
        <p v-if="!(p.items ?? []).length" class="m-0 text-muted">Nothing to show.</p>
      </template>

      <template v-else-if="p.kind === 'table'">
        <div class="max-h-80 overflow-auto" data-test="panel-table-scroll">
          <table class="w-full border-collapse text-left text-[length:var(--text-small)]">
            <thead>
              <tr><th v-for="(c, j) in p.columns ?? []" :key="j" scope="col" :aria-sort="ariaSort(i, j)" :class="['sticky top-0 border-b border-hairline bg-surface py-1 pr-3 font-medium text-muted', shaped[i]!.numeric[j] ? 'text-right' : '']">
                <button type="button" class="m-0 cursor-pointer border-0 bg-transparent p-0 text-left font-medium text-inherit hover:text-primary" data-test="table-sort" @click="clickHeading(i, j)">{{ c }}<span v-if="arrow(i, j)" class="ml-1" aria-hidden="true">{{ arrow(i, j) }}</span></button>
              </th></tr>
            </thead>
            <tbody>
              <tr v-for="j in tableRows(p, i)" :key="j">
                <td v-for="(cell, k) in p.rows![j]" :key="k" :class="['border-b border-hairline py-1 pr-3 break-words text-primary', shaped[i]!.numeric[k] ? 'text-right tabular-nums' : '']" :title="shown(cell).title">{{ shown(cellText(cell, p.keys?.[j]?.[k])).text }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <button
          v-if="(p.rows?.length ?? 0) > rowLimit"
          type="button"
          class="m-0 min-h-11 cursor-pointer self-center border-0 bg-transparent p-0 text-[length:var(--text-small)] text-accent-info-text hover:underline [@media(pointer:fine)]:min-h-7"
          :aria-expanded="!!openTable[i]"
          data-test="table-more"
          @click="toggleTable(i)"
        >{{ openTable[i] ? TABLE_SHOW_FEWER : TABLE_SHOW_ALL(p.rows!.length) }}</button>
      </template>

      <template v-else-if="p.kind === 'chart'">
        <template v-if="shaped[i]!.chart">
          <p class="m-0 flex flex-wrap items-baseline gap-x-3" data-test="chart-summary">
            <span class="text-[length:var(--text-numeral)] font-semibold text-primary tabular-nums">{{ readingNumber(shaped[i]!.chart!.last) }}<span v-if="p.unit" class="ml-1 text-[length:var(--text-small)] font-normal text-muted">{{ p.unit }}</span></span>
          </p>
          <div v-if="shaped[i]!.chart!.line && shaped[i]!.axis" class="grid grid-cols-[auto_1fr] gap-x-2 text-[length:var(--text-micro)] text-faint tabular-nums" data-test="chart-frame">
            <span class="flex h-16 flex-col justify-between text-right" aria-hidden="true">
              <span>{{ readingNumber(shaped[i]!.chart!.max) }}{{ p.unit ? " " + p.unit : "" }}</span>
              <span>{{ readingNumber(shaped[i]!.chart!.min) }}{{ p.unit ? " " + p.unit : "" }}</span>
            </span>
            <span class="relative block">
              <svg
                :viewBox="`0 0 ${CHART_W} ${CHART_H}`"
                preserveAspectRatio="none"
                class="block h-16 w-full text-accent-info-text"
                role="img"
                :aria-label="chartLabel(p)"
              >
                <line x1="0" y1="0" x2="100" y2="0" stroke="var(--color-hairline, currentColor)" stroke-width="1" vector-effect="non-scaling-stroke" opacity="0.5" />
                <line x1="0" y1="32" x2="100" y2="32" stroke="var(--color-hairline, currentColor)" stroke-width="1" vector-effect="non-scaling-stroke" opacity="0.5" />
                <polyline :points="chartPoints(p.points ?? [], CHART_W, CHART_H)" fill="none" stroke="currentColor" stroke-width="1.5" vector-effect="non-scaling-stroke" />
              </svg>
              <span aria-hidden="true" class="absolute right-0 size-2 translate-x-1/2 -translate-y-1/2 rounded-full bg-current text-accent-info-text" :style="{ top: `${shaped[i]!.axis!.lastY * 100}%` }" data-test="chart-last" />
              <span v-if="shaped[i]!.axis!.first" class="mt-1 flex justify-between gap-2"><span>{{ shaped[i]!.axis!.first }}</span><span>{{ shaped[i]!.axis!.last }}</span></span>
            </span>
          </div>
        </template>
        <p v-else class="m-0 text-muted">Nothing to show.</p>
      </template>

      <p v-if="p.more" class="m-0 text-[length:var(--text-small)] text-muted">and {{ p.more }} more</p>
      <p v-if="p.at && !p.problem" class="m-0 text-[length:var(--text-micro)] text-faint" :title="asOf(p.at).title" data-test="piece-at">as of {{ asOf(p.at).text }}</p>
      <p v-if="p.kept" class="m-0 text-[length:var(--text-micro)] text-faint" :title="p.kept_at ? formatAbsoluteTime(p.kept_at) : undefined" data-test="piece-kept">{{ keptNote(p) }}</p>
      <slot name="piece-extra" :piece="p" :index="i" />
    </li>
  </ul>
</template>
