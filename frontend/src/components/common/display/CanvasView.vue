<script setup lang="ts">
import { computed, inject, ref, toRef } from 'vue'
import BaseButton from '../buttons/BaseButton.vue'
import { useCanvasImage } from '../../../composables/canvas/useCanvasImage'
import { useLiveScene } from '../../../composables/canvas/useLiveScene'
import { CANVAS_DOWNLOAD_LABEL, CANVAS_DRAWING, CANVAS_LABELS, CANVAS_PIN, CANVAS_PINNED_LABEL, CANVAS_PIN_LABEL, CANVAS_SOURCE_LABEL, SCENE_DRAG_HINT, SCENE_TURN_LEFT, SCENE_TURN_RIGHT, SCENE_TURN_STEP } from '../../../constants/canvas'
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
const { live } = useLiveScene(frame, toRef(props, 'kind'), toRef(props, 'source'))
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
    <div v-if="url" ref="frame" :class="['canvas-frame', { 'canvas-frame--scene': kind === 'scene', 'canvas-frame--live': live }]" :role="kind === 'scene' ? 'img' : undefined" :aria-label="kind === 'scene' ? SCENE_DRAG_HINT : undefined" data-test="canvas-frame">
      <img :src="url" :alt="label" :class="['canvas-img', { invisible: live }]" decoding="async" draggable="false" />
    </div>
    <p v-else-if="drawing" role="status" class="m-0 py-6 text-center text-muted">{{ CANVAS_DRAWING }}</p>
    <p v-if="note" role="status" class="m-0 text-[length:var(--text-small)] text-muted" data-test="canvas-note">{{ note }}</p>
    <p v-if="problem" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="canvas-problem">{{ problem }}</p>
    <figcaption v-if="variant !== 'card' || (kind === 'scene' && url)" class="flex flex-wrap items-center gap-2">
      <span v-if="variant === 'answer'" class="font-mono text-[length:var(--text-micro)] uppercase text-faint">{{ label }}</span>
      <template v-if="kind === 'scene' && url">
        <BaseButton variant="ghost" size="sm" :label="SCENE_TURN_LEFT" :aria-label="SCENE_TURN_LEFT" @click="turnBy(-1)">◀</BaseButton>
        <BaseButton variant="ghost" size="sm" :label="SCENE_TURN_RIGHT" :aria-label="SCENE_TURN_RIGHT" @click="turnBy(1)">▶</BaseButton>
      </template>
      <a v-if="url && variant !== 'card'" :href="url" :download="download" class="font-mono text-[length:var(--text-small)] text-muted hover:text-primary" data-test="canvas-download" @click="saveView">{{ CANVAS_DOWNLOAD_LABEL }}</a>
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
.canvas-view { @apply m-0 flex min-w-0 flex-col gap-2; }
.canvas-view--answer { @apply my-4 rounded-[var(--radius-sm)] border border-hairline bg-surface-raised p-3; }
/* A drawing assumes a white page whatever the theme: black strokes on a dark card would vanish. This is the picture's own paper, not UI chrome. */
.canvas-frame { @apply flex max-h-[32rem] min-w-0 justify-center overflow-auto rounded-[var(--radius-sm)]; background-color: white; }
/* A scene is lit and drawn on the theme's own surface (a scene that names a background brings it), fills the width of its card and is dragged to turn. */
.canvas-frame--scene { @apply relative max-h-none touch-pan-y select-none overflow-hidden; background-color: transparent; }
.canvas-frame--live { @apply cursor-grab; }
.canvas-frame--live:active { @apply cursor-grabbing; }
.canvas-frame--scene .canvas-img { @apply w-full; aspect-ratio: 1040 / 650; }
.canvas-img { @apply m-0 h-auto max-w-full; }
.canvas-pre { @apply m-0 mt-2 max-h-64 overflow-auto font-mono text-[12px] leading-[1.5] text-secondary; }
</style>
