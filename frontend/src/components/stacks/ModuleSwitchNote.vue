<script setup lang="ts">
import { ref, useId } from "vue"
import { MORE_ABOUT_THIS } from "../../constants/labels"
import { MODULE_SWITCHED_OFF_NOTE, MODULE_SWITCHED_ON_NOTE, MODULES_CHANGE_LABEL, MODULES_LINK_LABEL } from "../../constants/stacks"
import { toNetwork } from "../../router/routes"

// What a module's detail card shows where its switch used to be: whether it is on (in words), a link to the one place it is switched (the
// stack's Modules tab), all on one line, and the
// explanation the switch carried folded under an expander: seven modules repeat this, so it stays quiet.
defineProps<{ enabled: boolean; hint?: string; details?: string }>()

const id = useId()
const detailsId = `${id}-details`
const open = ref(false)
</script>

<template>
  <div class="flex min-w-0 flex-col gap-0.5" data-test="module-switch-note">
    <div class="flex flex-wrap items-center gap-x-3 text-[length:var(--text-small)]">
      <p class="m-0 text-secondary" data-test="module-switch-state">
        <span :class="enabled ? 'text-state-success' : 'text-muted'">{{ enabled ? MODULE_SWITCHED_ON_NOTE : MODULE_SWITCHED_OFF_NOTE }}</span>{{ ' ' }}<RouterLink :to="toNetwork('modules')" class="text-accent-info-text underline-offset-2 hover:underline">{{ enabled ? MODULES_CHANGE_LABEL : MODULES_LINK_LABEL }}</RouterLink>
      </p>
      <button
        v-if="hint || details"
        type="button"
        data-test="toggle-details"
        :aria-expanded="open"
        :aria-controls="detailsId"
        class="inline-flex min-h-11 items-center rounded-[var(--radius-sm)] text-accent-info-text underline-offset-2 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-focus-ring sm:min-h-8"
        @click="open = !open"
      >{{ MORE_ABOUT_THIS }}</button>
    </div>
    <div v-if="hint || details" v-show="open" :id="detailsId" class="flex flex-col gap-1 text-[length:var(--text-small)] text-muted">
      <p v-if="hint" class="m-0">{{ hint }}</p>
      <p v-if="details" data-test="toggle-details-text" class="m-0">{{ details }}</p>
    </div>
  </div>
</template>
