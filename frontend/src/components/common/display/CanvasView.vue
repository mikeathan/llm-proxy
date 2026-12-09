<script setup lang="ts">
import { computed, inject, ref, toRef } from 'vue'
import BaseButton from '../buttons/BaseButton.vue'
import { useCanvasImage } from '../../../composables/canvas/useCanvasImage'
import { CANVAS_DOWNLOAD_LABEL, CANVAS_DRAWING, CANVAS_LABELS, CANVAS_PIN, CANVAS_PINNED_LABEL, CANVAS_PIN_LABEL, CANVAS_SOURCE_LABEL, SCENE_TURN_LEFT, SCENE_TURN_RIGHT } from '../../../constants/canvas'
import type { CanvasKind } from '../../../types/canvas'

// One canvas: a diagram, an SVG picture or a 3D scene a model wrote (or a workspace file holds), drawn as an image. Nothing the
// model wrote is put in the page as markup. When it cannot be drawn the reason is said and the source stays readable as text.
// It is drawn three ways: in an answer (framed, with its source, and Pin when the chat offers it), as a dashboard card or in a file preview
// (the picture alone: the card's arrow and the file's Edit switch already lead to the source).
const props = withDefaults(defineProps<{ kind: CanvasKind; source: string; variant?: 'answer' | 'card' | 'preview' }>(), { variant: 'answer' })

const { url, problem, note, drawing, rotate } = useCanvasImage(toRef(props, 'kind'), toRef(props, 'source'))
const label = computed(() => CANVAS_LABELS[props.kind])
const download = computed(() => `${props.kind}.${props.kind === 'scene' ? 'png' : 'svg'}`)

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
    <div v-if="url" class="canvas-frame">
      <img :src="url" :alt="label" class="canvas-img" decoding="async" />
    </div>
    <p v-else-if="drawing" role="status" class="m-0 py-6 text-center text-muted">{{ CANVAS_DRAWING }}</p>
    <p v-if="note" role="status" class="m-0 text-[length:var(--text-small)] text-muted" data-test="canvas-note">{{ note }}</p>
    <p v-if="problem" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="canvas-problem">{{ problem }}</p>
    <figcaption v-if="variant !== 'card' || (kind === 'scene' && url)" class="flex flex-wrap items-center gap-2">
      <span v-if="variant === 'answer'" class="font-mono text-[length:var(--text-micro)] uppercase text-faint">{{ label }}</span>
      <template v-if="kind === 'scene' && url">
        <BaseButton variant="ghost" size="sm" :label="SCENE_TURN_LEFT" @click="rotate(-1)">◀</BaseButton>
        <BaseButton variant="ghost" size="sm" :label="SCENE_TURN_RIGHT" @click="rotate(1)">▶</BaseButton>
      </template>
      <a v-if="url && variant !== 'card'" :href="url" :download="download" class="font-mono text-[length:var(--text-small)] text-muted hover:text-primary" data-test="canvas-download">{{ CANVAS_DOWNLOAD_LABEL }}</a>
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
.canvas-img { @apply m-0 h-auto max-w-full; }
.canvas-pre { @apply m-0 mt-2 max-h-64 overflow-auto font-mono text-[12px] leading-[1.5] text-secondary; }
</style>
