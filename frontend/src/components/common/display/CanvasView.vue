<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, ref, toRef, watch } from 'vue'
import BaseButton from '../buttons/BaseButton.vue'
import { useCanvasImage } from '../../../composables/canvas/useCanvasImage'
import { useCanvasExport } from '../../../composables/canvas/useCanvasExport'
import { useLiveScene } from '../../../composables/canvas/useLiveScene'
import { APP_ROOT_ID, CANVAS_DOWNLOAD_LABEL, CANVAS_DRAWING, CANVAS_LABELS, CANVAS_EXPORT_LABELS, CANVAS_PIN, CANVAS_PINNED_LABEL, CANVAS_SAVE, CANVAS_SAVE_LABEL, canvasExportTitle, CANVAS_PIN_LABEL, CANVAS_SOURCE_LABEL, SCENE_CLOSE, SCENE_DRAG_HINT, SCENE_EXPANDED_LABEL, SCENE_EXPAND, SCENE_HINT_MS, SCENE_RESET,
  SCENE_TOP, SCENE_TURN_LEFT, SCENE_TURN_RIGHT, SCENE_TURN_STEP, SCENE_WHEEL_HINT, SCENE_ZOOM_IN, SCENE_ZOOM_OUT, SCENE_ZOOM_STEP } from '../../../constants/canvas'
import type { CanvasKind } from '../../../types/canvas'

// One canvas: a diagram, an SVG picture or a 3D scene a model wrote (or a workspace file holds), drawn as an image. Nothing the
// model wrote is put in the page as markup. When it cannot be drawn the reason is said and the source stays readable as text.
// It is drawn three ways: in an answer (framed, with its source, and Pin when the chat offers it), as a dashboard card or in a file preview
// (the picture alone: the card's arrow and the file's Edit switch already lead to the source).
const props = withDefaults(defineProps<{ kind: CanvasKind; source: string; variant?: 'answer' | 'card' | 'preview' }>(), { variant: 'answer' })

const { url, problem, note, drawing, rotate } = useCanvasImage(toRef(props, 'kind'), toRef(props, 'source'))
const label = computed(() => CANVAS_LABELS[props.kind])
const download = computed(() => `${props.kind}.${props.kind === 'scene' ? 'png' : 'svg'}`)

// A scene on screen is live (useLiveScene): dragged to orbit and slowly turning, on a context lent by the pool. The still picture is under it and shows otherwise.
const frame = ref<HTMLElement | null>(null)
// A plain wheel over an inline view scrolls the page; the hint says how to zoom, and goes by itself.
const hint = ref(false)
let hintTimer: ReturnType<typeof setTimeout> | undefined
function showHint() {
  hint.value = true
  clearTimeout(hintTimer)
  hintTimer = setTimeout(() => { hint.value = false }, SCENE_HINT_MS)
}
const { live } = useLiveScene(frame, toRef(props, 'kind'), toRef(props, 'source'), showHint)

// Expanded, the picture takes the whole window (moved to the body, not remounted, so the live view and its context stay). Escape and Close
// leave it, focus goes back to the button that opened it, and the page behind does not scroll meanwhile.
const expanded = ref(false)
const expandButton = ref<InstanceType<typeof BaseButton> | null>(null)
const closeButton = ref<InstanceType<typeof BaseButton> | null>(null)
let bodyOverflow = ''
// The page behind a modal view is out of reach of Tab and of a screen reader's cursor while it is open.
const setPageInert = (on: boolean) => document.getElementById(APP_ROOT_ID)?.toggleAttribute('inert', on)
const focusOf = (b: InstanceType<typeof BaseButton> | null) => (b?.$el as HTMLElement | undefined)?.focus()
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') toggleExpanded(false)
}
function toggleExpanded(on: boolean) {
  if (on === expanded.value) return
  expanded.value = on
  if (on) {
    bodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    window.addEventListener('keydown', onKey)
    setPageInert(true)
  } else release()
  void nextTick(() => focusOf(on ? closeButton.value : expandButton.value))
}
function release() {
  window.removeEventListener('keydown', onKey)
  document.body.style.overflow = bodyOverflow
  setPageInert(false)
}
// A picture that goes away (its source became unreadable) takes the overlay with it: the page must not stay locked behind nothing.
watch(url, (now) => { if (!now) toggleExpanded(false) })
watch([expanded, live], () => live.value?.setExpanded(expanded.value), { flush: 'post' })
onBeforeUnmount(() => {
  clearTimeout(hintTimer)
  if (expanded.value) release()
})
const zoomBy = (factor: number) => live.value?.zoom(factor)
// Download saves the view as it is now: a live view is read at the click, then the link goes back to the still.
function saveView(e: MouseEvent) {
  const link = e.currentTarget as HTMLAnchorElement
  if (!live.value) return
  link.href = live.value.snapshot()
  setTimeout(() => { link.href = url.value ?? '' })
}
function turnBy(direction: 1 | -1) {
  if (live.value) live.value.turn(direction * SCENE_TURN_STEP)
  else rotate(direction)
}

// Save to workspace and the exports are offered on a canvas in an answer: the save only where the chat provides it (it needs a workspace).
const saveCanvas = props.variant === 'answer' ? inject(CANVAS_SAVE, undefined) : undefined
const saving = ref(false)
async function saveToWorkspace() {
  if (!saveCanvas || saving.value) return
  saving.value = true
  try {
    await saveCanvas({ kind: props.kind, source: props.source })
  } finally {
    saving.value = false
  }
}
const { formats, busy: exporting, run: exportAs } = useCanvasExport(toRef(props, 'kind'), toRef(props, 'source'), url)

// Pin is offered only where the chat provides it, and only on a canvas in an answer. It reads Pinned only once the pin has succeeded.
const pinCanvas = props.variant === 'answer' ? inject(CANVAS_PIN, undefined) : undefined
const pinning = ref(false)
const pinned = ref(false)
async function pin() {
  if (!pinCanvas || pinning.value || pinned.value) return
  pinning.value = true
  try {
    pinned.value = await pinCanvas({ kind: props.kind, source: props.source })
  } finally {
    pinning.value = false
  }
}
</script>

<template>
  <figure :class="['canvas-view not-prose', `canvas-view--${variant}`]" :data-kind="kind" data-test="canvas-view">
    <Teleport v-if="url" to="body" :disabled="!expanded">
      <div :class="['canvas-stage', { 'canvas-stage--scene': kind === 'scene', 'canvas-stage--expanded': expanded }]" :role="expanded ? 'dialog' : undefined" :aria-modal="expanded ? 'true' : undefined" :aria-label="expanded ? SCENE_EXPANDED_LABEL : undefined" data-test="canvas-stage">
        <div ref="frame" :class="['canvas-frame', { 'canvas-frame--scene': kind === 'scene', 'canvas-frame--live': live }]" :role="kind === 'scene' ? 'img' : undefined" :aria-label="kind === 'scene' ? SCENE_DRAG_HINT : undefined" data-test="canvas-frame">
          <img :src="url" :alt="label" :class="['canvas-img', { invisible: live }]" decoding="async" draggable="false" />
        </div>
        <!-- Beside the frame, not in it: the frame is an image to a screen reader, which would hide the buttons. Expand and Reset are always there;
             zoom and turn show on hover (or focus) where there is a pointer, and in the expanded view, since a phone zooms by pinching. -->
        <div v-if="kind === 'scene'" class="canvas-controls" data-test="canvas-controls">
          <BaseButton class="canvas-btn canvas-extra" variant="secondary" size="sm" :label="SCENE_TURN_LEFT" :aria-label="SCENE_TURN_LEFT" @click="turnBy(-1)">◀</BaseButton>
          <BaseButton class="canvas-btn canvas-extra" variant="secondary" size="sm" :label="SCENE_TURN_RIGHT" :aria-label="SCENE_TURN_RIGHT" @click="turnBy(1)">▶</BaseButton>
          <template v-if="live">
            <BaseButton class="canvas-btn canvas-extra" variant="secondary" size="sm" :label="SCENE_ZOOM_OUT" :aria-label="SCENE_ZOOM_OUT" data-test="canvas-zoom-out" @click="zoomBy(1 / SCENE_ZOOM_STEP)">−</BaseButton>
            <BaseButton class="canvas-btn canvas-extra" variant="secondary" size="sm" :label="SCENE_ZOOM_IN" :aria-label="SCENE_ZOOM_IN" data-test="canvas-zoom-in" @click="zoomBy(SCENE_ZOOM_STEP)">+</BaseButton>
            <BaseButton class="canvas-btn" variant="secondary" size="sm" :label="SCENE_RESET" :aria-label="SCENE_RESET" data-test="canvas-reset" @click="live.reset()">⟲</BaseButton>
            <BaseButton class="canvas-btn canvas-extra" variant="secondary" size="sm" :label="SCENE_TOP" :aria-label="SCENE_TOP" data-test="canvas-top" @click="live.top()">⊤</BaseButton>
          </template>
          <BaseButton class="canvas-btn" v-if="!expanded" ref="expandButton" variant="secondary" size="sm" :label="SCENE_EXPAND" :aria-label="SCENE_EXPAND" data-test="canvas-expand" @click="toggleExpanded(true)">⤢</BaseButton>
        </div>
        <BaseButton v-if="expanded" ref="closeButton" class="canvas-btn canvas-close" variant="secondary" size="sm" :label="SCENE_CLOSE" :aria-label="SCENE_CLOSE" data-test="canvas-close" @click="toggleExpanded(false)">✕</BaseButton>
        <p v-if="hint && kind === 'scene'" class="canvas-hint" aria-hidden="true" data-test="canvas-hint">{{ SCENE_WHEEL_HINT }}</p>
      </div>
    </Teleport>
    <p v-else-if="drawing" role="status" class="m-0 py-6 text-center text-muted">{{ CANVAS_DRAWING }}</p>
    <p v-if="note" role="status" class="m-0 text-[length:var(--text-small)] text-muted" data-test="canvas-note">{{ note }}</p>
    <p v-if="problem" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="canvas-problem">{{ problem }}</p>
    <figcaption v-if="variant !== 'card'" class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <span v-if="variant === 'answer'" class="font-mono text-[length:var(--text-micro)] uppercase text-faint">{{ label }}</span>
      <a v-if="url" :href="url" :download="download" class="font-mono text-[length:var(--text-small)] text-muted hover:text-primary" data-test="canvas-download" @click="saveView">{{ CANVAS_DOWNLOAD_LABEL }}</a>
      <template v-if="variant === 'answer' && url">
        <button v-for="format in formats[kind]" :key="format" type="button" class="canvas-export" :disabled="exporting !== null" :title="canvasExportTitle(format)" :aria-label="canvasExportTitle(format)" :data-test="`canvas-export-${format}`" @click="exportAs(format)">{{ CANVAS_EXPORT_LABELS[format] }}</button>
        <BaseButton v-if="saveCanvas" variant="secondary" size="sm" :disabled="saving" :loading="saving" data-test="canvas-save" @click="saveToWorkspace">{{ CANVAS_SAVE_LABEL }}</BaseButton>
      </template>
      <BaseButton v-if="pinCanvas && url" variant="secondary" size="sm" :disabled="pinned || pinning" :loading="pinning" data-test="canvas-pin" @click="pin">
        {{ pinned ? CANVAS_PINNED_LABEL : CANVAS_PIN_LABEL }}
      </BaseButton>
    </figcaption>
    <details v-if="variant === 'answer'" class="canvas-source" :open="!!problem">
      <summary class="cursor-pointer text-[length:var(--text-small)] text-muted">{{ CANVAS_SOURCE_LABEL }}</summary>
      <pre class="canvas-pre">{{ source }}</pre>
    </details>
  </figure>
</template>

<style scoped postcss>
.canvas-view { @apply m-0 flex min-w-0 flex-col gap-1.5; }
.canvas-view--answer { @apply my-4 rounded-[var(--radius-sm)] border border-hairline bg-surface-raised p-2; }
/* A drawing assumes a white page whatever the theme: black strokes on a dark card would vanish. This is the picture's own paper, not UI chrome. */
.canvas-frame { @apply flex max-h-[32rem] min-w-0 justify-center overflow-auto rounded-[var(--radius-sm)]; background-color: white; }
/* A scene is lit and drawn on the theme's own surface (a scene that names a background brings it), is dragged to turn, and zooms with Ctrl/⌘ + wheel or a pinch.
   Inline, its WIDTH is capped, not its height: the still and the live view keep the same 1040:650 framing, so nothing jumps when the live view takes over. */
.canvas-stage { @apply relative min-w-0; }
.canvas-stage--scene { width: min(100%, calc(30rem * 1040 / 650)); @apply mx-auto; }
.canvas-frame--scene { @apply relative max-h-none touch-pan-y select-none overflow-hidden; background-color: transparent; }
.canvas-frame--live { @apply cursor-grab; }
.canvas-frame--live:active { @apply cursor-grabbing; }
.canvas-frame--scene .canvas-img { @apply w-full; aspect-ratio: 1040 / 650; }
/* Expanded: the whole window (the safe-area insets keep a phone's notch and home bar off the buttons), on an opaque surface. */
.canvas-stage--expanded { @apply fixed inset-0 z-[60] m-0 w-auto max-w-none bg-surface; padding: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left); }
.canvas-stage--expanded .canvas-frame--scene { @apply h-full w-full rounded-none; touch-action: none; }
.canvas-stage--expanded .canvas-frame--scene .canvas-img { @apply h-full object-contain; aspect-ratio: auto; }
.canvas-controls { @apply absolute bottom-2 right-2 z-[1] flex items-center gap-1; }
.canvas-stage--expanded .canvas-controls { bottom: max(0.5rem, env(safe-area-inset-bottom)); right: max(0.5rem, env(safe-area-inset-right)); }
.canvas-close { position: absolute; top: max(0.5rem, env(safe-area-inset-top)); right: max(0.5rem, env(safe-area-inset-right)); @apply z-[1]; }
.canvas-btn { @apply bg-surface/85 backdrop-blur-sm; }
/* A finger needs a 44px target; a pointer keeps the small one. */
@media (pointer: coarse) { .canvas-btn { @apply h-11 min-w-11; } }
/* Where a pointer can hover, zoom and turn show when the picture is hovered or a button has focus; where it cannot (a phone), they are not inline at all (pinch and drag do it), only when expanded. */
@media (hover: hover) {
  .canvas-stage:not(.canvas-stage--expanded) .canvas-extra { @apply opacity-0 transition-opacity duration-fast; }
  .canvas-stage:not(.canvas-stage--expanded):hover .canvas-extra, .canvas-stage:not(.canvas-stage--expanded):focus-within .canvas-extra { @apply opacity-100; }
}
@media (hover: none) { .canvas-stage:not(.canvas-stage--expanded) .canvas-extra { @apply hidden; } }
.canvas-hint { @apply pointer-events-none absolute left-1/2 top-2 m-0 -translate-x-1/2 whitespace-nowrap rounded-[var(--radius-sm)] bg-surface/90 px-2 py-1 font-mono text-[length:var(--text-small)] text-secondary; }
.canvas-img { @apply w-full; aspect-ratio: 1040 / 650; }
.canvas-img { @apply m-0 h-auto max-w-full; }
.canvas-export { @apply cursor-pointer font-mono text-[length:var(--text-small)] text-muted hover:text-primary disabled:cursor-wait disabled:opacity-60; }
@media (pointer: coarse) { .canvas-export { @apply min-h-11 px-1; } }
.canvas-source summary { @apply py-0.5; }
.canvas-pre { @apply m-0 mt-1 max-h-64 overflow-auto font-mono text-[12px] leading-[1.5] text-secondary; }
</style>
