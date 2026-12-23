<script setup lang="ts">
import { ref, computed, nextTick, watch, onBeforeUnmount } from 'vue'
import type { Turn } from '../../../types/message'
import type { AssistantMessage, MemoryRef } from '../../../types/assistant'
import type { ChoiceOption } from '../../../types/ui'
import { useAutoScroll } from '../../../composables/ui/useAutoScroll'
import ChatBubble from './ChatBubble.vue'
import AssistantHome from './AssistantHome.vue'
import type { CapabilityPanel } from '../../../types/capabilities'
import type { NextStep } from '../../../types/setup'
import NextSteps from './NextSteps.vue'
import UserMessage from './UserMessage.vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import type { InsetPhase } from '../../../types/inset'

const props = defineProps<{
  messages: AssistantMessage[]
  turns: Turn[]
  loading: boolean
  thinking: boolean
  liveReasoning: string
  paused: boolean
  turnsCollapsed: Record<number, boolean>
  expandedSegments: Record<string, boolean>
  isInsetCollapsed: (idx: number) => boolean
  isSegExpanded: (turnIdx: number, segIdx: number) => boolean
  phase: InsetPhase
  mode?: 'chat' | 'automation'
  /** What the assistant can do here, for the empty state. */
  panel?: CapabilityPanel | null
  /** A small screen: the empty state is one button, not the list. */
  compact?: boolean
  /** What a tool offered to do next, shown under the last answer once the run is over. */
  nextSteps?: NextStep[]
  /** Steps were said to be coming and have not arrived yet (useNextSteps). */
  nextStepsWaiting?: boolean
  /** Models a failed turn may be tried with (the chat page only; an automation run has no one to retry for). */
  retryModels?: ChoiceOption[]
  /** Takes back the memory entries a turn created. */
  undoMemory?: (refs: MemoryRef[]) => Promise<void>
}>()

// In automation mode there is no chat prompt, so the welcome/retry affordances
// are hidden; the synthetic run header + reasoning inset still render.
const isAutomation = computed(() => props.mode === 'automation')

const emit = defineEmits<{
  retry: [text: string, model?: string]
  choose: [choice: string]
  openCapabilities: []
  useCapability: [text: string, tool?: string]
  toggleInset: [idx: number]
  toggleSegment: [turnIdx: number, segIdx: number]
  "scroll-update": [atBottom: boolean]
}>()

const {
  container,
  scrollIfNearBottom,
  scrollToBottom,
  scrollDirection,
  toggleScroll,
  isNearBottom,
  updateWasNearBottom,
  notifyContent,
} = useAutoScroll()

const atBottom = ref(true)

function onContainerScroll() {
  updateWasNearBottom(container.value)
  atBottom.value = isNearBottom(container.value)
  emit('scroll-update', atBottom.value)
}

// Auto-scroll on new content (streaming tokens, new turns) but only while the
// user is parked at the bottom — pause when they scroll up to read, then
// resume (snap to bottom) after a short idle if fresh output arrived. Mirrors
// the automation live-run behaviour.
// Watch liveReasoning too: during a long reasoning stream the content grows
// via the liveReasoning prop while `turns` is still stable (reasoning only
// commits to a segment at a tool_call/message boundary), so without this the
// pane would overflow without ever scrolling.
// The scroll is THROTTLED (~250ms): live reasoning flushes ~10x/sec, and
// scrolling the whole pane every flush is a full-pane scroll+layout+composite
// pass (the GPU hot path during streaming). Coalescing to a few scrolls/sec
// keeps the pane following content with far less compositing. notifyContent()
// still runs every change so the pause/resume bookkeeping never misses input.
let lastScrollAt = 0
let lastScrollHeight = 0
function maybeScroll() {
  // Bookkeeping always runs so pause/resume never misses input.
  notifyContent()
  nextTick(() => {
    const now = Date.now()
    if (now - lastScrollAt < 250) return
    // Consume the throttle window BEFORE the height check: the scrollHeight
    // read is a forced synchronous layout, so it must not run on every flush
    // (10x/sec) while content is static (e.g. inset capped at 320px — the
    // outer pane stops growing and every flush would otherwise re-layout).
    lastScrollAt = now
    const el = container.value
    if (!el) return
    // Skip the scrollTop mutation entirely when nothing grew since the last
    // pass — a flush that added no content otherwise forces a pointless
    // synchronous layout + composite of the whole pane.
    if (el.scrollHeight === lastScrollHeight) return
    lastScrollHeight = el.scrollHeight
    scrollIfNearBottom(el, "instant")
    atBottom.value = isNearBottom(el)
  })
}

watch(() => props.liveReasoning, maybeScroll)
watch(() => props.thinking, maybeScroll)
// Tool/segment/message events replace the message object → turns recomputes.
// Watched by reference (not deep) — deep-walking the whole history on every
// flush is wasted work; a new turns array is enough to detect the change.
watch(() => props.turns, maybeScroll)
// The next steps (and the line saying they are coming) arrive seconds after the answer, with nothing else changing: follow them down
// as new content, so a reader parked at the bottom sees them without scrolling. Not throttled: it fires once per offer, and a skipped
// pass would leave the chips below the fold.
watch(() => [props.nextSteps, props.nextStepsWaiting, props.loading] as const, () => {
  notifyContent()
  nextTick(() => {
    const el = container.value
    if (el && scrollIfNearBottom(el, 'smooth')) atBottom.value = true
  })
})

// A conversation that has just opened lands on its latest message. Finished turns are drawn lazily
// (content-visibility: auto) and their answers lay out after the first scroll, so the pane keeps growing for a moment:
// stay pinned to the bottom while it settles, unless the reader scrolls first.
const SETTLE_MS = 1500
const READER_INPUT = ['wheel', 'touchstart', 'keydown'] as const
let stopSettling: (() => void) | null = null
function settleAtBottom() {
  stopSettling?.()
  const el = container.value
  if (!el) return
  const pin = () => { el.scrollTop = el.scrollHeight }
  pin()
  const observer = new ResizeObserver(pin)
  for (const child of Array.from(el.children)) observer.observe(child)
  const release = () => stopSettling?.()
  const timer = window.setTimeout(release, SETTLE_MS)
  READER_INPUT.forEach((type) => el.addEventListener(type, release, { passive: true }))
  stopSettling = () => {
    observer.disconnect()
    window.clearTimeout(timer)
    READER_INPUT.forEach((type) => el.removeEventListener(type, release))
    stopSettling = null
    onContainerScroll()
  }
}
onBeforeUnmount(() => stopSettling?.())

defineExpose({
  scrollToBottom: (behavior: ScrollBehavior = "smooth") => scrollToBottom(container.value, behavior),
  settleAtBottom,
})
</script>

<template>
   <div :class="['message-container', { 'message-container--chat': !isAutomation }]" ref="container" @scroll="onContainerScroll">
    <slot name="run-header" :phase="phase" :is-automation="isAutomation" />

    <!-- Empty state: the heading and what is worth a look; a narrow chat has the examples here too. -->
    <AssistantHome v-if="messages.length === 0 && !loading && !isAutomation" :panel="panel ?? null" :compact="!!compact" @open="emit('openCapabilities')" @use="(...a) => emit('useCapability', ...a)" />

    <!-- One reading column per turn: long answers read as a document, not a
         full-width wall of text. -->
    <section v-for="(turn, idx) in turns" :key="'turn-' + idx" :class="['turn-group', { 'turn-group--wide': isAutomation }]">
      <UserMessage
        v-if="!isAutomation"
        :content="turn.userMessage"
        @retry="emit('retry', turn.userMessage)"
      />

      <ChatBubble
        v-if="turn.segments.length || turn.finalAnswer || turn.canceled || (loading && idx === turns.length - 1)"
        :turn="turn"
        :idx="idx"
        :loading="loading"
        :thinking="thinking"
        :live-reasoning="liveReasoning"
        :paused="paused"
        :is-last-turn="idx === turns.length - 1"
        :phase="phase"
        :is-inset-collapsed="isInsetCollapsed(idx)"
        :is-seg-expanded="isSegExpanded"
        @toggle-inset="emit('toggleInset', idx)"
        @toggle-segment="(turnIdx, segIdx) => emit('toggleSegment', turnIdx, segIdx)"
        :read-only="isAutomation"
        :retry-models="retryModels"
        :undo-memory="undoMemory"
        @retry="(model?: string) => emit('retry', turn.userMessage, model)"
        @choose="emit('choose', $event)"
      />
    </section>

    <!-- Cards that belong to the conversation itself (a script build), drawn in the reading column right after the last answer. -->
    <div class="contents"><slot name="after-turns" /></div>

    <NextSteps
      v-if="(nextSteps?.length || nextStepsWaiting) && !loading && !isAutomation"
      :steps="nextSteps ?? []"
      :waiting="!!nextStepsWaiting"
      @use="emit('useCapability', $event)"
    />

    <BaseButton
      v-if="!atBottom"
      variant="secondary"
      size="sm"
      :icon="scrollDirection === 'down' ? 'arrow-down' : 'arrow-up'"
      icon-only
      :label="scrollDirection === 'down' ? 'Scroll to the latest message' : 'Scroll to the first message'"
      class-name="scroll-to-bottom"
      @click="toggleScroll(container)"
    />
  </div>
</template>

<style scoped>
.message-container { @apply relative flex-1 overflow-y-auto p-3 sm:p-4 md:p-6 flex flex-col gap-5; }
/* The chat reads as one centred column, shared with the cards (--chat-gutter, set by AssistantChat; the message box is narrower, in the same middle); the scroll bar stays at the page's
   edge (owner, 2026-12-23, ADR-0168; it replaces the full width of 2026-11-26). An automation run keeps the full width. */
.message-container--chat { padding-inline: var(--chat-gutter, 1rem); scrollbar-gutter: stable both-edges; }
.turn-group { @apply flex w-full flex-col gap-6; }
.turn-group--wide { @apply w-full; }
:deep(.scroll-to-bottom) { @apply sticky bottom-0 ml-auto z-10 bg-surface; }
</style>
