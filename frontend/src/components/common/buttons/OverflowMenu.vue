<script setup lang="ts">
import { ref, useId } from "vue"
import BaseButton from "./BaseButton.vue"
import PopoverPanel from "../layout/PopoverPanel.vue"
import { useDismissable } from "../../../composables/ui/useDismissable"
import type { OverflowMenuItem } from "../../../types/ui"

// One ⋯ button for actions that do not each need a button of their own: a popover from `sm` up, a bottom sheet on a phone (PopoverPanel). It only
// says which item was picked and closes; the owner of the actions does them and asks before anything is deleted. The button and every item are
// 44 px high on a phone. With no item it draws nothing, so a row whose actions do not apply shows no empty menu.
const props = withDefaults(defineProps<{ label: string; items: readonly OverflowMenuItem[]; dataTest?: string; align?: "left" | "right"; width?: string }>(), {
  dataTest: undefined,
  align: "right",
  width: "sm:w-[260px]",
})
const emit = defineEmits<{ (e: "select", id: string): void }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const panel = ref<HTMLElement | null>(null)
const panelId = useId()
useDismissable(root, open, panel)

function pick(item: OverflowMenuItem) {
  open.value = false
  emit("select", item.id)
}
const itemClass = (item: OverflowMenuItem) => ["justify-start max-sm:!h-11", item.danger ? "!text-state-error" : ""].join(" ")
</script>

<template>
  <div v-if="props.items.length" ref="root" class="relative">
    <BaseButton
      variant="ghost"
      icon="more"
      icon-only
      :label="label"
      class-name="max-sm:!h-11 max-sm:!w-11"
      aria-haspopup="dialog"
      :aria-expanded="open"
      :aria-controls="open ? panelId : undefined"
      :data-test="dataTest"
      @click="open = !open"
    />
    <div v-if="open" ref="panel">
      <PopoverPanel :id="panelId" :title="label" :align="align" :width="width" @close="open = false">
        <div class="flex flex-col gap-1 p-2">
          <div v-for="item in props.items" :key="item.id" :class="item.separated ? 'mt-1 border-t border-hairline pt-1' : ''" class="flex flex-col">
            <BaseButton size="sm" variant="ghost" :disabled="item.disabled" :class-name="itemClass(item)" :data-test="item.dataTest" @click="pick(item)">{{ item.label }}</BaseButton>
          </div>
        </div>
      </PopoverPanel>
    </div>
  </div>
</template>
