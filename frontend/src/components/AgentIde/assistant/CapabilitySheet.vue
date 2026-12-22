<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import SearchInput from '../../common/forms/SearchInput.vue'
import ScrollStrip from '../../common/layout/ScrollStrip.vue'
import Icon from '../../icons/Icon.vue'
import CapabilityAsked from './CapabilityAsked.vue'
import CapabilityIdeas from './CapabilityIdeas.vue'
import CapabilityItems from './CapabilityItems.vue'
import CapabilityLook from './CapabilityLook.vue'
import {
  CAPABILITY_AREA_ICON, CAPABILITY_AREA_ICON_FALLBACK, CAPABILITY_FIND, CAPABILITY_IDEAS, CAPABILITY_IDEAS_HINT, CAPABILITY_IDEAS_LABEL, CAPABILITY_IDEAS_NONE,
  CAPABILITY_NAV_LABEL, CAPABILITY_NOTE, CAPABILITY_SETUP, CAPABILITY_SETUP_LABEL, CAPABILITY_TITLE, capabilityFindNone,
} from '../../../constants/capabilities'
import { findCapabilities } from '../../../utils/capabilities'
import { keepFocusInside } from '../../../utils/ui/keepFocusInside'
import type { CapabilityArea, CapabilityItem, CapabilityPanel } from '../../../types/capabilities'

// What the assistant can do here, opened from the home screen, the + menu, the header or the /can command: a bottom sheet on a phone, a panel on the
// right on a roomy screen. It opens on Ideas, the examples by what they are for; the other sections are the areas, one at a time, and what waits on the
// owner has a section of its own (ADR-0101, amended). The sections are a list at the side, or a strip that scrolls sideways on a phone. The search looks
// through all of them at once. It only reads.
// It is teleported to <body>: a fixed ancestor (the phone's chat box) is a stacking context, so a sheet left inside would sit under the bars.
const props = defineProps<{ open: boolean; panel: CapabilityPanel | null; loading: boolean; error: string; compact: boolean; workspaceId: string }>()
const emit = defineEmits<{ close: []; use: [text: string, tool?: string] }>()

let opener: HTMLElement | null = null
// A line was used: the message box gets the focus, not the control that opened the sheet.
let used = false
function useLine(text: string, tool?: string) {
  used = true
  if (tool) emit('use', text, tool)
  else emit('use', text)
  emit('close')
}
const dialog = ref<HTMLElement | null>(null)
const content = ref<HTMLElement | null>(null)

// It says aria-modal, so Tab must stay inside it (utils/ui/keepFocusInside).
const keepFocus = (e: KeyboardEvent) => keepFocusInside(dialog.value, e)

const areas = computed<CapabilityArea[]>(() => props.panel?.areas ?? [])
const needsYou = computed<CapabilityItem[]>(() => areas.value.flatMap((a) => (a.items ?? []).filter((i) => i.status === 'needs_you')))
const asked = computed(() => props.panel?.asked ?? [])
const sections = computed(() => [
  { id: CAPABILITY_IDEAS, title: CAPABILITY_IDEAS_LABEL, icon: 'thought', count: 0 },
  ...areas.value.map((a) => ({ id: a.id, title: a.title, icon: CAPABILITY_AREA_ICON[a.id] ?? CAPABILITY_AREA_ICON_FALLBACK, count: 0 })),
  ...(needsYou.value.length || asked.value.length ? [{ id: CAPABILITY_SETUP, title: CAPABILITY_SETUP_LABEL, icon: 'warning', count: needsYou.value.length }] : []),
])
const picked = ref(CAPABILITY_IDEAS)
// A panel read again may no longer have the section that was open.
const current = computed(() => (sections.value.some((s) => s.id === picked.value) ? picked.value : CAPABILITY_IDEAS))
const area = computed(() => areas.value.find((a) => a.id === current.value))

// The panel is a few dozen lines, so matching runs on each key press without a delay.
const query = ref('')
const searching = computed(() => !!query.value.trim())
const found = computed(() => (props.panel && searching.value ? findCapabilities(props.panel, query.value) : null))
function show(id: string) {
  query.value = ''
  picked.value = id
}
watch([current, searching], () => { if (content.value) content.value.scrollTop = 0 }, { flush: 'post' })

watch(
  () => props.open,
  async (open) => {
    if (open) {
      opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
      await nextTick()
      // On a phone the search would bring up the keyboard over the examples.
      dialog.value?.querySelector<HTMLElement>(props.compact ? '[data-test="capability-close"]' : 'input[type="search"]')?.focus()
    } else {
      show(CAPABILITY_IDEAS)
      if (!used) opener?.focus()
      used = false
      opener = null
    }
  },
)
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="fixed inset-0 z-50" data-test="capability-sheet" @keydown.escape.stop="emit('close')">
      <div class="absolute inset-0 bg-scrim/50" aria-hidden="true" @click="emit('close')"></div>
      <section
        ref="dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="CAPABILITY_TITLE"
        @keydown.tab="keepFocus"
        :class="[
          'absolute flex flex-col border-hairline bg-surface',
          compact ? 'inset-x-0 bottom-0 mx-auto h-[88%] max-w-[32rem] rounded-t-[var(--radius-lg)] border-t' : 'inset-y-0 right-0 w-[46rem] max-w-full border-l',
        ]"
      >
        <header class="flex flex-none items-center gap-2 py-2 pl-4 pr-2">
          <h2 class="m-0 min-w-0 flex-1 text-[length:var(--text-heading)] font-semibold text-primary">{{ CAPABILITY_TITLE }}</h2>
          <BaseButton data-test="capability-close" variant="ghost" size="lg" icon="close" icon-only label="Close" class-name="[@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11" @click="emit('close')" />
        </header>
        <p v-if="loading && !panel" role="status" class="m-0 px-4 text-muted">Loading…</p>
        <p v-else-if="error" role="alert" class="m-0 px-4 text-state-error">{{ error }}</p>
        <template v-else-if="panel">
          <div class="flex-none px-4 pb-2"><SearchInput v-model="query" :label="CAPABILITY_FIND" class="capability-find" data-test="capability-find" /></div>
          <div :class="['flex min-h-0 flex-1', compact ? 'flex-col' : '']">
            <component :is="compact ? ScrollStrip : 'nav'" :label="CAPABILITY_NAV_LABEL" :aria-label="CAPABILITY_NAV_LABEL" :current="current" :class="compact ? 'flex-none border-b border-hairline px-2' : 'flex w-48 flex-none flex-col overflow-y-auto px-2 pb-4'">
              <button
                v-for="s in sections" :key="s.id" type="button" :aria-current="!searching && current === s.id ? 'page' : undefined"
                :class="['section', compact ? 'section--strip' : 'section--side']" data-test="capability-section" @click="show(s.id)"
              >
                <Icon v-if="!compact" :name="s.icon" size="sm" class-name="flex-none text-faint" />
                <span class="whitespace-nowrap">{{ s.title }}</span>
                <span v-if="s.count" class="font-mono text-[length:var(--text-micro)] text-state-running" data-test="capability-section-count">{{ s.count }}</span>
              </button>
            </component>
            <div ref="content" :class="['flex min-h-0 min-w-0 flex-1 flex-col gap-5 overflow-y-auto px-4 pb-6', compact ? 'pt-4' : 'border-l border-hairline pt-1']" data-test="capability-content">
              <template v-if="found">
                <CapabilityIdeas :groups="found.ideas" @use="useLine" />
                <section v-for="a in found.areas" :key="a.id" class="flex flex-col gap-2" data-test="capability-area">
                  <h3 class="m-0 text-[length:var(--text-small)] font-semibold text-secondary">{{ a.title }}</h3>
                  <CapabilityItems :items="a.items" :workspace-id="workspaceId" expanded @navigate="emit('close')" @use="useLine" />
                </section>
                <p v-if="!found.ideas.length && !found.areas.length" role="status" class="m-0 text-muted" data-test="capability-find-none">{{ capabilityFindNone(query.trim()) }}</p>
              </template>
              <template v-else-if="current === CAPABILITY_IDEAS">
                <CapabilityLook :items="panel.look ?? []" @use="useLine" @navigate="emit('close')" />
                <p class="m-0 text-[length:var(--text-small)] text-muted">{{ panel.ideas?.length ? CAPABILITY_IDEAS_HINT : CAPABILITY_IDEAS_NONE }}</p>
                <CapabilityIdeas :groups="panel.ideas ?? []" @use="useLine" />
              </template>
              <template v-else-if="current === CAPABILITY_SETUP">
                <CapabilityItems v-if="needsYou.length" :items="needsYou" :workspace-id="workspaceId" @navigate="emit('close')" @use="useLine" />
                <CapabilityAsked v-if="asked.length" :asked="asked" :workspace-id="workspaceId" @navigate="emit('close')" />
                <p class="m-0 text-[length:var(--text-small)] text-muted">{{ CAPABILITY_NOTE }}</p>
              </template>
              <section v-else-if="area" :key="area.id" class="flex flex-col gap-3" data-test="capability-area">
                <p class="m-0 text-[length:var(--text-small)] text-muted">{{ area.summary }}</p>
                <CapabilityItems :items="area.items ?? []" :workspace-id="workspaceId" @navigate="emit('close')" @use="useLine" />
              </section>
            </div>
          </div>
        </template>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.capability-find :deep(input) { @apply h-11; }
.section { @apply inline-flex items-center gap-2 text-[length:var(--text-small)] text-secondary hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset; }
.section--side { @apply min-h-9 w-full rounded-[var(--radius-sm)] px-2 text-left hover:bg-surface-hover; }
.section--side[aria-current] { @apply bg-surface-active text-primary; }
.section--strip { @apply min-h-11 flex-none border-b-2 border-transparent px-2; }
.section--strip[aria-current] { @apply border-accent-brand text-primary; }
</style>
