<script setup lang="ts">
import { ref } from "vue"
import WidgetFrame from "../panels/WidgetFrame.vue"
import { loadFrameLibrary } from "../../services/lab/frameLibrary"
import { errorMessage } from "../../utils/errors"
import { LAB_AGAIN, LAB_HALT, LAB_LOADING, LAB_NOT_READ, LAB_PLAY, LAB_PLAY_NOTE, LAB_RUNS_CLOSED } from "../../constants/lab"
import BaseButton from "../common/buttons/BaseButton.vue"
import type { WidgetFault } from "../../types/widgets"

// One finished version, in the widgets' closed frame with the parts of the Lab's library it names (ADR-0188). Nothing of it is loaded or run until the owner
// presses Play, and Stop takes the frame away, which ends whatever it does.
const props = defineProps<{ code: string; title: string }>()
const emit = defineEmits<{ fault: [WidgetFault | null] }>()

const library = ref("")
const loading = ref(false)
const problem = ref("")
const frame = ref<InstanceType<typeof WidgetFrame> | null>(null)

async function play() {
  loading.value = true
  problem.value = ""
  try {
    library.value = await loadFrameLibrary(props.code)
  } catch (e) {
    problem.value = errorMessage(e, LAB_NOT_READ)
  } finally {
    loading.value = false
  }
}
function halt() {
  library.value = ""
  emit("fault", null)
}
</script>

<template>
  <div class="flex flex-col gap-2">
    <p v-if="problem" class="m-0 text-state-error" role="alert">{{ problem }}</p>
    <template v-if="library">
      <WidgetFrame ref="frame" :code="code" :title="title" :library="library" @fault="emit('fault', $event)" />
      <div class="flex flex-wrap items-center gap-2">
        <BaseButton variant="secondary" size="sm" data-test="lab-halt" @click="halt">{{ LAB_HALT }}</BaseButton>
        <BaseButton variant="secondary" size="sm" data-test="lab-again" @click="frame?.restart()">{{ LAB_AGAIN }}</BaseButton>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_RUNS_CLOSED }}</p>
      </div>
    </template>
    <div v-else class="flex min-h-[260px] flex-col items-center justify-center gap-2 rounded-[var(--radius-md)] border border-default bg-canvas p-4 text-center" data-test="lab-cover">
      <BaseButton variant="primary" :disabled="loading" data-test="lab-play" @click="play">{{ loading ? LAB_LOADING : LAB_PLAY }}</BaseButton>
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_PLAY_NOTE }}</p>
    </div>
  </div>
</template>
