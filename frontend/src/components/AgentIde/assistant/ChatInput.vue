<script setup lang="ts">
import { computed, ref, toRef, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { formatDraftSize } from '../../../utils/assistant/draftSize'
import BaseButton from '../../common/buttons/BaseButton.vue'
import SlashHelper from './SlashHelper.vue'
import ComposeSheet from './ComposeSheet.vue'
import { useSlashCommands } from '../../../composables/assistant/useSlashCommands'
import { useDismissable } from '../../../composables/ui/useDismissable'
import PopoverPanel from '../../common/layout/PopoverPanel.vue'
import Icon from '../../icons/Icon.vue'
import type { CommandInfo } from '../../../types/commands'

// The message box (ADR-0168): one rounded box that holds the text, the + menu, what the next message runs with and send. It starts one line tall and
// grows with its text up to a cap, then scrolls. On a phone it is a single row, and what the message runs with sits in the + menu.
// A long draft (a big paste) says how big it is and can be expanded to read it before sending: in place on a roomy screen, in a full-screen editor on a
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
  /** What the next message runs with, in words: the phone's + menu names it (a roomy screen shows the control itself, in the slot). */
  settingsLabel?: string
}>()

defineSlots<{
  /** What the next message runs with, beside send on a roomy screen. */
  tools?(): unknown
}>()

const emit = defineEmits<{
  send: []
  cancel: []
  review: []
  automate: []
  goal: []
  capabilities: []
  settings: []
  unqueue: []
  'update:inputMessage': [value: string]
}>()

// Past either limit a draft no longer fits the compact box.
const LONG_DRAFT_LINES = 8
const LONG_DRAFT_CHARS = 600
const LINE_BREAK = '\n'
// While a run is going the box stays editable: a message written meanwhile is queued and sent once the run completes.
const IDLE_PLACEHOLDER = 'Ask anything'
const WORKING_PLACEHOLDER = 'Send a message and it goes next, when this run finishes'
// The one-line box on a phone has no room for the long ones.
const COMPACT_WORKING_PLACEHOLDER = 'Queue a message'
// The toolbar buttons are text buttons: they grow in height only.
const TOOL_TOUCH = '[@media(pointer:coarse)]:h-11'
// Send and stop are round and flat; on a phone every round action is drawn 36px and answers a 44px touch (the ::after in the style block).
const ROUND = 'composer-round'
const SEND = `${ROUND} composer-send`

const inputRef = ref<HTMLTextAreaElement | null>(null)

// Everything that is not writing or sending sits behind one + button, on every screen.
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

// One action at a time: send when idle; stop alone while a run goes; queue beside stop once something is written.
const hasText = computed(() => props.inputMessage.trim().length > 0)
const placeholder = computed(() => {
  if (props.compact) return props.loading ? COMPACT_WORKING_PLACEHOLDER : IDLE_PLACEHOLDER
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
})
</script>

<template>
  <div class="input-area">
    <SlashHelper class="composer-menu" :suggestions="suggestions" :active="active" :preview="preview" @pick="pickCommand" @example="pickExample" />
    <div v-if="queued" data-test="queued-message" class="composer-note flex min-w-0 items-center gap-2">
      <span class="flex-none font-medium">Queued</span>
      <span class="min-w-0 flex-1 truncate text-secondary">{{ queued }}</span>
      <BaseButton variant="ghost" size="sm" :class-name="TOOL_TOUCH" @click="emit('unqueue')">Remove</BaseButton>
    </div>
    <div class="composer" :class="{ 'is-compact': compact }" data-test="composer-actions">
      <div ref="moreRoot" data-test="composer-more" class="composer-more">
        <BaseButton variant="ghost" size="lg" icon="plus" icon-only label="More actions" aria-haspopup="dialog" :aria-expanded="moreOpen" :class-name="ROUND" @click="moreOpen = !moreOpen" />
        <Teleport to="body" :disabled="!compact">
          <div v-if="moreOpen" ref="morePanel">
            <PopoverPanel id="composer-more-panel" title="More actions" align="left" placement="above" width="sm:w-[340px]" @close="moreOpen = false">
              <div class="py-1">
                <button type="button" class="more-item" data-test="more-capabilities" @click="fromMore(() => emit('capabilities'))">
                  <Icon name="tool" size="sm" class-name="more-glyph" />
                  <span><span class="more-title">What I can do here</span><span class="more-hint">Ideas, every tool, and what is left to set up</span></span>
                </button>
                <button v-if="compact && settingsLabel" type="button" class="more-item" data-test="more-settings" :disabled="loading" @click="fromMore(() => emit('settings'))">
                  <Icon name="nav-models" size="sm" class-name="more-glyph" />
                  <span><span class="more-title">Agent and model</span><span class="more-hint">{{ settingsLabel }}</span></span>
                </button>
                <button type="button" class="more-item" data-test="more-command" :disabled="!canStartCommand || loading" @click="fromMore(startCommand)">
                  <span class="more-glyph" aria-hidden="true">/</span>
                  <span><span class="more-title">Start a command</span><span class="more-hint">/remind, /memory, /run …</span></span>
                </button>
                <button type="button" class="more-item" data-test="more-memory" :disabled="!canReview || loading" @click="fromMore(() => emit('review'))">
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
              </div>
            </PopoverPanel>
          </div>
        </Teleport>
      </div>
      <textarea
        ref="inputRef"
        aria-label="Message the assistant"
        :value="inputMessage"
        @input="emit('update:inputMessage', ($event.target as HTMLTextAreaElement).value)"
        @keydown="onKeydown"
        :placeholder="placeholder"
        class="chat-input"
        :class="{ 'is-expanded': expanded }"
        rows="1"
      ></textarea>
      <div class="composer-buttons">
        <slot name="tools" />
        <BaseButton
          v-if="isLongDraft"
          variant="ghost"
          size="lg"
          :icon="expanded && !compact ? 'chevron-down' : 'chevron-up'"
          icon-only
          :label="expandLabel"
          :aria-pressed="compact ? undefined : expanded"
          :class-name="ROUND"
          @click="toggleExpand"
        />
        <BaseButton v-if="loading && hasText" variant="primary" size="lg" icon="arrow-up" icon-only label="Queue message to send when the run finishes" :class-name="SEND" @click="emit('send')" />
        <BaseButton v-if="loading" variant="secondary" size="lg" icon="stop" icon-only label="Stop the run" :class-name="ROUND" @click="emit('cancel')" />
        <BaseButton v-else variant="primary" size="lg" icon="arrow-up" icon-only label="Send" :class-name="SEND" :disabled="!hasText" @click="emit('send')" />
      </div>
    </div>
    <!-- A long draft says how big it is on its own line, so it never crowds the controls. -->
    <span v-if="isLongDraft" data-test="draft-size" class="composer-note self-end tabular-nums">{{ draftSize }}</span>
    <p v-if="modelNote" data-test="model-note" class="composer-note m-0">{{ modelNote }}</p>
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
.input-area { @apply relative flex min-w-0 shrink-0 flex-col gap-1.5; }
.composer-note { @apply px-3 text-[length:var(--text-small)] text-muted; }
/* The command menu opens over the conversation, so the box under the cursor never moves. */
.composer-menu { @apply absolute inset-x-0 bottom-full z-20 mb-2 max-h-[45vh] overflow-y-auto; }

/* One box: the text over a row of controls; on a phone one row, + then the text then send. */
.composer {
  @apply grid items-end gap-x-1 rounded-[var(--radius-lg)] border border-control bg-surface-raised p-2 transition-colors duration-fast;
  grid-template: 'text text' auto 'more buttons' auto / auto minmax(0, 1fr);
}
.composer:focus-within { @apply border-text-muted; }
.composer.is-compact { grid-template: 'more text buttons' auto / auto minmax(0, 1fr) auto; }
.composer-more { @apply relative; grid-area: more; }
.composer-buttons { @apply flex min-w-0 items-center justify-end gap-1.5; grid-area: buttons; }

.chat-input { @apply block w-full resize-none border-0 bg-transparent px-2 pb-2 pt-1.5 text-[15px] leading-6 text-primary placeholder:text-faint focus:outline-none; grid-area: text; max-height: min(40vh, 18rem); overflow-y: auto; }
.is-compact .chat-input { @apply px-1 py-1.5; max-height: min(30vh, 9rem); }
/* The chat fills the page: leave room for its header and the latest messages. */
.chat-input.is-expanded { max-height: min(55vh, calc(100vh - 22rem)); }
/* 16px on a touch screen: below that the browser zooms the page when the box is focused. */
@media (pointer: coarse) { .chat-input { font-size: 16px; } }

.composer-round.composer-round { @apply relative h-9 w-9 rounded-full; box-shadow: none; }
.composer-round::after { content: ''; position: absolute; inset: -5px; } /* a 44px touch: the 1px border sits outside the box the inset counts from */
.composer-send.composer-send { @apply border-transparent bg-accent-brand text-on-accent; }
.composer-send.composer-send:active { transform: none; }
.composer-send.composer-send:disabled { @apply bg-surface-active text-muted opacity-100; }

.more-item { @apply flex min-h-[52px] w-full items-center gap-3 border-0 bg-transparent px-4 py-2 text-left text-primary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset disabled:opacity-50; cursor: pointer; }
.more-glyph { @apply w-5 flex-none text-center font-mono text-muted; }
.more-title { @apply block text-[length:var(--text-body)]; }
.more-hint { @apply block text-[length:var(--text-small)] text-faint; }
</style>
