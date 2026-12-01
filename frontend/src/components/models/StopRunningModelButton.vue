<script setup lang="ts">
import { ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { useConfirm } from "../../composables/ui/useConfirm"
import { useModels } from "../../composables/models/useModels"

// Stop for the local model that is loaded, wherever it is shown (the System stats panel, the LLM and host card), so the owner does not
// have to open the Models page to free the slot. A stop ends whatever run is using the model, so it asks first.
const props = defineProps<{ name: string }>()

const STOP_TITLE = "Stop the running model?"
const STOP_CONFIRM = "Stop model"
const stopMessage = (name: string) => `${name} will be unloaded. A chat or automation using it now will stop with an error; the next one loads a model again.`

const { confirm } = useConfirm()
const { stopModel } = useModels()
const stopping = ref(false)

async function stop() {
  const ok = await confirm({ title: STOP_TITLE, message: stopMessage(props.name), type: "warning", confirmText: STOP_CONFIRM })
  if (!ok) return
  stopping.value = true
  try {
    await stopModel()
  } finally {
    stopping.value = false
  }
}
</script>

<template>
  <BaseButton variant="secondary" size="sm" icon="stop" :loading="stopping" :disabled="stopping" data-test="stop-running-model" @click="stop">
    Stop<span class="sr-only">{{ " " + name }}</span>
  </BaseButton>
</template>
