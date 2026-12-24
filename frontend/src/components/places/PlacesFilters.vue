<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import CheckboxGroup from "../common/forms/CheckboxGroup.vue"
import PopoverPanel from "../common/layout/PopoverPanel.vue"
import { useDismissable } from "../../composables/ui/useDismissable"
import { FILTERS_CLEAR, FILTERS_HOURS, FILTERS_LABEL, FILTERS_NOTE, FILTERS_TITLE } from "../../constants/places"
import type { PlacesNeed } from "../../types/places"

// What a place must have to be shown. The button says how many filters are on, because a short list with a forgotten filter looks like an empty town.
const props = defineProps<{ flat?: boolean; needs: PlacesNeed[]; chosen: string[]; check: boolean }>()
const emit = defineEmits<{ "update:chosen": [ids: string[]]; "update:check": [on: boolean] }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
useDismissable(root, open)
const words = computed(() => (props.chosen.length ? `${FILTERS_LABEL} (${props.chosen.length})` : FILTERS_LABEL))
const options = computed(() => props.needs.map((n) => ({ value: n.id, label: n.label })))
</script>

<template>
  <div ref="root" class="relative flex-none">
    <BaseButton :variant="chosen.length ? 'primary' : 'secondary'" :icon="flat ? 'filter' : undefined" :aria-label="flat ? words : undefined" :title="flat ? words : undefined" :aria-expanded="open" aria-haspopup="dialog" data-test="places-filters" @click="open = !open">
      {{ flat ? chosen.length || "" : words }}
    </BaseButton>
    <PopoverPanel v-if="open" id="places-filters" :title="FILTERS_TITLE" width="sm:w-[380px]" @close="open = false">
      <div class="flex flex-col gap-3 p-3">
        <CheckboxGroup :model-value="chosen" :options="options" :label="FILTERS_TITLE" @update:model-value="emit('update:chosen', $event)" />
        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-hairline pt-3">
          <BaseToggle :model-value="check" :label="FILTERS_HOURS" @update:model-value="emit('update:check', $event)" />
          <BaseButton v-if="chosen.length" size="sm" variant="ghost" @click="emit('update:chosen', [])">{{ FILTERS_CLEAR }}</BaseButton>
        </div>
        <p class="m-0 text-[length:var(--text-small)] text-muted">{{ FILTERS_NOTE }}</p>
      </div>
    </PopoverPanel>
  </div>
</template>
