<script setup lang="ts">
import { computed, inject, ref, watch } from 'vue'
import CanvasView from '../../common/display/CanvasView.vue'
import LoadingState from '../../common/feedback/LoadingState.vue'
import { DispatcherService } from '../../../services/automation/dispatcherService'
import { CANVAS_DRAWING, CANVAS_FILE_GONE } from '../../../constants/canvas'
import { DASHBOARD_CARD_VISIBLE } from '../../../constants/dashboard'
import { errorMessage } from '../../../utils/errors'
import type { DashboardCanvasRef } from '../../../types/dashboard'

// Dashboard card · a canvas pinned from the assistant. It holds a reference to a workspace file and draws that file, so an agent that
// rewrites the file updates the card. The file is read when the card is shown and again each time it comes back into view; it is
// never polled.
const props = defineProps<{ canvas: DashboardCanvasRef }>()
const source = ref('')
const loading = ref(true)
const problem = ref('')
const visible = inject(DASHBOARD_CARD_VISIBLE, ref(true))
// A picture file is drawn by the browser from the file's own address. The address changes when the card comes back into view, so a file an agent or a device
// rewrote is fetched again; it is never polled.
const isImage = computed(() => props.canvas.kind === 'image')
// A file that was read less than a minute ago is not fetched again on the way back into view (the route can serve up to 10 MB).
const RELOAD_AFTER_MS = 60_000
let loadedAt = 0
const stamp = ref(0)
const imageUrl = computed(() => `${DispatcherService.rawWorkspaceFileUrl(props.canvas.workspace, props.canvas.path)}&v=${stamp.value}`)

async function load() {
  if (isImage.value) {
    if (Date.now() - loadedAt >= RELOAD_AFTER_MS) {
      // A time, not a counter: a card built again (leaving the dashboard and coming back) must not repeat an address the browser already cached.
      stamp.value = loadedAt = Date.now()
    }
    problem.value = ''
    loading.value = false
    return
  }
  try {
    const text = await DispatcherService.readWorkspaceFile(props.canvas.workspace, props.canvas.path)
    source.value = text
    problem.value = text ? '' : CANVAS_FILE_GONE
  } catch (err) {
    problem.value = errorMessage(err, CANVAS_FILE_GONE)
  } finally {
    loading.value = false
  }
}
watch(visible, (v) => { if (v) void load() }, { immediate: true })
</script>

<template>
  <div data-test="canvas-card" class="min-w-0">
    <LoadingState v-if="loading" :label="CANVAS_DRAWING" />
    <p v-else-if="problem" role="alert" class="m-0 text-muted">{{ problem }}</p>
    <img v-else-if="canvas.kind === 'image'" :src="imageUrl" :alt="canvas.title" class="block max-h-[var(--card-room,28rem)] w-full object-contain" data-test="canvas-image" @error="problem = CANVAS_FILE_GONE" />
    <CanvasView v-else :kind="canvas.kind" :source="source" variant="card" />
  </div>
</template>
