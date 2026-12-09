<script setup lang="ts">
import { inject, ref, watch } from 'vue'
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

async function load() {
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
    <CanvasView v-else :kind="canvas.kind" :source="source" variant="card" />
  </div>
</template>
