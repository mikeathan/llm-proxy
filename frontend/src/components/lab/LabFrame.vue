<script setup lang="ts">
import { onMounted, ref } from "vue"
import WidgetFrame from "../panels/WidgetFrame.vue"
import { loadFrameLibrary } from "../../services/lab/frameLibrary"
import { errorMessage } from "../../utils/errors"
import { LAB_AGAIN, LAB_NOT_READ, LAB_RUNS_CLOSED } from "../../constants/lab"
import BaseButton from "../common/buttons/BaseButton.vue"
import type { WidgetFault } from "../../types/widgets"

// One finished version, running in the widgets' closed frame with the Lab's library handed to it first (ADR-0188).
defineProps<{ code: string; title: string }>()
const emit = defineEmits<{ fault: [WidgetFault | null] }>()

const library = ref("")
const problem = ref("")
const frame = ref<InstanceType<typeof WidgetFrame> | null>(null)
onMounted(async () => {
  try {
    library.value = await loadFrameLibrary()
  } catch (e) {
    problem.value = errorMessage(e, LAB_NOT_READ)
  }
})
</script>

<template>
  <div class="flex flex-col gap-2">
    <p v-if="problem" class="m-0 text-state-error" role="alert">{{ problem }}</p>
    <template v-else-if="library">
      <WidgetFrame ref="frame" :code="code" :title="title" :library="library" @fault="emit('fault', $event)" />
      <div class="flex flex-wrap items-center gap-2">
        <BaseButton variant="secondary" size="sm" data-test="lab-again" @click="frame?.restart()">{{ LAB_AGAIN }}</BaseButton>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_RUNS_CLOSED }}</p>
      </div>
    </template>
  </div>
</template>
