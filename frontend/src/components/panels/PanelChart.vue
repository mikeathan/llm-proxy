<script setup lang="ts">
import { computed, ref } from "vue"
import { chartGeometry, pointLabel, readingNumber, xLabels, nearestPoint } from "../../domain/panels"
import { useCardSize } from "../../composables/dashboard/useCardSize"
import { CHART_HEIGHT, CHART_NO_POINTS, chartLabel } from "../../constants/panels"
import type { PieceView } from "../../types/panels"

// One line chart of a panel piece, made to be read: a rounded y axis with the unit, labelled times, a light area, and a tooltip on hover or focus
// (the arrow keys step through the points). The marks that must sit on the line (the end dot, the crosshair, the tooltip) are drawn in the same box as the
// line and placed as shares of it, so they cannot drift from it. No headline number: the tooltip reads any point, and the axis gives the range.
// The data came from a tool the owner saved, so every label is drawn as text.
const props = defineProps<{ piece: PieceView }>()

const points = computed(() => props.piece.points ?? [])
const geo = computed(() => chartGeometry(points.value))
const xs = computed(() => xLabels(points.value))
const size = useCardSize()
// Three times side by side do not fit a phone or a small card: there the middle one is left out.
const middleLabel = computed(() => (size.value === "xs" || size.value === "sm" ? "hidden" : "max-sm:hidden"))
const unit = computed(() => (props.piece.unit ? ` ${props.piece.unit}` : ""))
const value = (i: number) => `${readingNumber(points.value[i]!.y)}${unit.value}`

// The point being read, from the pointer or the keys; none at rest.
const active = ref<number | null>(null)
const plot = ref<HTMLElement | null>(null)
function fromPointer(e: PointerEvent) {
  const box = plot.value?.getBoundingClientRect()
  if (!box || box.width === 0) return
  active.value = nearestPoint((e.clientX - box.left) / box.width, points.value.length)
}
function onKey(e: KeyboardEvent) {
  const last = points.value.length - 1
  const here = active.value ?? last
  const next = e.key === "ArrowLeft" ? here - 1 : e.key === "ArrowRight" ? here + 1 : e.key === "Home" ? 0 : e.key === "End" ? last : null
  if (e.key === "Escape") active.value = null
  if (next === null) return
  e.preventDefault()
  active.value = Math.min(last, Math.max(0, next))
}
// The longest tick label, drawn invisibly in the axis column so the column is as wide as its labels: the labels themselves are placed
// absolutely, and without it the column had no width and they hung outside the card (seen in the panel builder's preview, 2026-12-16).
const widestTick = computed(() => (geo.value?.axis.ticks ?? []).map((t) => `${readingNumber(t)}${unit.value}`).reduce((a, b) => (b.length > a.length ? b : a), ""))
const tipSide = computed(() => (geo.value && active.value !== null && geo.value.xs[active.value]! > 0.6 ? "-translate-x-full -ml-2" : "ml-2"))
// A ring in the card's own colour, so a dot reads against the line it sits on.
const DOT_RING = { borderColor: "rgb(var(--surface-raised))" }
const pct = (n: number) => `${Math.round(n * 1000) / 10}%`
</script>

<template>
  <div v-if="geo" class="grid grid-cols-[auto_1fr] gap-x-2 pt-2 text-[length:var(--text-micro)] text-faint tabular-nums" data-test="chart-frame">
    <span class="chart-plot relative block" :class="CHART_HEIGHT[size]" aria-hidden="true">
      <span class="invisible block h-0 overflow-hidden whitespace-nowrap">{{ widestTick }}</span>
      <span v-for="t in geo.axis.ticks" :key="t" class="absolute right-0 -translate-y-1/2 whitespace-nowrap" :style="{ top: pct(1 - (t - geo.axis.lo) / (geo.axis.hi - geo.axis.lo)) }" data-test="chart-tick">{{ readingNumber(t) }}{{ unit }}</span>
    </span>
    <span class="block min-w-0">
      <span
        ref="plot"
        :class="['chart-plot relative block touch-pan-y rounded-[var(--radius-sm)] focus-visible:outline-none focus-visible:ring-2', CHART_HEIGHT[size]]"
        tabindex="0"
        role="img"
        :aria-label="chartLabel(piece.title, points.length, value(0), pointLabel(points[0]!.x).text, value(points.length - 1), pointLabel(points[points.length - 1]!.x).text)"
        data-test="chart-plot"
        @pointerdown="fromPointer"
        @pointermove="fromPointer"
        @pointerleave="active = null"
        @focus="active = points.length - 1"
        @blur="active = null"
        @keydown="onKey"
      >
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" class="absolute inset-0 size-full text-accent-info-text" aria-hidden="true">
          <line v-for="t in geo.axis.ticks" :key="t" x1="0" x2="100" :y1="(1 - (t - geo.axis.lo) / (geo.axis.hi - geo.axis.lo)) * 100" :y2="(1 - (t - geo.axis.lo) / (geo.axis.hi - geo.axis.lo)) * 100" stroke="rgb(var(--border-hairline))" stroke-width="1" vector-effect="non-scaling-stroke" opacity="0.6" />
          <polygon :points="geo.area" fill="currentColor" opacity="0.12" />
          <polyline :points="geo.line" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke" />
        </svg>
        <span aria-hidden="true" class="absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-solid bg-current text-accent-info-text" :style="{ ...DOT_RING, left: pct(1), top: pct(geo.ys[geo.ys.length - 1]!) }" data-test="chart-last" />
        <template v-if="active !== null">
          <span aria-hidden="true" class="absolute inset-y-0 w-px -translate-x-1/2 bg-current text-muted opacity-60" :style="{ left: pct(geo.xs[active]!) }" />
          <span aria-hidden="true" class="absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-solid bg-current text-accent-info-text" :style="{ ...DOT_RING, left: pct(geo.xs[active]!), top: pct(geo.ys[active]!) }" />
          <span :class="['pointer-events-none absolute top-0 z-10 whitespace-nowrap rounded-[var(--radius-sm)] border border-strong bg-surface px-2 py-1 text-[length:var(--text-small)] text-primary', tipSide]" :style="{ left: pct(geo.xs[active]!) }" data-test="chart-tip">
            <span class="mr-2 text-muted" :title="pointLabel(points[active]!.x).title">{{ pointLabel(points[active]!.x).text }}</span>{{ value(active) }}
          </span>
        </template>
      </span>
      <span class="sr-only" aria-live="polite" data-test="chart-live">{{ active !== null ? `${pointLabel(points[active]!.x).text}: ${value(active)}` : "" }}</span>
      <span v-if="xs" class="relative mt-1 block h-4" aria-hidden="true">
        <span v-for="(l, i) in xs" :key="i" :class="['absolute whitespace-nowrap', l.at === 0 ? '' : l.at === 1 ? '-translate-x-full' : `-translate-x-1/2 ${middleLabel}`]" :style="{ left: pct(l.at) }" :title="l.title" data-test="chart-x-label">{{ l.text }}</span>
      </span>
    </span>
  </div>
  <p v-else-if="points.length === 1" class="m-0 text-[length:var(--text-numeral)] font-semibold text-primary tabular-nums" data-test="chart-single">{{ value(0) }}</p>
  <p v-else class="m-0 text-muted">{{ CHART_NO_POINTS }}</p>
</template>

<style scoped>
/* In a dashboard card given a height, the chart takes the room the card has over its other pieces (PanelPieces works it out). */
.chart-plot {
  min-height: var(--chart-room, 0);
}
</style>
