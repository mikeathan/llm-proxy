<script setup lang="ts">
import { inject, useId } from "vue"
import SectionHeading from "./SectionHeading.vue"
import InfoTip from "../display/InfoTip.vue"
import { IN_DASHBOARD_CARD } from "../../../constants/dashboard"

// A raised region (tone, not a border, sets it apart from the page) with an optional
// numbered title and actions. `flush` drops the body padding for tables/lists; a
// flush panel keeps a faint rule under its title so the rows below read as a list.
// Inside a dashboard card the card is the panel (it draws the title, the arrow and the controls), so a Panel there draws only its content.
// `info` is the panel's explanation, kept behind an (i) beside the title instead of a paragraph in the body (in a dashboard card, in the body's top corner).
defineProps<{ title?: string; flush?: boolean; preserveCase?: boolean; info?: string }>()
defineSlots<{ default(): unknown; actions?(): unknown }>()
const titleId = useId()
const inCard = inject(IN_DASHBOARD_CARD, false)
</script>

<template>
  <!-- Inside a card the card draws the title, so an explanation is an (i) in the body's top corner, not a line of text. -->
  <div v-if="inCard" data-test="panel-body" :class="info ? 'relative' : ''">
    <InfoTip v-if="info" :text="info" :label="title ? `About ${title}` : 'More information'" align="right" class="absolute right-0 top-0 z-10" />
    <slot />
  </div>
  <section
    v-else
    :aria-labelledby="title ? titleId : undefined"
    class="relative min-w-0 rounded-[var(--radius-md)] bg-surface-raised"
  >
    <header
      v-if="title"
      :class="['flex min-h-11 flex-wrap items-center justify-between gap-2 px-4 py-2', flush ? 'border-b border-hairline/60' : '']"
    >
      <SectionHeading v-if="!info" :id="titleId" :preserve-case="preserveCase">{{ title }}</SectionHeading>
      <!-- With an explanation the (i) sits beside the title; a panel without one is drawn exactly as before. -->
      <div v-else class="flex min-w-0 items-center gap-1">
        <SectionHeading :id="titleId" :preserve-case="preserveCase">{{ title }}</SectionHeading>
        <InfoTip :text="info" :label="`About ${title}`" />
      </div>
      <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2"><slot name="actions" /></div>
    </header>
    <div data-test="panel-body" :class="flush ? '' : 'p-4'"><slot /></div>
  </section>
</template>
