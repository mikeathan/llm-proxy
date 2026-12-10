<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import UnsavedTag from "../common/display/UnsavedTag.vue"

// The actions row every editable Settings section ends with: the unsaved
// marker, section-specific actions (slot), Discard and Save. It shows only while
// there is something to save (or a save is running or failed), so a page you are
// only reading has no buttons on it; while it shows it stays at the bottom of the
// screen, so Save is in reach under a long form. A failed save stays visible
// here, next to the button that caused it.
defineProps<{ dirty: boolean; saving?: boolean; saveLabel: string; error?: string }>()
defineEmits<{ (e: "save"): void; (e: "discard"): void }>()
defineSlots<{ default?(): unknown }>()
</script>

<template>
  <div v-if="dirty || saving || error" class="save-bar" data-test="settings-actions">
    <div class="flex flex-wrap items-center justify-end gap-2">
      <!-- On a phone the page title already says Unsaved changes, so the bar holds only the two buttons and stays one row. -->
      <UnsavedTag v-if="dirty" class="mr-auto max-sm:hidden" />
      <slot />
      <BaseButton variant="ghost" class-name="max-sm:!h-11" :disabled="!dirty || saving" @click="$emit('discard')">Discard changes</BaseButton>
      <BaseButton variant="primary" class-name="max-sm:!h-11" :loading="saving" :disabled="!dirty" @click="$emit('save')">{{ saveLabel }}</BaseButton>
    </div>
    <p v-if="error" role="alert" class="m-0 text-right text-[length:var(--text-small)] text-state-error">{{ error }}</p>
  </div>
</template>

<style scoped lang="postcss">
.save-bar {
  /* Below lg the bottom tabs are fixed over the page's last 3.5rem, so the bar stops above them. */
  @apply sticky bottom-0 z-10 flex flex-col gap-2 border-t border-hairline bg-surface py-3 max-lg:bottom-[calc(3.5rem+env(safe-area-inset-bottom))];
}
</style>
