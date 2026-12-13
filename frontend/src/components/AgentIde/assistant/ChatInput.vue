<script setup lang="ts">
import { computed, ref, toRef, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { formatDraftSize } from '../../../utils/assistant/draftSize'
import BaseButton from '../../common/buttons/BaseButton.vue'
import SlashHelper from './SlashHelper.vue'
import ComposeSheet from './ComposeSheet.vue'
import { useSlashCommands } from '../../../composables/assistant/useSlashCommands'
import { useComposerFocus } from '../../../composables/ui/useComposerFocus'
import { useDismissable } from '../../../composables/ui/useDismissable'
import PopoverPanel from '../../common/layout/PopoverPanel.vue'
import Icon from '../../icons/Icon.vue'
import type { CommandInfo } from '../../../types/commands'

// On a phone the stream is the point: the box starts one line tall, sits in one row with send/stop, and the
// tools row (all disabled during a run anyway) is dropped while a run streams, so the composer takes ~70px.
// The message box starts three lines tall and grows with its text up to a cap, then
// scrolls; a long draft (a big paste) says how big it is and can be expanded to read
// it before sending — in place on a roomy screen, in a full-screen editor on a
// compact one (`compact`).

const props = defineProps<{
  loading: boolean
  inputMessage: string
  /** A small screen: expanding opens the full-screen editor instead of growing the box. */
  compact?: boolean
  /** There is a saved conversation that can be reviewed for memories. */
  canReview?: boolean
  /** An automation draft of this chat is being made. */
  drafting?: boolean
  /** A goal is being started from this chat. */
  goalDrafting?: boolean
  /** Why Automate is off for this chat (a failed last turn); empty when it is on. */
  automateBlocked?: string
  /** The message waiting behind the live run, if any. */
  queued?: string | null
  /** Said under the box while a run is live and the picker no longer matches the model that run uses. */
  modelNote?: string
  /** The chat's workspace: a command's preview names what it would do there (/run). */
  workspaceId?: string
}>()

defineSlots<{
  /** More controls in the tools group beside Commands and Memory (what the next message runs with). */
  tools?(): unknown
}>()

const emit = defineEmits<{
  send: []
  cancel: []
  review: []
  automate: []
  goal: []
  capabilities: []
  unqueue: []
  'update:inputMessage': [value: string]
}>()

// Past either limit a draft no longer fits the compact box.
const LONG_DRAFT_LINES = 8
const LONG_DRAFT_CHARS = 600
const LINE_BREAK = '\n'
const START_ROWS = 3
const COMPACT_START_ROWS = 1
// While a run is going the box stays editable: a message written meanwhile is queued and sent once the run completes.
const IDLE_PLACEHOLDER = 'Ask the workspace agent'
const WORKING_PLACEHOLDER = 'Send a message and it goes next, when this run finishes'
// The one-line box on a phone has no room for the long ones.
const COMPACT_IDLE_PLACEHOLDER = 'Message'
const COMPACT_WORKING_PLACEHOLDER = 'Queue a message'
// Primary actions grow to a 44px target on a touch screen.
// The toolbar buttons are text buttons: they grow in height only.
const TOOL_TOUCH = '[@media(pointer:coarse)]:h-11'
const TOUCH_TARGET = '[@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11'
// A send button that cannot send is flat: the brand offset under a dimmed ink block reads as a smudge.
const SEND_TARGET = `${TOUCH_TARGET} disabled:shadow-none`
// A phone's round actions are drawn 32px and answer a 44px touch (the ::after in the style block).
const CIRCLE = 'composer-circle'

const inputRef = ref<HTMLTextAreaElement | null>(null)

// On a phone the tools (start a command, review memories) sit behind one + button in the message row, so the composer
// is a single row; on a roomy screen they stay in the action row under the box.
const { onFocus, onBlur, reset: resetFocus } = useComposerFocus()
const moreOpen = ref(false)
const moreRoot = ref<HTMLElement | null>(null)
const morePanel = ref<HTMLElement | null>(null)
useDismissable(moreRoot, moreOpen, morePanel)
function fromMore(action: () => void) {
  moreOpen.value = false
  action()
}
const expanded = ref(false)
const sheetOpen = ref(false)

// "/" opens the command menu; once a command is named it shows its usage and a live preview.
const { suggestions, active, preview, completion, withExample } = useSlashCommands(toRef(props, 'inputMessage'), toRef(props, 'workspaceId'))

function fill(text: string) {
  emit('update:inputMessage', text)
  inputRef.value?.focus()
}
const pickCommand = (command: CommandInfo) => fill(completion(command))

// Commands start a message: the button types the "/" that opens the menu, and is offered only where one could start.
const canStartCommand = computed(() => !props.inputMessage.trim() || props.inputMessage.startsWith('/'))
function startCommand() {
  if (!props.inputMessage) fill('/')
  else inputRef.value?.focus()
}
const pickExample = (command: CommandInfo, example: string) => fill(withExample(command, example))

const lineCount = computed(() => props.inputMessage.split(LINE_BREAK).length)
const isLongDraft = computed(() => lineCount.value > LONG_DRAFT_LINES || props.inputMessage.length > LONG_DRAFT_CHARS)
const draftSize = computed(() => formatDraftSize(props.inputMessage))

// The buttons on the right of the box: send, stop while a run goes, and expand for a long draft. The compact box leaves room for them.
// One action at a time: send when idle; stop alone while a run goes; queue beside stop once something is written.
const hasText = computed(() => props.inputMessage.trim().length > 0)
const buttonCount = computed(() => (props.loading && hasText.value ? 2 : 1) + (isLongDraft.value ? 1 : 0))
const placeholder = computed(() => {
  if (props.compact) return props.loading ? COMPACT_WORKING_PLACEHOLDER : COMPACT_IDLE_PLACEHOLDER
  return props.loading ? WORKING_PLACEHOLDER : IDLE_PLACEHOLDER
})

const expandLabel = computed(() => (props.compact ? 'Open the full-screen editor' : expanded.value ? 'Shrink the message box' : 'Expand the message box'))
function toggleExpand() {
  if (props.compact) sheetOpen.value = true
  else expanded.value = !expanded.value
}

// Height follows the content; the CSS max-height caps it and the box scrolls.
// A hidden box (its kept-alive page in the background) reports no content
// height, so it keeps the last one instead of collapsing.
function resize() {
  const el = inputRef.value
  if (!el) return
  const previous = el.style.height
  el.style.height = 'auto'
  const content = el.scrollHeight
  el.style.height = content ? `${content}px` : previous
}

// The prop, not the input event, drives the size: a send clears it and a
// template can fill it without the user typing.
watch(() => props.inputMessage, (text) => {
  if (!text) {
    expanded.value = false
    sheetOpen.value = false
  }
  void nextTick(resize)
})
watch(expanded, () => void nextTick(resize))

function onKeydown(e: KeyboardEvent) {
  // Tab completes the first matching command.
  const first = suggestions.value[0]
  if (e.key === 'Tab' && !e.shiftKey && first) {
    e.preventDefault()
    pickCommand(first)
    return
  }
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    emit('send')
  }
}

function onGlobalKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'k') {
    e.preventDefault()
    inputRef.value?.focus()
  }
}

onMounted(() => {
  document.addEventListener('keydown', onGlobalKeydown)
  resize()
})
// The ask panel puts the cursor in the message when it opens.
defineExpose({ focus: () => inputRef.value?.focus() })
onUnmounted(() => {
  document.removeEventListener('keydown', onGlobalKeydown)
  resetFocus()
})
</script>

<template>
  <div class="input-area" :class="{ 'is-compact': compact }" :style="{ '--btn-count': buttonCount }">
    <SlashHelper :suggestions="suggestions" :active="active" :preview="preview" @pick="pickCommand" @example="pickExample" />
    <div v-if="compact" ref="moreRoot" data-test="composer-more" class="composer-more">
      <BaseButton
        variant="ghost"
        size="lg"
        icon="plus"
        icon-only
        label="Commands and memory"
        :aria-expanded="moreOpen"
        :class-name="CIRCLE"
        @click="moreOpen = !moreOpen"
      />
      <Teleport to="body">
        <div v-if="moreOpen" ref="morePanel">
          <PopoverPanel id="composer-more-panel" title="Commands and memory" align="left" placement="above" @close="moreOpen = false">
            <button type="button" class="more-item" :disabled="!canStartCommand || loading" @click="fromMore(startCommand)">
              <span class="more-glyph" aria-hidden="true">/</span>
              <span><span class="more-title">Start a command</span><span class="more-hint">/remind, /memory, /run …</span></span>
            </button>
            <button type="button" class="more-item" data-test="more-capabilities" @click="fromMore(() => emit('capabilities'))">
              <Icon name="tool" size="sm" class-name="more-glyph" />
              <span><span class="more-title">What I can do here</span><span class="more-hint">Ready, needs you, not available</span></span>
            </button>
            <button type="button" class="more-item" :disabled="!canReview || loading" @click="fromMore(() => emit('review'))">
              <Icon name="memory" size="sm" class-name="more-glyph" />
              <span><span class="more-title">Review memory for this chat</span><span class="more-hint">Ask the model which facts are worth keeping</span></span>
            </button>
            <button type="button" class="more-item" data-test="more-automate" :disabled="!canReview || loading || drafting || !!automateBlocked" @click="fromMore(() => emit('automate'))">
              <Icon name="nav-automations" size="sm" class-name="more-glyph" />
              <span><span class="more-title">Make this an automation</span><span class="more-hint">{{ automateBlocked || 'Draft it from what this chat did; you check it first' }}</span></span>
            </button>
            <button type="button" class="more-item" data-test="more-goal" :disabled="!canReview || loading || goalDrafting" @click="fromMore(() => emit('goal'))">
              <Icon name="nav-reminders" size="sm" class-name="more-glyph" />
              <span><span class="more-title">Make this a goal</span><span class="more-hint">Keep working at it over days; you check it first</span></span>
            </button>
          </PopoverPanel>
        </div>
      </Teleport>
    </div>
    <div class="input-wrap">
      <textarea
        ref="inputRef"
        aria-label="Message the assistant"
        :value="inputMessage"
        @input="emit('update:inputMessage', ($event.target as HTMLTextAreaElement).value)"
        @keydown="onKeydown"
        @focus="onFocus"
        @blur="onBlur"
        :placeholder="placeholder"
        class="chat-input"
        :class="{ 'is-expanded': expanded }"
        :rows="compact ? COMPACT_START_ROWS : START_ROWS"
      ></textarea>
    </div>
    <!-- A long draft says how big it is on its own line, so it never crowds the controls below. -->
    <span v-if="isLongDraft" data-test="draft-size" class="self-end font-mono text-[length:var(--text-micro)] tabular-nums text-muted">{{ draftSize }}</span>
    <p v-if="modelNote" data-test="model-note" class="m-0 font-mono text-[length:var(--text-small)] text-muted">{{ modelNote }}</p>
    <div v-if="queued" data-test="queued-message" class="flex min-w-0 items-center gap-2 font-mono text-[length:var(--text-small)] text-muted">
      <span class="flex-none uppercase tracking-[var(--tracking-micro)]">Queued</span>
      <span class="min-w-0 flex-1 truncate text-secondary">{{ queued }}</span>
      <BaseButton variant="ghost" size="sm" :class-name="TOOL_TOUCH" @click="emit('unqueue')">Remove</BaseButton>
    </div>
    <!-- One action row under the box, every control centred on it: the tools (start a command, review the conversation for memories) on the left; a long draft's expand, then send or stop, on the right. -->
    <div data-test="composer-actions" class="flex items-center justify-between gap-2">
      <div v-if="!compact" data-test="composer-tools" class="composer-tools flex min-w-0 flex-wrap items-center gap-x-1 gap-y-0.5">
        <BaseButton variant="ghost" size="sm" aria-label="Commands" title="Start a command, such as /remind" :disabled="!canStartCommand || loading" :class-name="TOOL_TOUCH" @click="startCommand">
          <span aria-hidden="true">/</span><span>Commands</span>
        </BaseButton>
        <BaseButton variant="ghost" size="sm" icon="tool" data-test="tools-capabilities" title="What the assistant can do in this workspace" :class-name="TOOL_TOUCH" @click="emit('capabilities')">What I can do</BaseButton>
        <BaseButton variant="ghost" size="sm" icon="memory" title="Ask the model which facts in this conversation are worth remembering" :disabled="!canReview || loading" :class-name="TOOL_TOUCH" @click="emit('review')">Memory</BaseButton>
        <BaseButton variant="ghost" size="sm" icon="nav-automations" data-test="tools-automate" :title="automateBlocked || 'Draft an automation from what this chat did'" :disabled="!canReview || loading || drafting || !!automateBlocked" :class-name="TOOL_TOUCH" @click="emit('automate')">Automate</BaseButton>
        <BaseButton variant="ghost" size="sm" icon="nav-reminders" data-test="tools-goal" title="Keep working at what this chat asked for over days; you check it first" :disabled="!canReview || loading || goalDrafting" :class-name="TOOL_TOUCH" @click="emit('goal')">Goal</BaseButton>
        <slot name="tools" />
      </div>
      <div class="composer-buttons flex shrink-0 items-center gap-2">
        <BaseButton
          v-if="isLongDraft"
          variant="ghost"
          size="sm"
          :icon="expanded && !compact ? 'chevron-down' : 'chevron-up'"
          icon-only
          :label="expandLabel"
          :aria-pressed="compact ? undefined : expanded"
          :class-name="TOUCH_TARGET"
          @click="toggleExpand"
        />
        <BaseButton
          v-if="loading && hasText"
          variant="primary"
          size="lg"
          icon="arrow-up"
          icon-only
          label="Queue message to send when the run finishes"
          :class-name="compact ? CIRCLE : SEND_TARGET"
          @click="emit('send')"
        />
        <BaseButton v-if="loading" variant="secondary" size="lg" icon="stop" icon-only label="Stop the run" :class-name="compact ? CIRCLE : TOUCH_TARGET" @click="emit('cancel')" />
        <BaseButton
          v-else
          :variant="hasText ? 'primary' : 'ghost'"
          size="lg"
          icon="arrow-up"
          icon-only
          label="Send"
          :class-name="compact ? CIRCLE : SEND_TARGET"
          :disabled="!hasText"
          @click="emit('send')"
        />
      </div>
    </div>
    <ComposeSheet
      :open="sheetOpen"
      :model-value="inputMessage"
      @update:model-value="emit('update:inputMessage', $event)"
      @send="emit('send')"
      @close="sheetOpen = false"
    />
  </div>
</template>

<style scoped>
/* A phone: the message box is one row with the + and the send/stop buttons inside its border (the action row's groups become grid items). */
.input-area.is-compact { @apply grid gap-y-1.5 p-2; grid-template-columns: minmax(0, 1fr); }
/* The + and the send/stop buttons sit inside the message box, on its left and right edge: all three share one grid cell, and the box's
   padding leaves their room (--btn-count counts the buttons on the right). */
.input-area.is-compact > .input-wrap, .input-area.is-compact .composer-more, .input-area.is-compact .composer-buttons { grid-area: 2 / 1; }
.input-area.is-compact .composer-more { @apply z-10 m-1.5 self-end justify-self-start; }
.input-area.is-compact .composer-buttons { @apply z-10 m-1.5 gap-1.5 self-end justify-self-end; }
/* The command menu, draft size, queued line and tools take the full width above and below. */
.input-area.is-compact > [data-test='composer-actions'] { display: contents; }
.input-area.is-compact > [data-test='slash-helper'] { grid-row: 1; }
.input-area.is-compact > [data-test='draft-size'] { grid-row: 3; }
.input-area.is-compact > [data-test='queued-message'] { grid-row: 4; }
.input-area.is-compact .composer-tools { grid-row: 5; }
.input-area.is-compact .chat-input { max-height: min(30vh, 9rem); border-radius: 1.375rem; padding-left: 2.75rem; padding-right: calc(2rem * var(--btn-count, 1) + 0.375rem * var(--btn-count, 1) + 0.75rem); }
/* The round actions: 32px drawn, a 44px touch, flat (the brand offset reads as a smudge under a small circle). */
.composer-circle { @apply relative h-8 w-8 rounded-full; }
.composer-circle.composer-circle { box-shadow: none; }
.composer-circle::after { content: ''; position: absolute; inset: -7px; } /* the 1px border sits outside the box the inset counts from */
.input-area { @apply p-3 sm:p-4 bg-canvas flex min-w-0 flex-col gap-1.5 shrink-0; }
.input-wrap { @apply relative; isolation: isolate; }
.chat-input { @apply block w-full rounded-[var(--radius-md)] border border-control bg-canvas px-3 py-2.5 text-[length:var(--text-body)] text-primary placeholder:text-faint resize-none transition-colors focus-visible:outline-none focus-visible:ring-2; position: relative; z-index: 0; max-height: min(40vh, 18rem); overflow-y: auto; }
/* The chat panel is 100vh - 10rem tall: leave room for its header and the latest messages. */
.chat-input.is-expanded { max-height: min(55vh, calc(100vh - 22rem)); }
/* 16px on a touch screen: below that the browser zooms the page when the box is focused. */
@media (pointer: coarse) { .chat-input { font-size: 16px; } }
.more-item { @apply flex min-h-[52px] w-full items-center gap-3 border-0 bg-transparent px-4 py-2 text-left text-primary hover:bg-surface-hover disabled:opacity-50; cursor: pointer; }
.more-glyph { @apply w-5 flex-none text-center font-mono text-muted; }
.more-title { @apply block text-[length:var(--text-body)]; }
.more-hint { @apply block text-[length:var(--text-small)] text-faint; }

</style>
