<script setup lang="ts">
import { computed, useId } from "vue"
import InfoTip from "../display/InfoTip.vue"
import { INLINE_HINT_MAX } from "../../../constants/labels"

// A labelled form field: the label is bound to the control through the id the
// slot receives; hint and error are announced with it (aria-describedby).
// `tag` sits beside the label (e.g. where a value comes from). A short hint (a unit, a range) shows under the field; a longer one is an (i)
// beside the label, and stays in the page for a screen reader as the field's description. An error is always shown.
const props = defineProps<{ label: string; hint?: string; error?: string }>()
defineSlots<{ default(props: { id: string; describedBy: string; invalid: boolean }): unknown; tag?(): unknown }>()

const id = useId()
const hintId = `${id}-hint`
const tipped = computed(() => !!props.hint && !props.error && props.hint.length > INLINE_HINT_MAX)
</script>

<template>
  <div class="flex min-w-0 flex-col gap-1.5">
    <div v-if="$slots.tag" class="flex flex-wrap items-center justify-between gap-2">
      <span class="flex items-center gap-0.5">
        <label :for="id" class="text-[length:var(--text-small)] font-medium text-secondary">{{ label }}</label>
        <InfoTip v-if="tipped" :text="hint!" class="-my-1.5" />
      </span>
      <slot name="tag" />
    </div>
    <span v-else-if="tipped" class="flex items-center gap-0.5">
      <label :for="id" class="text-[length:var(--text-small)] font-medium text-secondary">{{ label }}</label>
      <InfoTip :text="hint!" class="-my-1.5" />
    </span>
    <label v-else :for="id" class="text-[length:var(--text-small)] font-medium text-secondary">{{ label }}</label>
    <slot :id="id" :described-by="hintId" :invalid="!!error" />
    <p v-if="error" :id="hintId" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
    <p v-else-if="hint" :id="hintId" :class="tipped ? 'sr-only' : 'm-0 text-[length:var(--text-small)] text-faint'">{{ hint }}</p>
  </div>
</template>
