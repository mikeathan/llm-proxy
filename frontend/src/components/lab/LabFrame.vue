<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import WidgetFrame from "../panels/WidgetFrame.vue"
import LabInputs from "./LabInputs.vue"
import LabPlayer from "./LabPlayer.vue"
import { useLabPicture } from "../../composables/lab/useLabPicture"
import { usePictureMost } from "../../composables/lab/usePictureMost"
import { usePlayer } from "../../composables/lab/usePlayer"
import { useSpaceToPlay } from "../../composables/lab/useSpaceToPlay"
import { useResponsiveLayout } from "../../composables/ui/useResponsiveLayout"
import { hasStage, keepsOwnTime } from "../../domain/labCode"
import { loadFrameLibrary } from "../../services/lab/frameLibrary"
import { loadCity } from "../../services/lab/cityMap"
import { errorMessage } from "../../utils/errors"
import { MAP_CREDITS } from "../../constants/places"
import { CITY_OF, LAB_AGAIN, LAB_LOADING, LAB_NOT_READ, LAB_PICTURE_AFTER_MS, LAB_PLAYER_ROOM, LAB_REVEAL_MOST_MS, LAB_REVEAL_MS, LAB_WIDE_FROM } from "../../constants/lab"
import type { LabClock } from "../../types/lab"
import type { LabFrameMessage, LabInput } from "../../types/lab/frame"
import type { CityFound } from "../../types/lab/city"
import type { WidgetFault } from "../../types/widgets"

// One finished version, in the widgets' closed frame with the parts of the Lab's library it needs (ADR-0188). It opens on its first picture and stands still
// until the owner presses Play. One that does not move by itself, or is code with a Start of its own, has no player and only starts again.
// `seed` shapes its land, city and life wherever its code says none.
// `pictured` says that the list has a picture of it; one that has none hands its first picture over by itself, once. `keys` says that Space plays and pauses it.
// `explains`: it is an explanation, whose marks are what it shows, and no scene that is seen as it would be.
const props = defineProps<{ code: string; title: string; pictured?: boolean; keys?: boolean; seed?: number; explains?: boolean }>()
const emit = defineEmits<{ fault: [WidgetFault | null]; picture: [Blob] }>()

const library = ref("")
/** What the frame runs first. Joined once: it is megabytes long, and the player redraws all the time. */
const runs = computed(() => (props.seed === undefined ? library.value : `globalThis.labSeed = ${props.seed};\n${library.value}`))
/** The map of the place its city is to be, looked up here since the frame can ask for nothing (ADR-0192). */
const city = shallowRef<CityFound | null>(null)
const problem = ref("")
const frame = ref<InstanceType<typeof WidgetFrame> | null>(null)
const box = ref<HTMLElement | null>(null)
/** A frame made afresh has no height at first: the page below it stays where it is. */
const keep = ref(0)
const player = usePlayer(() => frame.value && { order: frame.value.order, restart })
const { clock, speed, furthest, span } = player
/** Whether there is a player, as the last frame that spoke said: it does not go away while the frame is made afresh. */
const moves = ref(false)
/** The inputs the experiment says it has (ADR-0200). */
const inputs = ref<LabInput[]>([])
/** Whether the experiment would move the camera, and whether the owner lets it. */
const moving = ref(false)
const follow = ref(false)
/** Whether the experiment draws marks over its scene, and whether they are shown. */
const marked = ref(false)
const marks = ref(props.explains)
/** What the experiment writes of itself, shown under the controls and as text. */
const notes = ref<string[]>([])
/** What a grown picture hid of the experiment's own words and figures (lab/page/phoneRoom.ts). */
const figures = ref<string[]>([])
const hasInputs = computed(() => !!inputs.value.length || moving.value || marked.value)
const beside = ref<InstanceType<typeof LabInputs> | null>(null)
const playerBar = ref<InstanceType<typeof LabPlayer> | null>(null)
/** Whether the inputs are shown where they can be put away: over the picture, or on a phone. */
const unfolded = ref(false)
const stageful = computed(() => hasStage(props.code))
/** Whether the frame has told its time, and with it whether it moves. */
const spoke = ref(false)
const { most, grow, wide } = usePictureMost(() => [beside.value?.$el, playerBar.value?.$el], () => `${inputs.value.length} ${moving.value} ${marked.value} ${unfolded.value} ${spoke.value}`, () => stageful.value && !spoke.value)
// A stage is given its room before it is there and shown once it has its size: nothing of the picture or the page moves in front of the owner.
const room = computed(() => (stageful.value && grow.value && most.value ? most.value + (moves.value || !spoke.value ? LAB_PLAYER_ROOM : 0) : 0))
const revealed = ref(false)
const shown = computed(() => revealed.value || !stageful.value)
let reveal: ReturnType<typeof setTimeout> | undefined
function revealAfter(ms: number) {
  clearTimeout(reveal)
  reveal = setTimeout(() => (revealed.value = true), ms)
}
/** Shows the picture once its experiment speaks, or at the latest a while after; one without the page's clock never says a thing of its time. */
function awaitPicture() {
  spoke.value ||= keepsOwnTime(props.code)
  revealAfter(keepsOwnTime(props.code) ? LAB_REVEAL_MS : LAB_REVEAL_MOST_MS)
}
function faulted(found: WidgetFault | null) {
  if (found) revealed.value = true
  emit("fault", found)
}
const { isMobile } = useResponsiveLayout()
useSpaceToPlay(player.toggle, () => !!props.keys && moves.value)

function restart() {
  keep.value = box.value?.offsetHeight ?? 0
  revealed.value = false
  awaitPicture()
  frame.value?.restart()
}
function heard(said: LabClock) {
  if (said.fresh) {
    moves.value = said.moves
    if (follow.value) letFollow(true)
    if (marks.value) showMarks(true)
    spoke.value = true
    revealAfter(LAB_REVEAL_MS)
    if (!props.pictured && !first) first = setTimeout(sendFirst, LAB_PICTURE_AFTER_MS)
  }
  keep.value = 0
  player.heard(said)
}
const picture = useLabPicture((message) => frame.value?.tell(message))
let first: ReturnType<typeof setTimeout> | undefined
// On a wide screen the picture is as high as the window leaves it with the experiment's name at the top. What stands over the name (the page's own header and
// tabs) is scrolled off as the room for the picture is made, so that all of the picture and its player are in view.
function comeIntoView() {
  // Not from under the hand of one who is writing the next change.
  if (document.activeElement?.matches("input, textarea")) return
  if (stageful.value && window.innerWidth >= LAB_WIDE_FROM) box.value?.closest("[data-lab-top]")?.scrollIntoView({ block: "start" })
}
async function sendFirst() {
  const taken = await picture.take("list")
  if (taken) emit("picture", taken)
}
onBeforeUnmount(() => {
  clearTimeout(first)
  clearTimeout(reveal)
})
defineExpose({ take: picture.take })
function said(message: LabFrameMessage) {
  if (message.type === "inputs") inputs.value = message.inputs
  else if (message.type === "notes") notes.value = message.notes
  else if (message.type === "figures") figures.value = message.lines
  else if (message.type === "camera") moving.value = true
  else if (message.type === "marks") marked.value = true
  else picture.heard(message.ask, message.url)
}
function letFollow(on: boolean) {
  follow.value = on
  frame.value?.tell({ type: "lab-camera", follow: on })
}
function showMarks(on: boolean) {
  marks.value = on
  frame.value?.tell({ type: "lab-marks", show: on })
}
/** Shown moved at once: the experiment tells its values back a picture later. */
function setInput(id: string, value: number | string | boolean) {
  inputs.value = inputs.value.map((i) => (i.id === id ? { ...i, value } : i))
  frame.value?.tell({ type: "lab-input", id, value })
}
onMounted(async () => {
  // Scrolled to as soon as the room is there, which is before the library is.
  void nextTick().then(comeIntoView)
  try {
    const [text, found] = await Promise.all([loadFrameLibrary(props.code), loadCity(props.code)])
    city.value = found
    library.value = text
    awaitPicture()
  } catch (e) {
    problem.value = errorMessage(e, LAB_NOT_READ)
  }
})
</script>

<template>
  <div class="flex flex-col gap-2" data-test="lab-frame">
    <p v-if="problem" class="m-0 text-state-error" role="alert">{{ problem }}</p>
    <div v-else ref="box" class="relative" :style="keep || room ? { minHeight: `${Math.max(keep, room)}px` } : undefined">
      <LoadingState v-if="!library || !shown" :label="LAB_LOADING" :class="library ? 'absolute inset-x-0 top-1/3' : ''" />
      <WidgetFrame v-if="library" ref="frame" :class="shown ? '' : 'opacity-0'" :code="code" :title="title" :library="runs" :fills="hasStage(code)" :city="city?.plan ?? null" :most="most" :grow="grow" :wide="wide" @lab="said" @fault="faulted" @clock="heard">
          <template v-if="hasInputs" #beside="{ full }">
            <LabInputs ref="beside" :inputs="inputs" :camera="moving ? follow : undefined" @camera="letFollow" :marks="marked ? marks : undefined" @marks="showMarks" :full="full" :shown="unfolded" :in-player="moves" @fold="unfolded = $event" @set="setInput" @press="frame?.tell({ type: 'lab-input', id: $event })" @reset="frame?.tell({ type: 'lab-inputs-reset' })" />
          </template>
          <template v-if="moves" #player="{ canFill, fill, full }">
            <LabPlayer
              ref="playerBar"
              :time="clock?.time ?? 0" :furthest="furthest" :span="span" :playing="!!clock?.playing" :seeking="!clock || clock.seeking" :speed="speed" :can-fill="canFill" :full="full" :has-inputs="hasInputs" :inputs-over="full || !isMobile" :inputs-shown="unfolded" @inputs="unfolded = !unfolded"
              @toggle="player.toggle" @again="player.again" @seek="player.goTo" @speed="player.setSpeed" @fill="fill"
            />
          </template>
      </WidgetFrame>
    </div>
    <template v-if="library">
      <p v-for="(note, i) in notes" :key="i" class="m-0 break-words text-[length:var(--text-small)] text-secondary max-sm:hidden" data-test="lab-note">{{ note }}</p>
      <div v-if="figures.length" class="flex min-w-0 flex-col gap-1 text-[length:var(--text-small)] text-secondary max-sm:hidden" data-test="lab-figures">
        <p v-for="(line, i) in figures" :key="i" class="m-0 break-words">{{ line }}</p>
      </div>
      <p v-if="city" class="m-0 break-words text-[length:var(--text-small)] text-secondary" data-test="lab-city">
        {{ city.plan ? CITY_OF(city.label) : city.note }}
        <template v-if="city.plan"><a v-for="c in MAP_CREDITS" :key="c.href" :href="c.href" target="_blank" rel="noopener noreferrer" class="mr-2 underline">{{ c.label }}</a></template>
      </p>
      <BaseButton v-if="!moves" variant="ghost" size="sm" icon="refresh" class-name="self-start" data-test="lab-restart" @click="restart">{{ LAB_AGAIN }}</BaseButton>
    </template>
  </div>
</template>
