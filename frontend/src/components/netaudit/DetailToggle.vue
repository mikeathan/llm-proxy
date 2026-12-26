<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import { useNetauditViewMode } from "../../composables/netaudit/useNetauditViewMode"
import { DETAIL_TOGGLE_LABEL } from "../../constants/netaudit"

// More or less technical detail, for Network and Radio: one icon button that stays pressed while the detail shows. It replaced a pair of words
// (Simple, Advanced), which took a row of its own on a phone. The choice is remembered and shared by every screen that has the button.
const { advanced, set } = useNetauditViewMode()
</script>

<template>
  <BaseButton
    variant="ghost" size="lg" icon="details" icon-only :label="DETAIL_TOGGLE_LABEL" :aria-pressed="advanced" data-test="detail-toggle"
    :class-name="advanced ? '!bg-surface-active !text-primary' : ''" @click="set(advanced ? 'simple' : 'advanced')"
  />
</template>
