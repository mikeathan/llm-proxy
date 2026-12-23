<script setup lang="ts">
import { inject, useId } from "vue"
import SectionHeading from "./SectionHeading.vue"
import InfoTip from "../display/InfoTip.vue"
import { IN_DASHBOARD_CARD } from "../../../constants/dashboard"

// A raised region (tone, not a border, sets it apart from the page) with an optional
// numbered title and actions. `flush` drops the body padding for tables/lists; a
// flush panel keeps a faint rule under its title so the rows below read as a list.
// Inside a dashboard card the card is the panel (it draws the title, the arrow and the controls), so a Panel there draws only its content.
// The `title` slot draws the title in place of the plain text (a dashboard card's title is the link to its page); it defaults to `title`.
// `info` is the panel's explanation, kept behind an (i) beside the title instead of a paragraph in the body (in a dashboard card, in the body's top corner).
// `fill` keeps the panel at the height it is given: the header stays, and the body takes the rest and scrolls (`scroll`) when its content is longer.
defineProps<{ title?: string; flush?: boolean; preserveCase?: boolean; info?: string; fill?: 'grow' | 'scroll' }>()
defineSlots<{ default(): unknown; actions?(): unknown; title?(): unknown }>()
const titleId = useId()
const place = inject(IN_DASHBOARD_CARD, false)
const inCard = place === true
// One of several sections of a card: it keeps its title, and on a phone not its side padding, which would take the width twice.
const inSections = place === "sections"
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
    :class="['relative min-w-0 rounded-[var(--radius-md)] bg-surface-raised', fill ? 'flex h-full flex-col' : '']"
  >
    <header
      v-if="title"
      :class="['flex min-h-11 flex-wrap items-center justify-between gap-2 px-4 py-2', inSections ? 'max-sm:px-0' : '', flush ? 'border-b border-hairline/60' : '']"
    >
      <!-- A title drawn by the slot may be a link: on a phone the heading gets room around it (padding taken back by margin), so the link's 44 px
           target is not cut by the heading's truncation. -->
      <SectionHeading v-if="!info" :id="titleId" :preserve-case="preserveCase" :class="$slots.title ? 'max-sm:-my-3.5 max-sm:py-3.5' : ''"><slot name="title">{{ title }}</slot></SectionHeading>
      <!-- With an explanation the (i) sits beside the title; a panel without one is drawn exactly as before. -->
      <div v-else class="flex min-w-0 items-center gap-1">
        <SectionHeading :id="titleId" :preserve-case="preserveCase"><slot name="title">{{ title }}</slot></SectionHeading>
        <InfoTip :text="info" :label="`About ${title}`" />
      </div>
      <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2"><slot name="actions" /></div>
    </header>
    <div data-test="panel-body" :class="[flush ? '' : inSections ? 'p-4 max-sm:px-0' : 'p-4', fill ? 'min-h-0 flex-1' : '', fill === 'scroll' ? 'overflow-y-auto overscroll-contain [container-type:size]' : '']"><slot /></div>
  </section>
</template>
