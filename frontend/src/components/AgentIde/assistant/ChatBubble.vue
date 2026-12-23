<script setup lang="ts">
import { computed, watch, nextTick, ref } from 'vue'
import MarkdownViewer from '../../common/display/MarkdownViewer.vue'
import CopyButton from '../../common/display/CopyButton.vue'
import RunWarnings from '../../common/display/RunWarnings.vue'
import type { Turn } from '../../../types/message'
import Icon from '../../icons/Icon.vue'
import ToolCallSegment from './ToolCallSegment.vue'
import OwnerQuestion from './OwnerQuestion.vue'
import { useElapsedTimer } from '../../../composables/useElapsedTimer'
import { useAutoScroll } from '../../../composables/ui/useAutoScroll'
import { useChatDeviceLabels } from '../../../composables/assistant/useChatDeviceLabels'
import { activityLabel, helpersLabel, summarizeSteps, tokenUsageLabel } from '../../../constants/labels'
import { formatElapsedSeconds } from '../../../utils/format/time'
import { describeToolStep, toolDisplayName } from '../../../utils/assistant/toolSteps'
import { ownerQuestionOf } from '../../../utils/assistant/ownerQuestion'
import { describeRunFailure } from '../../../utils/assistant/runFailure'
import { toModels } from '../../../router/routes'
import BaseButton from '../../common/buttons/BaseButton.vue'
import type { ChoiceOption } from '../../../types/ui'
import type { MemoryRef } from '../../../types/assistant'
import { isFinishedPhase, isStreamingPhase, type InsetPhase } from '../../../types/inset'

// The assistant's side of a turn, read like a document: one activity line
// ("Worked 42s · 3 steps") that opens the step timeline — reasoning and tool
// calls in the order they happened — then the answer, then its actions. Only
// the live turn reserves room for the thinking indicator.

defineOptions({ inheritAttrs: false })

const props = defineProps<{
  turn: Turn
  idx: number
  loading: boolean
  thinking: boolean
  liveReasoning: string
  paused: boolean
  isLastTurn: boolean
  phase: InsetPhase
  isInsetCollapsed: boolean
  isSegExpanded: (turnIdx: number, segIdx: number) => boolean
  // A run read, not steered: an automation's live run draws this component too, and has no one to retry for or undo for.
  readOnly?: boolean
  // Other models a failed turn may be tried with, the one it ran on left out.
  retryModels?: ChoiceOption[]
  // Takes back the entries a turn created; rejects when it could not.
  undoMemory?: (refs: MemoryRef[]) => Promise<void>
}>()

// The owner's names for their devices, shown beside an address in the answer on screen only (never sent to a model).
const { labels: deviceLabels } = useChatDeviceLabels()

const emit = defineEmits<{
  toggleInset: [idx: number]
  toggleSegment: [turnIdx: number, segIdx: number]
  retry: [model?: string]
  choose: [choice: string]
}>()

// Only the last turn of a running conversation is live; every earlier turn is
// finished whatever the run's current phase is.
const live = computed(() => props.loading && props.isLastTurn)
const turnPhase = computed<InsetPhase>(() => (live.value ? props.phase : 'done'))

const { seconds, start, stop } = useElapsedTimer()
watch(live, (active) => {
  if (active) start()
  else stop()
}, { immediate: true })

const toolSteps = computed(() => props.turn.segments.filter((s) => s.kind === 'tool_call').length)

// The timeline holds reasoning segments, the live-reasoning entry, and the
// generating indicator. Only show it once it actually has something to
// display — during the initial wait (thinking with no streamed text yet) it
// would otherwise paint an empty panel.
const insetHasContent = computed(() =>
  props.turn.segments.some(s => (s.kind === 'reasoning' && s.text) || s.kind === 'tool_call' || s.kind === 'guardrail' || (s.kind === 'error' && live.value) || s.kind === 'notice') ||
  liveReasoningVisible.value ||
  turnPhase.value === 'generating')

const insetVisible = computed(() =>
  !props.isInsetCollapsed && (insetHasContent.value || showWaitingPlaceholder.value))

// showWaitingPlaceholder surfaces a generic "waiting on the model" placeholder
// during the initial silent phase — the turn is thinking but the upstream has
// not produced any reasoning/text/segments yet (e.g. a long provider TTFT or a
// hanging connection before the first retry notice). It reuses the existing
// phase state; it is intentionally provider/model-agnostic and adds no new
// heartbeat or event. Once any content or an upstream retry notice arrives, the
// timeline shows real content and this placeholder disappears.
const showWaitingPlaceholder = computed(() =>
  live.value &&
  turnPhase.value === 'thinking' &&
  !insetHasContent.value)

// A turn that ended with a question: its buttons are there only while it is the last thing said.
const question = computed(() => (live.value ? null : ownerQuestionOf(props.turn)))
const questionOpen = computed(() => props.isLastTurn && !props.loading && !props.readOnly)

const resultVisible = computed(() =>
  turnPhase.value === 'generating' || isFinishedPhase(turnPhase.value))

// Live reasoning is the in-flight thought of the CURRENT turn. It is a single
// shared ref streamed into the live turn only — historical turns render
// committed reasoning segments, never the live text, so a retry/refresh cannot
// bleed the new run's reasoning into a previous turn.
const liveReasoningVisible = computed(() =>
  props.isLastTurn && !!props.liveReasoning && isStreamingPhase(props.phase))

// The activity line shows while the turn runs, and afterwards when there is
// work to open; a turn that answered straight away has none.
const hasActivity = computed(() => live.value || props.turn.segments.length > 0)
// Measured live, or read from the turn's stored run record after a reload.
const MS_PER_SECOND = 1000
const workedSeconds = computed(() => seconds.value || Math.round((props.turn.run?.duration_ms ?? 0) / MS_PER_SECOND))
// The run's error, told as a sentence with its fix beside the answer instead of folded into the steps.
const errorMessage = computed(() => {
  const errors = props.turn.segments.filter((s) => s.kind === 'error')
  const last = errors[errors.length - 1]
  return last && last.kind === 'error' ? last.message : ''
})
const failure = computed(() => (errorMessage.value && !live.value ? describeRunFailure(errorMessage.value) : null))
const failureDetailsOpen = ref(false)
// What a finished turn did, in words ("Searched the web, read a web page"), from its tool steps.
const stepSummary = computed(() =>
  summarizeSteps(props.turn.segments.flatMap((s) => (s.kind === 'tool_call' ? [describeToolStep(s.name, s.args).verb] : []))))
const activity = computed(() =>
  activityLabel(turnPhase.value, toolSteps.value, workedSeconds.value, { summary: stepSummary.value, failed: !!failure.value }))

// What the run record holds beyond the duration: the model, and the tokens
// the provider reported. Nothing is shown that was not recorded.
const runMeta = computed(() => {
  const run = props.turn.run
  if (!run || live.value) return null
  const tokens = run.completion_tokens ? tokenUsageLabel(run.prompt_tokens ?? 0, run.completion_tokens) : null
  const helpers = run.subagents?.length ? helpersLabel(run.subagents) : null
  return run.model || tokens || helpers ? { model: run.model ?? '', tokens, helpers } : null
})
// Facts the backend saved from this message before the run, recorded on the turn so they persist across reloads.
const memorySaved = computed(() => props.turn.run?.memory_saved ?? [])
// Undo is offered for entries this turn created, never for a fact merged into an older one (deleting that would lose it).
const memoryCreated = computed(() => (props.readOnly || !props.undoMemory ? [] : props.turn.run?.memory_created ?? []))
const undoState = ref<'idle' | 'busy' | 'done' | 'failed'>('idle')
async function undoMemorySaves() {
  if (undoState.value === 'busy' || !props.undoMemory) return
  undoState.value = 'busy'
  try {
    await props.undoMemory(memoryCreated.value)
    undoState.value = 'done'
  } catch {
    undoState.value = 'failed'
  }
}
// Other models a failed turn may be tried with; on a read-only run there is no one to ask.
const otherModels = computed(() => {
  const ran = props.turn.run?.model
  return props.readOnly ? [] : (props.retryModels ?? []).filter((m) => m.value !== ran && m.label !== ran)
})
const warnings = computed(() => props.turn.run?.warnings ?? [])
const activityFailed = computed(() => !!failure.value)

// A thought reads as its first line until opened; the answer, not the model's reasoning, is what the turn is for.
const openThoughts = ref(new Set<number>())
function toggleThought(sIdx: number) {
  const next = new Set(openThoughts.value)
  if (!next.delete(sIdx)) next.add(sIdx)
  openThoughts.value = next
}

// Models often open a step with "Thought:"; the timeline already labels it.
const THOUGHT_PREFIX = /^\s*thought:\s*/i
const thoughtText = (text: string) => text.replace(THOUGHT_PREFIX, '')

// A finished answer can be copied as its markdown; one still streaming cannot.
const answerCopyable = computed(() => !!props.turn.finalAnswer && !live.value)

// The timeline is height-capped (max-height + internal scroll). When live
// reasoning streams past the cap the outer container no longer grows, so the
// shared outer auto-scroll can't follow it — pin the timeline's own scroll to
// the newest line, with the same pause-on-scroll-up behaviour as the outer
// container.
const { container: insetEl, scrollIfNearBottom: scrollInsetIfNearBottom, updateWasNearBottom: onInsetScroll, notifyContent: notifyInsetContent } = useAutoScroll(50, 2000)
// Throttled (~250ms): live reasoning flushes ~10x/sec and each scroll of the
// inset is a layout+composite pass. Coalescing keeps the inset following the
// stream with far less compositing work. Gated to the last (live) turn only —
// historical turns are frozen (they can't grow the inset or be near-bottom),
// so the per-flush notifyContent/scroll bookkeeping in every historical turn
// was the audit's #6 update fan-out.
let lastInsetScrollAt = 0
watch(
  () => props.liveReasoning,
  () => {
    if (!props.isLastTurn) return
    notifyInsetContent()
    nextTick(() => {
      const now = Date.now()
      if (now - lastInsetScrollAt < 250) return
      // Consume the throttle window BEFORE the overflow check so the
      // scrollHeight layout read runs at most ~4x/sec, not every flush.
      lastInsetScrollAt = now
      const el = insetEl.value
      // Skip entirely when the inset is not overflowing: a scrollTop write
      // against a scroll container that fits its content is a pointless
      // layout+composite pass every flush. Only the capped inset (reasoning
      // past the 320px cap) needs its own follow-the-newest-line scroll; the
      // outer pane covers the growth while the inset still fits.
      if (!el || el.scrollHeight <= el.clientHeight) return
      scrollInsetIfNearBottom(el, "instant")
    })
  },
)
</script>

<template>
  <article
    :class="['turn', { 'is-live': live, 'message-wrapper--virtualized': !live }]"
    aria-label="Assistant"
  >
    <!-- A run that failed before any step has nothing to open: its line is a plain status. -->
    <p v-if="hasActivity && !live && !insetHasContent" class="activity-line activity-line--static">
      <span class="activity-mark" :class="{ 'is-failed': activityFailed }" aria-hidden="true"></span>
      <span class="activity-label">{{ activity }}</span>
    </p>
    <button
      v-else-if="hasActivity"
      type="button"
      class="activity-line"
      :aria-expanded="!isInsetCollapsed"
      @click="emit('toggleInset', idx)"
    >
      <span class="activity-chevron" :class="{ 'is-open': !isInsetCollapsed }" aria-hidden="true"><Icon name="chevron-right" size="xs" /></span>
      <span class="activity-mark" :class="{ 'is-live': live, 'is-failed': activityFailed && !live }" aria-hidden="true"></span>
      <span class="activity-label">{{ activity }}</span>
      <span v-if="live && seconds > 0" class="activity-time">{{ formatElapsedSeconds(seconds) }}</span>
    </button>

    <!-- A turn that answered without any work has no timeline, and no empty wrapper to add a gap above the answer. -->
    <div v-if="hasActivity" class="bubble-inset-wrap" :class="{ collapsed: isInsetCollapsed }">
      <!-- v-show (not v-if): keeping the timeline mounted makes collapse/expand
           during streaming flicker-free (no re-mount + markdown re-parse on
           expand). display:none still prevents the empty-panel paint while
           hidden, so the empty-inset suppression is preserved. -->
      <div v-show="insetVisible" class="bubble-inset" ref="insetEl" @scroll="onInsetScroll(insetEl)">
        <ol class="timeline">
          <!-- Committed segments render in chronological order (reasoning and
               tool calls interleaved exactly as they streamed). -->
          <template v-for="(seg, sIdx) in turn.segments" :key="'seg-' + idx + '-' + sIdx">
            <li v-if="seg.kind === 'reasoning' && seg.text" class="timeline-item inset-reasoning">
              <span class="timeline-marker" aria-hidden="true"><Icon name="thought" size="xs" /></span>
              <div class="timeline-body">
                <MarkdownViewer v-if="openThoughts.has(sIdx)" :content="thoughtText(seg.text)" variant="compact" />
                <button
                  type="button"
                  data-test="thought-toggle"
                  class="thought-toggle"
                  :class="{ 'is-open': openThoughts.has(sIdx) }"
                  :aria-expanded="openThoughts.has(sIdx)"
                  @click="toggleThought(sIdx)"
                >
                  <template v-if="openThoughts.has(sIdx)">Hide the thought</template>
                  <template v-else>Thought: {{ thoughtText(seg.text) }}</template>
                </button>
              </div>
            </li>

            <ToolCallSegment
              v-else-if="seg.kind === 'tool_call'"
              :segment="seg"
              :turn-idx="idx"
              :seg-idx="sIdx"
              :expanded="isSegExpanded(idx, sIdx)"
              :compact="true"
              @toggle="(turnIdx, segIdx) => emit('toggleSegment', turnIdx, segIdx)"
            />

            <li v-else-if="seg.kind === 'guardrail'" class="timeline-item inset-guardrail">
              <span class="timeline-marker timeline-marker--error" aria-hidden="true"><Icon name="warning" size="xs" /></span>
              <div class="timeline-body">
                <span class="inset-label inset-label--error">Blocked by a guardrail</span>
                <span class="inset-guardrail-tool" :title="seg.tool">{{ toolDisplayName(seg.tool) }}</span>
                <span class="timeline-text">{{ seg.error }}</span>
              </div>
            </li>

            <li v-else-if="seg.kind === 'error' && live" class="timeline-item inset-error">
              <span class="timeline-marker timeline-marker--error" aria-hidden="true"><Icon name="close" size="xs" /></span>
              <div class="timeline-body">
                <span class="inset-label inset-label--error">Error</span>
                <span class="timeline-text">{{ seg.message }}</span>
              </div>
            </li>

            <li
              v-else-if="seg.kind === 'notice'"
              class="timeline-item inset-notice"
              :class="{ 'inset-notice--resolved': seg.status === 'resolved' }"
            >
              <span class="timeline-marker timeline-marker--running" aria-hidden="true"><Icon name="refresh" size="xs" /></span>
              <div class="timeline-body">
                <span class="inset-label inset-label--notice">Upstream</span>
                <span class="timeline-text">{{ seg.message }}</span>
              </div>
            </li>
          </template>

          <!-- Generic "waiting on the model" placeholder for the initial silent
               phase (thinking with no reasoning/content/segments yet). Rendered
               only while the last live turn is thinking with nothing to show. -->
          <li v-if="showWaitingPlaceholder" class="timeline-item inset-waiting">
            <span class="timeline-marker" aria-hidden="true"><Icon name="radio" size="xs" /></span>
            <div class="timeline-body">
              <span class="timeline-text">Waiting on the model…</span>
            </div>
          </li>

          <!-- Live (streaming) reasoning — the in-flight thought is always the
               newest event, so it renders at the tail, after committed
               segments.  v-show (not v-if) so it never unmounts, which avoids
               the panel expand/collapse flicker during fast commits. Rendered
               with full markdown via MarkdownViewer — the flush cadence
               (100–250ms, adaptive) bounds the marked() re-parse, and the GPU
               audit confirmed markdown rendering is not a GPU driver, so the
               live block keeps the same formatting as committed reasoning. -->
          <li v-show="liveReasoningVisible" class="timeline-item inset-reasoning inset-reasoning--live">
            <span class="timeline-marker" aria-hidden="true"><Icon name="thought" size="xs" /></span>
            <div class="timeline-body">
              <span class="inset-label">Thinking</span>
              <MarkdownViewer :content="liveReasoning" variant="compact" />
            </div>
          </li>

          <li v-if="turnPhase === 'generating'" class="timeline-item inset-generating">
            <span class="timeline-marker" aria-hidden="true"><Icon name="edit" size="xs" /></span>
            <div class="timeline-body">
              <span class="timeline-text">Writing the answer…</span>
            </div>
          </li>
        </ol>
      </div>
    </div>

    <OwnerQuestion v-if="question" :ask="question" :open="questionOpen" @choose="emit('choose', $event)" />
    <div v-else-if="resultVisible && turn.finalAnswer" class="turn-answer">
      <MarkdownViewer :content="turn.finalAnswer" variant="document" :labels="deviceLabels" canvas />
    </div>

    <!-- A failed run: what went wrong and what to do, with the raw error one tap away. -->
    <div v-if="failure" data-test="run-failure" class="turn-failure" role="alert">
      <p class="turn-failure-title">{{ failure.title }}</p>
      <p class="turn-failure-hint">{{ failure.hint }}</p>
      <div class="turn-failure-actions">
        <BaseButton v-if="!readOnly" variant="secondary" size="sm" icon="refresh" class-name="turn-failure-btn" @click="emit('retry')">Try again</BaseButton>
        <select
          v-if="otherModels.length"
          data-test="retry-model"
          class="turn-failure-model"
          aria-label="Try with another model"
          @change="(e) => { const el = e.target as HTMLSelectElement; if (el.value) emit('retry', el.value); el.value = '' }"
        >
          <option value="">Try another model…</option>
          <option v-for="m in otherModels" :key="m.value" :value="m.value">{{ m.label }}{{ m.group ? ` on ${m.group}` : '' }}</option>
        </select>
        <RouterLink v-if="failure.fixInModels" :to="toModels()" class="turn-failure-link">Open Models</RouterLink>
        <button type="button" class="turn-failure-details" :aria-expanded="failureDetailsOpen" @click="failureDetailsOpen = !failureDetailsOpen">
          {{ failureDetailsOpen ? 'Hide details' : 'Details' }}
        </button>
      </div>
      <p v-if="failureDetailsOpen" data-test="run-failure-details" class="turn-failure-raw">{{ errorMessage }}</p>
    </div>

    <div v-if="memorySaved.length" data-test="memory-saved" class="turn-memory">
      <Icon name="check" size="xs" class-name="flex-none text-state-success" />
      <span>
        Remembered: {{ memorySaved.join('; ') }}
        <template v-if="undoState === 'done'"><span class="turn-memory-hint" data-test="memory-undone"> · removed</span></template>
        <template v-else-if="memoryCreated.length">
          <button type="button" data-test="memory-undo" class="turn-memory-undo" :disabled="undoState === 'busy'" @click="undoMemorySaves">Undo</button>
          <span v-if="undoState === 'failed'" class="turn-memory-hint" role="alert"> · could not remove it, try the Memory panel</span>
        </template>
        <span v-else class="turn-memory-hint"> · remove it in the Memory panel</span>
      </span>
    </div>

    <RunWarnings v-if="warnings.length" :warnings="warnings" />

    <!-- Copy and the run record: on hover or focus where there is a pointer, under the latest answer on a touch screen. -->
    <div v-if="answerCopyable || runMeta" class="turn-footer" :class="{ 'is-latest': isLastTurn }">
      <CopyButton v-if="answerCopyable" :text="turn.finalAnswer" title="Copy answer" class="-ml-1.5" />
      <span v-if="runMeta" class="turn-meta">
        <span v-if="runMeta.model">{{ runMeta.model }}</span>
        <span v-if="runMeta.model && runMeta.tokens" aria-hidden="true">·</span>
        <span v-if="runMeta.tokens" :title="runMeta.tokens.title">{{ runMeta.tokens.text }}</span>
        <span v-if="runMeta.helpers && (runMeta.model || runMeta.tokens)" aria-hidden="true">·</span>
        <span v-if="runMeta.helpers" :title="runMeta.helpers.title">{{ runMeta.helpers.text }}</span>
      </span>
    </div>

    <!-- The live turn keeps this row's space (visibility, not v-if) so the
         answer does not jump as the dots come and go; finished turns drop it. -->
    <div
      v-if="live"
      class="bubble-paused"
      :class="{ 'bubble-paused--hidden': !(paused && !resultVisible) }"
    >
      <span class="bubble-paused-label">Thinking</span>
    </div>

    <div v-if="turn.canceled" class="bubble-canceled-banner">
      <Icon name="close" size="xs" />
      <span>Response interrupted — send a new message to continue</span>
    </div>
  </article>
</template>

<style scoped>
.turn { @apply flex w-full min-w-0 flex-col gap-3 break-words; }
.message-wrapper--virtualized { content-visibility: auto; contain-intrinsic-size: auto 120px; }

/* ── Activity line ── */
.activity-line {
  @apply -ml-1.5 flex max-w-full items-center gap-2 self-start rounded-[var(--radius-md)] px-1.5 py-1 text-left text-[length:var(--text-small)] text-muted transition-colors duration-fast hover:bg-surface-hover hover:text-secondary focus-visible:outline-none focus-visible:ring-2;
  border: none; background: transparent; cursor: pointer;
}
.activity-line--static { @apply m-0 cursor-default hover:bg-transparent hover:text-muted; }
.activity-chevron { @apply flex flex-none text-faint transition-transform duration-fast; }
.activity-chevron :deep(svg) { @apply h-3 w-3; }
.activity-chevron.is-open { transform: rotate(90deg); }
/* Touch: a 44px-high line with a 16px chevron, as the step rows below it. */
@media (pointer: coarse) {
  .activity-line { @apply min-h-11 gap-2.5; }
  .activity-chevron { @apply text-muted; }
  .activity-chevron :deep(svg) { @apply h-4 w-4; }
}
.activity-mark { @apply h-1.5 w-1.5 flex-none rounded-full bg-text-faint; }
.activity-mark.is-live { background: rgb(var(--state-live)); }
.activity-mark.is-failed { background: rgb(var(--state-error)); }
.activity-label { @apply min-w-0 truncate; }
.activity-time { @apply flex-none tabular-nums text-faint; }

/* ── Step timeline ──
   Single-child grid-collapse wrapper: animates to auto height smoothly
   (unlike the old max-height:0↔auto snap which caused a delayed layout jump).
   Exactly one child (.bubble-inset) so the grid track collapse works. */
.bubble-inset-wrap {
  display: grid;
  grid-template-rows: 1fr;
  /* An implicit auto column grows to the widest unbreakable line (a long URL or
     tool target) and pushes the timeline off a phone's screen; cap it at the width. */
  grid-template-columns: minmax(0, 1fr);
  transition: grid-template-rows 0.22s ease-out;
}
.bubble-inset-wrap.collapsed {
  grid-template-rows: 0fr;
}

.bubble-inset { @apply min-h-0 pl-0.5; }
/* While a run streams, cap the timeline so it stays bounded and scrolls
   internally instead of pushing the pane; a finished turn opens in full. */
.turn.is-live .bubble-inset {
  max-height: min(65vh, 44rem);
  overflow-y: auto;
}

.timeline { @apply relative m-0 flex list-none flex-col gap-1 p-0 py-1; }
/* The rail joining the step markers. */
.timeline::before { content: ''; @apply absolute bottom-3 left-[9.5px] top-3 w-px bg-border-hairline; }
.timeline :deep(> li) { @apply relative; }

.timeline-item { @apply flex gap-2.5; }
.timeline-marker {
  @apply relative z-[1] mt-[3px] flex h-5 w-5 flex-none items-center justify-center rounded-full border border-hairline bg-canvas text-muted;
}
.timeline-marker :deep(svg) { @apply h-3 w-3; }
.timeline-marker--error { @apply border-state-error/50 text-state-error; }
.timeline-marker--running { @apply border-state-running/50 text-state-running; }
.timeline-body { @apply flex min-w-0 flex-1 flex-col gap-0.5 px-1.5 py-1; }
.timeline-text { @apply whitespace-pre-wrap break-words text-[length:var(--text-small)] leading-snug text-secondary; }

.timeline-body :deep(.markdown-body) { @apply text-[13.5px] leading-relaxed; }
.inset-reasoning--live { @apply min-h-[1.25rem]; }
.inset-label { @apply font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted; }
.inset-label--error { @apply text-state-error; }
.inset-label--notice { @apply text-state-running; }
.inset-guardrail-tool { @apply font-mono text-[11.5px] text-state-error; }
.inset-notice--resolved { @apply opacity-60; }

/* ── Answer and its actions ── */
.turn-answer { @apply min-w-0 pt-1.5; }
.turn-answer :deep(.markdown-body) { @apply text-[15px] leading-relaxed; }
/* Running text keeps a line that is easy to follow; tables, code, drawings and pictures take the whole column (AssistantChat sets both widths). */
.turn-answer :deep(.markdown-body > :is(p, ul, ol, blockquote, h1, h2, h3, h4, h5, h6)),
.timeline-body :deep(.markdown-body > :is(p, ul, ol, blockquote)),
.timeline-text { max-width: var(--chat-measure, none); }
/* An answer reads as a document: its tables are ruled lines, not a grid of boxes. */
.turn-answer :deep(th) { @apply border-x-0 border-t-0 border-strong bg-transparent font-medium text-muted; }
.turn-answer :deep(td) { @apply border-x-0 border-t-0 border-hairline; }
.turn-answer :deep(th:first-child), .turn-answer :deep(td:first-child) { @apply pl-0; }
.turn-footer { @apply flex min-w-0 items-center gap-2; }
/* A pointer: the footer shows while the turn is hovered or holds focus. A touch screen: only under the latest answer. */
@media (hover: hover) {
  .turn-footer { @apply opacity-0 transition-opacity duration-fast; }
  .turn:hover .turn-footer, .turn:focus-within .turn-footer { @apply opacity-100; }
}
@media (hover: none) {
  .turn-footer:not(.is-latest) { display: none; }
}
.turn-memory { @apply flex min-w-0 items-start gap-2 text-[length:var(--text-small)] text-secondary; }
.turn-memory :deep(svg) { @apply mt-1; }
.turn-memory-hint { @apply text-faint; }
.turn-memory-undo { @apply ml-1 border-0 bg-transparent p-0 font-mono text-[length:var(--text-small)] text-muted underline underline-offset-2 hover:text-primary disabled:opacity-50; cursor: pointer; }
.turn-failure-model { @apply min-h-8 max-w-full rounded-[var(--radius-md)] border border-hairline bg-surface px-2 font-mono text-[length:var(--text-small)] text-secondary; }

/* ── A failed run ── */
.turn-failure { @apply flex min-w-0 flex-col gap-2 rounded-[var(--radius-sm)] border-l-[3px] border-state-error bg-state-error/10 px-3 py-2.5; }
.turn-failure p { @apply m-0; }
.turn-failure-title { @apply font-semibold text-primary; }
.turn-failure-hint { @apply text-[length:var(--text-small)] text-secondary; }
.turn-failure-actions { @apply flex flex-wrap items-center gap-x-3 gap-y-1; }
.turn-failure-link { @apply text-[length:var(--text-small)] text-accent-info-text hover:underline; }
.turn-failure-details { @apply border-0 bg-transparent p-0 font-mono text-[length:var(--text-small)] text-muted hover:text-secondary; cursor: pointer; }
.turn-failure-raw { @apply whitespace-pre-wrap break-words font-mono text-[length:var(--text-small)] text-muted; }
@media (pointer: coarse) {
  .turn-failure-link, .turn-failure-details { @apply inline-flex min-h-11 items-center; }
  .turn-failure-model { @apply min-h-11; }
  .turn-memory-undo { @apply inline-flex min-h-11 items-center; }
}

/* A thought reads as one line until opened. */
.thought-toggle { @apply min-w-0 truncate border-0 bg-transparent p-0 text-left text-[length:var(--text-small)] italic text-faint hover:text-muted; cursor: pointer; }
.thought-toggle.is-open { @apply not-italic font-mono text-[length:var(--text-micro)]; }
@media (pointer: coarse) { .thought-toggle { @apply min-h-11; } }
.turn-meta { @apply flex min-w-0 items-center gap-1.5 truncate text-[length:var(--text-small)] text-faint; }

/* ── Live thinking indicator ── */
.bubble-paused { display: flex; align-items: center; padding: 2px 0; font-size: 11px; color: rgb(var(--text-muted)); }
/* One quiet word that breathes (opacity only, so it costs the GPU nothing: the gradient repaint of the old arc loader was the dominant
   during-run cost, see the animation reference): no dots, nothing that looks cut off. Still under reduced motion. */
.bubble-paused-label { font-family: var(--font-mono); font-size: 11px; color: rgb(var(--text-muted)); }
.bubble-paused:not(.bubble-paused--hidden) .bubble-paused-label { animation: thinking-breathe 1.8s ease-in-out infinite; }
@media (prefers-reduced-motion: reduce) { .bubble-paused:not(.bubble-paused--hidden) .bubble-paused-label { animation: none; } }
.bubble-paused--hidden { visibility: hidden; }
@keyframes thinking-breathe { 0%, 100% { opacity: 0.45; } 50% { opacity: 1; } }

.bubble-canceled-banner { display: flex; align-items: center; gap: 6px; padding: 6px 8px; border-radius: var(--radius-sm); font-size: 11px; color: rgb(var(--text-muted)); background: rgb(var(--state-error) / 0.08); border: 1px solid rgb(var(--state-error) / 0.2); }
</style>
