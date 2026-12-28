<script setup lang="ts">
import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, toRaw, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { API_ENDPOINTS } from "../../constants/api"
import { LAB_MAX_HEIGHT, LAB_START_MS } from "../../constants/lab"
import { FRAME_WORDS, WIDGET_FULL, WIDGET_FULL_LEAVE, WIDGET_RELOAD_MS, WIDGET_START_HEIGHT, WIDGET_START_AGAIN, WIDGET_START_MS, WIDGET_UNCHECKED, WIDGET_WITHHELD } from "../../constants/widgets"
import { parseLabMessage } from "../../domain/labMessages"
import { parseFrameMessage, widgetReadings, widgetTheme } from "../../domain/widgets"
import { frameVerdict } from "../../services/agents/widgetProbe"
import type { LabClock, LabPlayerOrder } from "../../types/lab"
import type { LabFrameMessage, LabPageMessage } from "../../types/labFrame"
import type { CityPlan } from "../../types/labCity"
import type { PieceView } from "../../types/panels"
import type { FrameVerdict, WidgetFault, WidgetLookFault } from "../../types/widgets"
import { useFullScreen } from "../../composables/ui/useFullScreen"
import { useTheme } from "../../composables/ui/useTheme"

// Runs one widget (ADR-0159). The code was written by a model, so it never touches this page: it runs in the server's frame page, whose headers give it no
// origin, no network and no storage, and `sandbox` here says the same again (scripts and nothing else; never add allow-same-origin). The frame is told the
// code and the colours; it can say that it is ready, how tall it is, that something failed, and what is wrong with its look, and nothing it says is used for more than that. A frame
// that loads a second time was moved in the document (a card dragged, a kept page shown again: the browser loads it afresh) or has gone somewhere else. The
// first time it is started again; again at once, it is taken away. The headers are what keep a widget in, not this.
// What a widget is given of the owner's is the readings it was saved with (ADR-0160), and this is the one place that sends them: after the code, one way, and
// only once this browser was seen to keep the frame closed (widgetProbe). Until that is known nothing is sent; if it is not so, every reading is missing, unless
// the owner allowed this widget its readings in this browser (`allowed`, WidgetAllow). A browser that could not be checked is never taken for an allowed one.
// `memory` is what this widget asked to be kept the last time (ADR-0161), as it wrote it; what it asks now goes out as an event. A widget with readings has neither.
// With `sample` the readings are ones this page made up (domain/widgetSamples): there is nothing to keep in, so any browser shows them.
// `library` is a script of this page's own that the frame runs before the code (the Lab's, ADR-0188): never anything a server answered. A widget has none.
// `city` is the map of the place an experiment names (ADR-0192): numbers that are handed over as they are, before the code and never as a part of it.
// `clock` is how far the time of an experiment has got, which its player shows (components/lab/LabPlayer.vue).
// `fills` says that its picture can be of any size (it has a stage), so that on the full screen it gets all of that; what else it says of itself (its inputs, its
// picture: domain/labMessages) goes out as it is, built anew from what is known.
// `most` is how high the picture of an experiment may be in this page, for its inputs to be in view with it; with `grow` it may be higher than it asked for.
// With `look` the frame also measures what is drawn and says what is wrong with it: for a widget that can still be changed, so a saved one does no such work.
const props = defineProps<{ code: string; title: string; readings?: PieceView[]; allowed?: boolean; sample?: boolean; look?: boolean; memory?: string; library?: string; fills?: boolean; city?: CityPlan | null; most?: number; grow?: boolean }>()
const emit = defineEmits<{ memory: [text: string]; fault: [WidgetFault | null]; looks: [WidgetLookFault[]]; clock: [LabClock]; lab: [LabFrameMessage] }>()

const words = computed(() => (props.library ? FRAME_WORDS.experiment : FRAME_WORDS.widget))
const frame = ref<HTMLIFrameElement | null>(null)
const run = ref(0)
const height = ref(0)
const problem = ref("")
const stopped = ref("")
const verdict = ref<FrameVerdict | null>(null)
const { current } = useTheme()
let loads = 0
let restarted = -Infinity
let told = false
let timer: ReturnType<typeof setTimeout> | undefined

const shown = computed(() => height.value > 0)
const root = ref<HTMLElement | null>(null)
const stage = ref<HTMLElement | null>(null)
const { possible, full, fills: filling, width, tall, scale, enter, leave } = useFullScreen(root, stage, height, () => (!props.library ? "card" : props.fills ? "room" : "page"))
const canFill = computed(() => possible && shown.value && !full.value)
/** What stands beside the picture goes under it where there is no room for both. */
const beside = "flex-col gap-2 min-[1400px]:flex-row min-[1400px]:gap-3"
const boxStyle = computed(() => (full.value ? { width: `${width.value * scale.value}px`, height: `${tall.value * scale.value}px` } : {}))
const frameStyle = computed(() => ({
  height: `${shown.value ? tall.value : WIDGET_START_HEIGHT}px`,
  ...(full.value ? { width: `${width.value}px`, transform: `scale(${scale.value})`, transformOrigin: "0 0" } : {}),
}))

function send(message: object) {
  // The frame has no origin to name, so "*" is the only target; the window is the frame's own.
  frame.value?.contentWindow?.postMessage(message, "*")
}
const gives = computed(() => props.sample || verdict.value === "closed" || (verdict.value === "open" && !!props.allowed))
const withheld = computed(() => (!props.readings?.length || gives.value || !verdict.value ? "" : verdict.value === "open" ? WIDGET_WITHHELD : WIDGET_UNCHECKED))
function give() {
  if (told && (props.sample || verdict.value) && props.readings?.length) send({ type: "widget-readings", readings: widgetReadings(props.readings, !gives.value) })
}
async function check() {
  if (!props.sample && props.readings?.length && (!verdict.value || verdict.value === "unknown")) verdict.value = await frameVerdict()
}
const theme = () => widgetTheme(frame.value!, current.value.scheme)

function onMessage(e: MessageEvent) {
  if (!frame.value || e.source !== frame.value.contentWindow) return
  const own = props.library ? parseLabMessage(e.data) : null
  if (own) return emit("lab", own)
  const said = parseFrameMessage(e.data, props.library ? LAB_MAX_HEIGHT : undefined)
  if (said?.type === "ready" && !told) {
    told = true
    send({ type: "widget-show", code: props.code, theme: theme(), ...(props.look ? { look: true } : {}), ...(props.library ? { library: props.library } : {}), ...(props.library && props.city ? { city: toRaw(props.city) } : {}), ...(props.memory && !props.readings?.length ? { memory: props.memory } : {}) })
    give()
    if (filling.value || props.most) tellRoom()
  } else if (said?.type === "height") {
    height.value = said.height
    clearTimeout(timer)
  } else if (said?.type === "memory" && !props.readings?.length) {
    emit("memory", said.text)
  } else if (said?.type === "look" && props.look) {
    emit("looks", said.faults)
  } else if (said?.type === "clock" && props.library) {
    emit("clock", said.clock)
  } else if (said?.type === "error" && !problem.value) {
    problem.value = said.text
    emit("fault", said.at)
  }
}

function onLoad(e: Event) {
  if (e.target !== frame.value || ++loads < 2) return
  if (performance.now() - restarted < WIDGET_RELOAD_MS) return stop(words.value.left)
  restarted = performance.now()
  start()
}
function stop(why: string) {
  clearTimeout(timer)
  stopped.value = why
}
function waitForIt() {
  clearTimeout(timer)
  timer = setTimeout(() => stop(words.value.silent), props.library ? LAB_START_MS : WIDGET_START_MS)
}
function start() {
  loads = 0
  told = false
  height.value = 0
  problem.value = stopped.value = ""
  emit("fault", null)
  emit("looks", [])
  run.value++
  waitForIt()
}
function again() {
  restarted = -Infinity
  start()
}

watch(() => props.code, again)
watch([() => props.readings, () => props.sample], () => { give(); void check() }, { immediate: true })
watch([verdict, gives], give)
/** How much room the picture has, for one that can be of any size; null when it has its own again. */
const tellRoom = () => { if (told && props.library) send({ type: "lab-room", height: filling.value ? tall.value : null, ...(props.most ? { most: props.most, ...(props.grow ? { grow: true } : {}) } : {}) } satisfies LabPageMessage) }
watch([() => props.most, () => props.grow], tellRoom)
watch([filling, tall], (_now, [was]) => { if (filling.value || was) tellRoom() }, { flush: "post" })
watch([current, full], () => { if (told && frame.value) send({ type: "widget-theme", theme: theme() }) }, { flush: "post" })
onMounted(() => {
  window.addEventListener("message", onMessage)
  start()
})
// A kept page takes the frame out of the document, where a widget cannot start: it is not waited for until the page is back.
onDeactivated(() => clearTimeout(timer))
onActivated(() => { if (run.value && !shown.value && !stopped.value) waitForIt() })
onBeforeUnmount(() => {
  window.removeEventListener("message", onMessage)
  clearTimeout(timer)
})
/** Asks something of the time of an experiment (the Lab's library in the frame hears it, src/lab/player.ts); a widget has nothing that listens. */
const order = (asked: LabPlayerOrder) => { if (told) send({ type: "lab-player", ...asked }) }
/** Says something else to an experiment: an input was moved, its picture is wanted. */
const tell = (message: LabPageMessage) => { if (told && props.library) send(message) }
defineExpose({ restart: again, order, tell })
</script>

<template>
  <div ref="root" :class="['flex min-w-0 flex-col gap-2', full ? 'bg-canvas p-3' : '']" data-test="widget-frame">
    <div v-if="full" class="flex items-center gap-2">
      <span class="min-w-0 flex-1 truncate text-[length:var(--text-small)] text-muted">{{ title }} · {{ words.chip }}</span>
      <BaseButton variant="secondary" size="sm" data-test="widget-full-leave" @click="leave">{{ WIDGET_FULL_LEAVE }}</BaseButton>
    </div>
    <div v-if="stopped" class="flex flex-wrap items-center gap-2" role="alert" data-test="widget-stopped">
      <span class="text-state-error">{{ stopped }}</span>
      <BaseButton variant="ghost" size="sm" data-test="widget-start-again" @click="again">{{ WIDGET_START_AGAIN }}</BaseButton>
    </div>
    <template v-else-if="run">
      <p v-if="!shown" class="m-0 text-[length:var(--text-small)] text-muted" role="status">{{ words.loading }}</p>
      <div :class="['relative flex min-w-0', full ? 'min-h-0 flex-1' : beside]">
        <div ref="stage" :class="full ? 'flex min-h-0 min-w-0 flex-1 items-center justify-center overflow-hidden' : 'min-w-0 min-[1400px]:flex-1'">
          <div :class="full ? 'flex-none overflow-hidden' : ''" :style="boxStyle">
            <iframe
              :key="run" ref="frame" :src="API_ENDPOINTS.widgetFrame" sandbox="allow-scripts" referrerpolicy="no-referrer" :title="title"
              :class="['block w-full max-w-none border-0', shown ? '' : 'invisible']" :style="frameStyle" @load="onLoad"
            />
          </div>
        </div>
        <!-- The inputs of an experiment: beside its picture, and over it on the full screen. -->
        <slot name="beside" :full="full" />
      </div>
      <!-- Under the picture and inside what fills the screen, so that it is there in both. A player has its own button for the full screen. -->
      <slot name="player" :can-fill="canFill" :fill="enter" :full="full" />
      <BaseButton v-if="canFill && !$slots.player" variant="ghost" size="sm" class-name="self-end" data-test="widget-full" @click="enter">{{ WIDGET_FULL }}</BaseButton>
    </template>
    <p v-if="withheld && !stopped" class="m-0 text-[length:var(--text-small)] text-state-running" role="status" data-test="widget-withheld">{{ withheld }}</p>
    <slot v-if="readings?.length && verdict === 'open' && !sample && !stopped" name="open" />
    <p v-if="problem" class="m-0 break-words text-[length:var(--text-small)] text-state-error" data-test="widget-problem">{{ words.problem }} {{ problem }}</p>
  </div>
</template>
