<script setup lang="ts">
import { ref } from "vue"
import BaseButton from "../../common/buttons/BaseButton.vue"
import { PANEL_DELETE, PANEL_SETTINGS } from "../../../constants/panels"
import { WIDGET_CHANGE, WIDGET_FORGET, WIDGET_NOTE, WIDGET_SETTINGS_HINT, WIDGET_START_AGAIN } from "../../../constants/widgets"

// The foot of the dashboard card of a widget with no readings (one that has some keeps the panel's own foot). It reads nothing, so there is no reading time or refresh: only Start again, and its settings (change it
// through the assistant, delete it).
defineProps<{ narrow: boolean; busy: boolean; canChange: boolean }>()
const emit = defineEmits<{ restart: []; change: []; forget: []; delete: [] }>()
const open = ref(false)
</script>

<template>
  <div class="flex justify-end gap-1 border-t border-hairline pt-2" data-test="widget-card-footer">
    <BaseButton variant="ghost" size="sm" :icon="narrow ? 'refresh' : undefined" :icon-only="narrow" :label="WIDGET_START_AGAIN" :disabled="busy" data-test="widget-card-restart" @click="emit('restart')">{{ WIDGET_START_AGAIN }}</BaseButton>
    <BaseButton variant="ghost" size="sm" :icon="narrow ? 'nav-settings' : undefined" :icon-only="narrow" :label="PANEL_SETTINGS" :aria-expanded="open" data-test="widget-card-settings" @click="open = !open">{{ PANEL_SETTINGS }}</BaseButton>
  </div>
  <div v-if="open" class="flex flex-col gap-2 rounded-[var(--radius-md)] bg-canvas p-3" data-test="widget-card-settings-form">
    <p class="m-0 text-[length:var(--text-micro)] text-faint">{{ WIDGET_NOTE }} {{ WIDGET_SETTINGS_HINT }}</p>
    <div class="flex flex-wrap gap-2">
      <BaseButton v-if="canChange" variant="secondary" size="sm" :disabled="busy" data-test="widget-card-change" @click="open = false; emit('change')">{{ WIDGET_CHANGE }}</BaseButton>
      <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="widget-card-forget" @click="open = false; emit('forget')">{{ WIDGET_FORGET }}</BaseButton>
      <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="widget-card-delete" @click="emit('delete')">{{ PANEL_DELETE }}</BaseButton>
    </div>
  </div>
</template>
