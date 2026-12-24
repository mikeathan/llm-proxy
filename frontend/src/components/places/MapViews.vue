<script setup lang="ts">
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import { MAP_3D, MAP_3D_LABEL, MAP_VIEWS, MAP_VIEWS_LABEL } from "../../constants/places"
import type { MapLook, MapViewId } from "../../types/places"

// What the map is looked at as, and the switch to 3D, in one small bar on the map itself.
const props = defineProps<{ look: MapLook }>()
const emit = defineEmits<{ "update:look": [look: MapLook] }>()
</script>

<template>
  <div class="flex items-center gap-0.5 rounded-[var(--radius-sm)] border border-control bg-canvas p-0.5" data-test="map-views">
    <SegmentedControl
      :model-value="look.view" :options="[...MAP_VIEWS]" :label="MAP_VIEWS_LABEL" variant="compact"
      @update:model-value="emit('update:look', { ...props.look, view: $event as MapViewId })"
    />
    <button
      type="button" :aria-pressed="look.threeD" :aria-label="MAP_3D_LABEL" :title="MAP_3D_LABEL" data-test="map-3d"
      :class="['relative ml-0.5 h-7 rounded-[var(--radius-sm)] border px-2 text-[length:var(--text-small)] font-medium transition-colors duration-fast before:absolute before:inset-x-0 before:-inset-y-2 before:content-[\'\'] focus-visible:outline-none focus-visible:ring-2',
        look.threeD ? 'border-text-primary bg-text-primary text-inverse' : 'border-control text-muted hover:bg-surface-hover hover:text-primary']"
      @click="emit('update:look', { ...props.look, threeD: !props.look.threeD })"
    >{{ MAP_3D }}</button>
  </div>
</template>
