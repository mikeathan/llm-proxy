<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { API_ENDPOINTS } from "../../constants/api"
import { WIDGET_LEFT, WIDGET_LOADING, WIDGET_MIN_HEIGHT, WIDGET_SILENT, WIDGET_START_AGAIN, WIDGET_START_MS, widgetProblem } from "../../constants/widgets"
import { parseFrameMessage, widgetTheme } from "../../domain/widgets"
import { useTheme } from "../../composables/ui/useTheme"

// Runs one widget (ADR-0159). The code was written by a model, so it never touches this page: it runs in the server's frame page, whose headers give it no
// origin, no network and no storage, and `sandbox` here says the same again (scripts and nothing else; never add allow-same-origin). The frame is told the
// code and the colours; it can say that it is ready, how tall it is, and that something failed, and nothing it says is used for more than that. A frame
// that loads a second time has gone somewhere else, so it is taken away. No reading, name or setting of the owner's is ever sent to it.
const props = defineProps<{ code: string; title: string }>()

const frame = ref<HTMLIFrameElement | null>(null)
const run = ref(0)
const height = ref(0)
const problem = ref("")
const stopped = ref("")
const { current } = useTheme()
let loads = 0
let told = false
let timer: ReturnType<typeof setTimeout> | undefined

const shown = computed(() => height.value > 0)

function send(message: object) {
  // The frame has no origin to name, so "*" is the only target; the window is the frame's own.
  frame.value?.contentWindow?.postMessage(message, "*")
}
const theme = () => widgetTheme(frame.value!, current.value.scheme)

function onMessage(e: MessageEvent) {
  if (!frame.value || e.source !== frame.value.contentWindow) return
  const said = parseFrameMessage(e.data)
  if (said?.type === "ready" && !told) {
    told = true
    send({ type: "widget-show", code: props.code, theme: theme() })
  } else if (said?.type === "height") {
    height.value = said.height
    clearTimeout(timer)
  } else if (said?.type === "error" && !problem.value) {
    problem.value = said.text
  }
}

function onLoad() {
  if (++loads > 1) stop(WIDGET_LEFT)
}
function stop(why: string) {
  clearTimeout(timer)
  stopped.value = why
}
function start() {
  clearTimeout(timer)
  loads = 0
  told = false
  height.value = 0
  problem.value = stopped.value = ""
  run.value++
  timer = setTimeout(() => stop(WIDGET_SILENT), WIDGET_START_MS)
}

watch(() => props.code, start)
watch(current, () => { if (told && frame.value) send({ type: "widget-theme", theme: theme() }) }, { flush: "post" })
onMounted(() => {
  window.addEventListener("message", onMessage)
  start()
})
onBeforeUnmount(() => {
  window.removeEventListener("message", onMessage)
  clearTimeout(timer)
})
defineExpose({ restart: start })
</script>

<template>
  <div class="flex min-w-0 flex-col gap-2" data-test="widget-frame">
    <div v-if="stopped" class="flex flex-wrap items-center gap-2" role="alert" data-test="widget-stopped">
      <span class="text-state-error">{{ stopped }}</span>
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="widget-start-again" @click="start">{{ WIDGET_START_AGAIN }}</BaseButton>
    </div>
    <template v-else-if="run">
      <p v-if="!shown" class="m-0 text-[length:var(--text-small)] text-muted" role="status">{{ WIDGET_LOADING }}</p>
      <iframe
        :key="run" ref="frame" :src="API_ENDPOINTS.widgetFrame" sandbox="allow-scripts" referrerpolicy="no-referrer" :title="title"
        :class="['block w-full border-0', shown ? '' : 'invisible']" :style="{ height: `${shown ? height : WIDGET_MIN_HEIGHT}px` }" @load="onLoad"
      />
    </template>
    <p v-if="problem && !stopped" class="m-0 break-words text-[length:var(--text-small)] text-state-error" data-test="widget-problem">{{ widgetProblem(problem) }}</p>
  </div>
</template>
