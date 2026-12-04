<script setup lang="ts">
import { chartPoints, formatNumber, readingTime } from "../../domain/panels"
import { formatAbsoluteTime, formatRelativeTime } from "../../utils/format/time"
import type { ColumnShow, PieceView } from "../../types/panels"

// What a panel shows: each piece as plain text, numbers and a line. Everything here came from a tool or an address the owner saved, so it is
// drawn as text only (never as HTML), and a piece that could not be read says why in its own place while the others still show.
defineProps<{ pieces: readonly PieceView[] }>()
// A table column that reads a saved source's raw number (a runtime in ticks) offers "Show as" under its heading; choosing one is the card's to save.
const emit = defineEmits<{ (e: "show-as", change: { show: ColumnShow; id: string }): void }>()
const choose = (show: ColumnShow, event: Event) => emit("show-as", { show, id: (event.target as HTMLSelectElement).value })

// The reading's own time, when the piece names one: "as of 5 min ago", the full time on hover; a time that cannot be read is shown as given.
const asOf = (at: string) => {
  const iso = readingTime(at)
  return iso ? { text: formatRelativeTime(iso), title: formatAbsoluteTime(iso) } : { text: at, title: at }
}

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
            <tr><th v-for="(c, j) in p.columns ?? []" :key="j" scope="col" class="sticky top-0 border-b border-hairline bg-surface py-1 pr-3 font-medium text-muted">{{ c }}
              <select
                v-if="p.shows?.[j]"
                :value="p.shows[j]!.current"
                class="form-control mt-1 block w-full min-w-[9rem] font-normal"
                :aria-label="`Show ${c} as`"
                data-test="column-show-as"
                @change="choose(p.shows[j]!, $event)"
              >
                <option v-if="p.shows[j]!.current === 'custom'" value="custom" disabled>Custom</option>
                <option v-for="o in p.shows[j]!.options" :key="o.id" :value="o.id">{{ o.label }}</option>
              </select>
            </th></tr>
          </thead>
          <tbody>
            <tr v-for="(row, j) in p.rows ?? []" :key="j">
              <td v-for="(cell, k) in row" :key="k" class="border-b border-hairline py-1 pr-3 break-words text-primary">{{ cell }}</td>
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
      <p v-if="p.kept" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="piece-kept">Last reading kept. The latest refresh found nothing: {{ p.kept }}</p>
    </li>
  </ul>
</template>
