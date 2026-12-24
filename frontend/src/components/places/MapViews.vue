<script setup lang="ts">
import { computed, nextTick, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import { MAP_3D, MAP_3D_LABEL, MAP_VIEWS, MAP_VIEWS_LABEL } from "../../constants/places"
import { useDismissable } from "../../composables/ui/useDismissable"
import type { MapLook, MapViewId } from "../../types/places"

// What the map is looked at as, and the switch to 3D, in one small bar on the map itself. On a phone the bar would
// cover the map's width, so it waits behind one button that says which view is on.
const props = defineProps<{ look: MapLook }>()
const emit = defineEmits<{ "update:look": [look: MapLook] }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
useDismissable(root, open)
const current = computed(() => MAP_VIEWS.find((v) => v.value === props.look.view)?.label ?? "")
// The button and the bar take each other's place, so the keyboard is handed on from one to the other.
async function openBar() {
  open.value = true
  await nextTick()
  root.value?.querySelector<HTMLElement>('[aria-checked="true"]')?.focus({ preventScroll: true })
}
async function pick(look: MapLook) {
  emit("update:look", look)
  if (!open.value) return
  open.value = false
  await nextTick()
  root.value?.querySelector<HTMLElement>('[data-test="map-views-open"]')?.focus({ preventScroll: true })
}
</script>

<template>
  <div ref="root">
    <BaseButton v-if="!open" variant="secondary" icon="nav-models" :aria-label="`${MAP_VIEWS_LABEL}: ${current}`" aria-expanded="false" class-name="!border-hairline !bg-canvas !font-sans sm:hidden" data-test="map-views-open" @click="openBar">{{ current }}</BaseButton>
    <div :class="['flex items-center gap-0.5 rounded-[var(--radius-md)] border border-hairline bg-canvas p-1 max-sm:py-2', { 'max-sm:hidden': !open }]" data-test="map-views">
      <SegmentedControl
        :model-value="look.view" :options="[...MAP_VIEWS]" :label="MAP_VIEWS_LABEL" variant="compact"
        @update:model-value="pick({ ...props.look, view: $event as MapViewId })"
      />
      <button
        type="button" :aria-pressed="look.threeD" :aria-label="MAP_3D_LABEL" :title="MAP_3D_LABEL" data-test="map-3d"
        :class="['relative ml-0.5 h-7 rounded-[var(--radius-sm)] border px-2 text-[length:var(--text-small)] font-medium transition-colors duration-fast before:absolute before:inset-x-0 before:-inset-y-2 before:content-[\'\'] focus-visible:outline-none focus-visible:ring-2',
          look.threeD ? 'border-text-primary bg-text-primary text-inverse' : 'border-control text-muted hover:bg-surface-hover hover:text-primary']"
        @click="pick({ ...props.look, threeD: !props.look.threeD })"
      >{{ MAP_3D }}</button>
    </div>
  </div>
</template>
