<script setup lang="ts">
import { computed, ref, useId } from "vue"
import { useDismissable } from "../../../composables/ui/useDismissable"

// The one way to keep an explanation out of the way until it is wanted: a small (i) beside a title or a row. It opens on hover (a mouse), on a
// tap or a press of Enter or Space (touch and keyboard), and closes on Escape or a press elsewhere. The text is tied to the button
// (aria-describedby), so a screen reader hears it. Use it for what explains how something works; a problem, an empty state's next step and the
// question before a destructive action stay in the page, where nobody has to find them. The mark stays small on a phone so that it does not push its row apart: an invisible layer around it makes the tap area 44 px. There the text opens as a card at the bottom of the screen.
const props = withDefaults(defineProps<{ text: string; label?: string; align?: "left" | "right" }>(), { label: "More information", align: "left" })

const root = ref<HTMLElement | null>(null)
const hovering = ref(false)
const pinned = ref(false)
const visible = computed(() => hovering.value || pinned.value)
const id = useId()
// useDismissable closes by writing false to the ref it watches; one write must clear both reasons for showing.
const dismissable = computed({ get: () => visible.value, set: (v: boolean) => { if (!v) { hovering.value = false; pinned.value = false } } })
useDismissable(root, dismissable)

// A mouse hovers; a finger or pen does not, so only the pointer type "mouse" opens on pointerenter (a touch would open and then close on its own tap).
const hover = (e: PointerEvent, on: boolean) => { if (e.pointerType === "mouse") hovering.value = on }
</script>

<template>
  <span ref="root" class="relative inline-flex align-middle" data-test="info-tip" @pointerenter="hover($event, true)" @pointerleave="hover($event, false)">
    <button
      type="button"
      :aria-label="props.label"
      :aria-expanded="visible"
      :aria-describedby="visible ? id : undefined"
      class="relative inline-flex h-6 w-6 max-sm:z-[1] items-center justify-center rounded-full text-muted hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring max-sm:before:absolute max-sm:before:-inset-2.5"
      data-test="info-tip-button"
      @click="pinned = !pinned"
    >
      <svg viewBox="0 0 16 16" fill="currentColor" class="h-4 w-4" aria-hidden="true">
        <path d="M8 1a7 7 0 1 0 0 14A7 7 0 0 0 8 1ZM7 5.5a1 1 0 1 1 2 0 1 1 0 0 1-2 0ZM9 11a1 1 0 0 1-2 0V7a1 1 0 0 1 2 0v4Z" />
      </svg>
    </button>
    <span
      v-if="visible"
      :id="id"
      role="tooltip"
      :class="[
        'z-30 max-sm:z-50 whitespace-normal rounded-[var(--radius-sm)] border border-strong bg-surface p-3 text-left text-[length:var(--text-small)] font-sans font-normal normal-case tracking-normal text-secondary',
        'sm:absolute sm:top-full sm:mt-1 sm:w-72',
        props.align === 'right' ? 'sm:right-0' : 'sm:left-0',
        'max-sm:fixed max-sm:inset-x-3 max-sm:bottom-3',
      ]"
      data-test="info-tip-text"
    >{{ props.text }}</span>
  </span>
</template>
