<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import CanvasView from '../../common/display/CanvasView.vue'
import SegmentedControl from '../../common/forms/SegmentedControl.vue'
import { DispatcherService } from '../../../services/automation/dispatcherService'
import BaseButton from '../../common/buttons/BaseButton.vue'
import { usePinCanvas } from '../../../composables/canvas/usePinCanvas'
import { CANVAS_PINNED_LABEL, CANVAS_PIN_LABEL } from '../../../constants/canvas'
import { canvasKindOfFile, isPinnableImageFile, isRasterImageFile } from '../../../utils/canvas/canvasBlocks'
import type { ChoiceOption } from '../../../types/ui'

// The file editor surface: a plain monospace text area. The owning panel shows
// the file name, the unsaved state and Save; Ctrl/Cmd+S saves from here too.
// An image file is shown as a picture (there is nothing to edit); an SVG, a Mermaid diagram or a 3D scene file
// opens as its picture, with the text one switch away, and the picture follows what is typed, saved or not.

const props = defineProps<{
  workspace: string
  filename: string
  content: string
  loading: boolean
}>()

const emit = defineEmits<{
  (e: 'update:content', value: string): void
  (e: 'save'): void
}>()

const SAVE_KEY = 's'
const PREVIEW = 'preview'
const EDIT = 'edit'
const VIEW_LABEL = 'File view'
const VIEWS: ChoiceOption[] = [{ value: PREVIEW, label: 'Preview' }, { value: EDIT, label: 'Edit' }]

const isRaster = computed(() => isRasterImageFile(props.filename))
const kind = computed(() => canvasKindOfFile(props.filename))
const rasterUrl = computed(() => (isRaster.value ? DispatcherService.rawWorkspaceFileUrl(props.workspace, props.filename) : ''))
// A picture file can be pinned to Home as it is: the card keeps the file's reference, so a file that is rewritten updates the card.
const canPin = computed(() => isPinnableImageFile(props.filename))
const pinned = ref(false)
const pinning = ref(false)
const pinner = usePinCanvas(() => props.workspace)
watch(() => props.filename, () => { pinned.value = false })
async function pinPicture() {
  if (pinning.value || pinned.value) return
  pinning.value = true
  pinned.value = await pinner.pinImage(props.workspace, props.filename)
  pinning.value = false
}
const view = ref(PREVIEW)
// A file opened is looked at first; the text is one switch away.
watch(() => props.filename, () => { view.value = PREVIEW })
const showPicture = computed(() => !!kind.value && view.value === PREVIEW)
const failed = ref(false)
watch(rasterUrl, () => { failed.value = false })

function onKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === SAVE_KEY) {
    event.preventDefault()
    emit('save')
  }
}
</script>

<template>
  <div class="relative flex min-h-0 flex-1 flex-col">
    <div v-if="props.loading" role="status" class="absolute inset-0 z-[1] flex items-center justify-center bg-surface/80">
      <span class="font-mono text-[length:var(--text-small)] text-muted">loading…</span>
    </div>
    <div v-if="isRaster" class="flex min-h-[50vh] flex-1 flex-col items-center justify-center gap-3 overflow-auto bg-canvas p-4" data-test="image-viewer">
      <BaseButton v-if="canPin" variant="secondary" size="sm" :disabled="pinned || pinning" :loading="pinning" data-test="image-pin" @click="pinPicture">{{ pinned ? CANVAS_PINNED_LABEL : CANVAS_PIN_LABEL }}</BaseButton>
      <p v-if="failed" role="alert" class="m-0 text-muted">This image could not be shown.</p>
      <img v-else :src="rasterUrl" :alt="props.filename" class="h-auto max-w-full" @error="failed = true" />
    </div>
    <template v-else>
      <div v-if="kind" class="flex items-center border-b border-hairline px-3 py-1.5">
        <SegmentedControl v-model="view" :options="VIEWS" :label="VIEW_LABEL" variant="compact" />
      </div>
      <div v-if="showPicture" class="min-h-[50vh] flex-1 overflow-auto bg-canvas p-4" data-test="canvas-preview">
        <CanvasView :kind="kind!" :source="props.content" variant="preview" />
      </div>
      <textarea
        v-else
        :value="props.content"
        :aria-label="`Contents of ${props.filename}`"
        spellcheck="false"
        class="min-h-[50vh] flex-1 resize-none bg-canvas p-4 font-mono text-[length:var(--text-small)] leading-[1.7] text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset"
        @input="emit('update:content', ($event.target as HTMLTextAreaElement).value)"
        @keydown="onKeydown"
      ></textarea>
    </template>
  </div>
</template>
