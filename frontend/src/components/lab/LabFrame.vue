<script setup lang="ts">
import { onMounted, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import WidgetFrame from "../panels/WidgetFrame.vue"
import LabPlayer from "./LabPlayer.vue"
import { usePlayer } from "../../composables/lab/usePlayer"
import { loadFrameLibrary } from "../../services/lab/frameLibrary"
import { errorMessage } from "../../utils/errors"
import { LAB_AGAIN, LAB_LOADING, LAB_NOT_READ, LAB_RUNS_CLOSED } from "../../constants/lab"
import type { LabClock } from "../../types/lab"
import type { WidgetFault } from "../../types/widgets"

// One finished version, in the widgets' closed frame with the parts of the Lab's library it needs (ADR-0188). It opens on its first picture and stands still
// until the owner presses Play. One that does not move by itself, or is code with a Start of its own, has no player and only starts again.
const props = defineProps<{ code: string; title: string }>()
const emit = defineEmits<{ fault: [WidgetFault | null] }>()

const library = ref("")
const problem = ref("")
const frame = ref<InstanceType<typeof WidgetFrame> | null>(null)
const box = ref<HTMLElement | null>(null)
/** A frame made afresh has no height at first: the page below it stays where it is. */
const keep = ref(0)
const player = usePlayer(() => frame.value && { order: frame.value.order, restart })
const { clock, speed, furthest, span } = player
/** Whether there is a player, as the last frame that spoke said: it does not go away while the frame is made afresh. */
const moves = ref(false)

function restart() {
  keep.value = box.value?.offsetHeight ?? 0
  frame.value?.restart()
}
function heard(said: LabClock) {
  if (said.fresh) moves.value = said.moves
  keep.value = 0
  player.heard(said)
}
onMounted(async () => {
  try {
    library.value = await loadFrameLibrary(props.code)
  } catch (e) {
    problem.value = errorMessage(e, LAB_NOT_READ)
  }
})
</script>

<template>
  <div class="flex flex-col gap-2" data-test="lab-frame">
    <p v-if="problem" class="m-0 text-state-error" role="alert">{{ problem }}</p>
    <LoadingState v-else-if="!library" :label="LAB_LOADING" />
    <template v-else>
      <div ref="box" :style="keep ? { minHeight: `${keep}px` } : undefined">
        <WidgetFrame ref="frame" :code="code" :title="title" :library="library" @fault="emit('fault', $event)" @clock="heard">
          <template v-if="moves" #player>
            <LabPlayer
              :time="clock?.time ?? 0" :furthest="furthest" :span="span" :playing="!!clock?.playing" :seeking="!clock || clock.seeking" :speed="speed"
              @toggle="player.toggle" @again="player.again" @seek="player.goTo" @speed="player.setSpeed"
            />
          </template>
        </WidgetFrame>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <BaseButton v-if="!moves" variant="secondary" size="sm" icon="refresh" data-test="lab-restart" @click="restart">{{ LAB_AGAIN }}</BaseButton>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ LAB_RUNS_CLOSED }}</p>
      </div>
    </template>
  </div>
</template>
