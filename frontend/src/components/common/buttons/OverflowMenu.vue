<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useId, watch } from "vue"
import BaseButton from "./BaseButton.vue"
import PopoverPanel from "../layout/PopoverPanel.vue"
import { useDismissable } from "../../../composables/ui/useDismissable"
import type { OverflowMenuItem } from "../../../types/ui"

// One ⋯ button for actions that do not each need a button of their own: a popover from `sm` up, a bottom sheet on a phone (PopoverPanel). It only
// says which item was picked and closes; the owner of the actions does them and asks before anything is deleted. The button and every item are
// 44 px high on a phone. With no item it draws nothing, so a row whose actions do not apply shows no empty menu.
// `floating` draws the popover on <body>, for a button inside a list that scrolls and would cut it off: it opens on the side with room, takes focus (it is
// far from its button in Tab order) and closes when anything scrolls.
const props = withDefaults(defineProps<{ label: string; items: readonly OverflowMenuItem[]; dataTest?: string; align?: "left" | "right"; width?: string; floating?: boolean }>(), {
  dataTest: undefined,
  align: "right",
  width: "sm:w-[260px]",
  floating: false,
})
const emit = defineEmits<{ (e: "select", id: string): void }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const panel = ref<HTMLElement | null>(null)
const panelId = useId()
useDismissable(root, open, panel)

const anchor = ref<Record<string, string>>({})
const placement = ref<"below" | "above">("below")
const ROOM_PER_ITEM = 34
const PANEL_CHROME = 40
const shut = () => { open.value = false }
function place() {
  const box = root.value?.getBoundingClientRect()
  if (!box) return
  placement.value = window.innerHeight - box.bottom < props.items.length * ROOM_PER_ITEM + PANEL_CHROME ? "above" : "below"
  anchor.value = { left: `${box.left}px`, top: `${box.top}px`, width: `${box.width}px`, height: `${box.height}px` }
}
const stopWatching = () => {
  window.removeEventListener("scroll", shut, true)
  window.removeEventListener("resize", shut)
}
let panelHadFocus = false
watch(open, async (isOpen) => {
  if (!props.floating) return
  if (!isOpen) {
    stopWatching()
    if (panelHadFocus) root.value?.querySelector("button")?.focus()
    panelHadFocus = false
    return
  }
  place()
  await nextTick()
  panel.value?.querySelector<HTMLElement>("[data-menu-item] button:not([disabled])")?.focus({ preventScroll: true })
  panelHadFocus = true
  window.addEventListener("scroll", shut, true)
  window.addEventListener("resize", shut)
})
onBeforeUnmount(stopWatching)

function pick(item: OverflowMenuItem) {
  open.value = false
  emit("select", item.id)
}
const itemClass = (item: OverflowMenuItem) => ["max-sm:!h-11", props.floating ? "!justify-start !font-sans !text-[length:var(--text-body)] sm:!h-8" : "justify-start", item.danger ? "!text-state-error" : ""].join(" ")
</script>

<template>
  <div v-if="props.items.length" ref="root" class="relative">
    <BaseButton
      variant="ghost"
      icon="more"
      icon-only
      :label="label"
      aria-haspopup="dialog"
      :aria-expanded="open"
      :aria-controls="open ? panelId : undefined"
      :data-test="dataTest"
      @click="open = !open"
    />
    <Teleport to="body" :disabled="!floating">
    <div v-if="open" ref="panel" :class="floating ? 'pointer-events-none fixed z-50 [&>*]:pointer-events-auto' : ''" :style="floating ? anchor : undefined">
      <PopoverPanel :id="panelId" :title="label" :align="align" :width="width" :placement="placement" :plain="floating" @close="open = false">
        <div class="flex flex-col gap-1 p-2">
          <div v-for="item in props.items" :key="item.id" data-menu-item :class="item.separated ? 'mt-1 border-t border-hairline pt-1' : ''" class="flex flex-col">
            <BaseButton size="sm" variant="ghost" :disabled="item.disabled" :class-name="itemClass(item)" :data-test="item.dataTest" @click="pick(item)">{{ item.label }}</BaseButton>
          </div>
        </div>
      </PopoverPanel>
    </div>
    </Teleport>
  </div>
</template>
