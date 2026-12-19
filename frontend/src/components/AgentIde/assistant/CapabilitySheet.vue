<script setup lang="ts">
import { keepFocusInside } from '../../../utils/ui/keepFocusInside'
import { computed, nextTick, ref, watch } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import Icon from '../../icons/Icon.vue'
import CapabilityItems from './CapabilityItems.vue'
import CapabilityLook from './CapabilityLook.vue'
import { RouterLink } from 'vue-router'
import CapabilityNeeds from './CapabilityNeeds.vue'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute } from '../../../utils/capabilities'
import {
  CAPABILITY_AREA_ICON,
  CAPABILITY_AREA_ICON_FALLBACK,
  CAPABILITY_ASKED_HINT,
  CAPABILITY_ASKED_TITLE,
  CAPABILITY_FIND,
  CAPABILITY_NOTE,
  CAPABILITY_TITLE,
  capabilityFindNone,
} from '../../../constants/capabilities'
import type { CapabilityArea, CapabilityItem, CapabilityPanel } from '../../../types/capabilities'

// What the assistant can do here, opened from the home screen's button, the + menu, the header or the /can command: a bottom sheet on a
// phone, a panel on the right on a roomy screen. Above the areas, one quiet line says how many things are worth a look (ADR-0101). The areas
// start closed, each with its count and a dot when one of its lines waits on the owner. A find box narrows every area to the lines that
// match, opens them, and unfolds each line. It only reads.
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

// It says aria-modal, so Tab must stay inside it (utils/ui/keepFocusInside).
const keepFocus = (e: KeyboardEvent) => keepFocusInside(dialog.value, e)


// The find box. The panel is a few dozen lines, so matching runs on each key press without a delay.
const query = ref('')
const needle = computed(() => query.value.trim().toLowerCase())
const hasText = (q: string, ...texts: (string | undefined)[]) => texts.some((t) => !!t && t.toLowerCase().includes(q))
function matches(item: CapabilityItem, q: string): boolean {
  const hints = (item.more ?? []).flatMap((m) => [m.say, m.note])
  return [item.label, item.try, item.detail, item.fix, ...hints].some((t) => !!t && t.toLowerCase().includes(q))
}
const shownAreas = computed<CapabilityArea[]>(() => {
  const areas = props.panel?.areas ?? []
  const q = needle.value
  if (!q) return areas
  // An area that matches by its own name or summary shows all its lines ("network" finds the Network area); otherwise only the lines that match.
  return areas.map((a) => (hasText(q, a.title, a.summary) ? a : { ...a, items: a.items.filter((i) => matches(i, q)) })).filter((a) => a.items.length > 0)
})
// The lines that wait on the owner, from every area, for the one quiet line above the areas.
const needsYou = computed<CapabilityItem[]>(() => (props.panel?.areas ?? []).flatMap((a) => a.items.filter((i) => i.status === 'needs_you')))
const readyIn = (a: CapabilityArea) => (a.items ?? []).filter((i) => i.status === 'ready').length
const waitsIn = (a: CapabilityArea) => (a.items ?? []).some((i) => i.status === 'needs_you')
const summary = computed(() => (props.panel ? `${props.panel.ready} ready · ${props.panel.needs_you} need you${props.panel.off ? ` · ${props.panel.off} off` : ''}` : ''))

watch(
  () => props.open,
  async (open) => {
    if (open) {
      opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
      await nextTick()
      document.querySelector<HTMLElement>('[data-test="capability-close"]')?.focus()
    } else {
      query.value = ''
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
          compact ? 'inset-x-0 bottom-0 mx-auto h-[78%] max-w-[32rem] rounded-t-[var(--radius-lg)] border-t' : 'inset-y-0 right-0 w-[24rem] max-w-full border-l',
        ]"
      >
        <header class="flex flex-none items-center gap-2 py-1 pl-4 pr-2">
          <h2 class="m-0 text-[length:var(--text-body)] font-semibold text-primary">{{ CAPABILITY_TITLE }}</h2>
          <span class="min-w-0 flex-1 truncate font-mono text-[length:var(--text-micro)] text-muted">{{ summary }}</span>
          <BaseButton data-test="capability-close" variant="ghost" size="lg" icon="close" icon-only label="Close" class-name="[@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11" @click="emit('close')" />
        </header>
        <div class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-4 pb-4">
          <p v-if="loading && !panel" role="status" class="m-0 text-muted">Loading…</p>
          <p v-else-if="error" role="alert" class="m-0 text-state-error">{{ error }}</p>
          <template v-else-if="panel">
            <input
              v-model="query"
              type="search"
              class="form-control min-h-11 flex-none"
              :placeholder="CAPABILITY_FIND"
              :aria-label="CAPABILITY_FIND"
              autocomplete="off"
              data-test="capability-find"
            />
            <CapabilityLook v-if="!needle" :items="panel.look ?? []" @use="useLine" @navigate="emit('close')" />
            <CapabilityNeeds v-if="!needle" :items="needsYou" :workspace-id="workspaceId" @use="useLine" @navigate="emit('close')" />
            <p v-if="needle && !shownAreas.length" role="status" class="m-0 text-muted" data-test="capability-find-none">{{ capabilityFindNone(query.trim()) }}</p>
            <details v-for="area in shownAreas" :key="area.id" :open="!!needle" class="capability-area" data-test="capability-area">
              <summary class="flex min-h-14 cursor-pointer list-none items-center gap-3 px-3 py-2">
                <Icon :name="CAPABILITY_AREA_ICON[area.id] ?? CAPABILITY_AREA_ICON_FALLBACK" size="md" class-name="flex-none text-secondary" />
                <span class="min-w-0 flex-1 truncate text-primary" :title="area.summary">{{ area.title }}</span>
                <span v-if="waitsIn(area)" aria-hidden="true" class="h-1.5 w-1.5 flex-none rounded-full bg-state-running" data-test="capability-area-waits"></span>
                <span class="flex-none font-mono text-[length:var(--text-micro)] text-muted" data-test="capability-area-count">{{ readyIn(area) }}<span class="sr-only"> ready</span></span>
                <Icon name="chevron-down" size="sm" class-name="chevron flex-none text-muted" />
              </summary>
              <div class="px-3 pb-1"><p class="m-0 text-[length:var(--text-small)] text-muted">{{ area.summary }}</p><CapabilityItems :items="area.items" :workspace-id="workspaceId" :expanded="!!needle" @navigate="emit('close')" @use="useLine" /></div>
            </details>
            <details v-if="panel.asked?.length && !needle" class="capability-area" data-test="capability-asked">
              <summary class="flex min-h-14 cursor-pointer list-none items-center gap-3 px-3 py-2">
                <span class="flex min-w-0 flex-1 flex-col">
                  <span class="font-semibold text-primary">{{ CAPABILITY_ASKED_TITLE }}</span>
                  <span class="truncate text-[length:var(--text-small)] text-muted">{{ panel.asked.length }} {{ panel.asked.length === 1 ? 'thing' : 'things' }}</span>
                </span>
                <Icon name="chevron-down" size="sm" class-name="chevron flex-none text-muted" />
              </summary>
              <div class="flex flex-col gap-2 px-3 pb-3">
                <p class="m-0 text-[length:var(--text-small)] text-muted">{{ CAPABILITY_ASKED_HINT }}</p>
                <ul class="m-0 flex list-none flex-col gap-1 p-0">
                  <li v-for="a in panel.asked" :key="a.text" class="flex flex-wrap items-baseline justify-between gap-x-3 text-[length:var(--text-small)]">
                    <span class="text-secondary">{{ a.text }}</span><span class="font-mono text-muted">×{{ a.count }}</span>
                    <RouterLink v-if="a.fix_to" :to="capabilityFixRoute(a.fix_to, workspaceId)" class="inline-flex min-h-11 w-full items-center text-accent-info-text underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2" data-test="capability-asked-link" @click="emit('close')">{{ CAPABILITY_FIX_LABEL[a.fix_to] }}</RouterLink>
                  </li>
                </ul>
              </div>
            </details>
            <p class="m-0 pt-2 text-[length:var(--text-small)] text-muted">{{ CAPABILITY_NOTE }}</p>
          </template>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.capability-area { @apply rounded-[var(--radius-md)] border border-strong; }
.capability-area > summary::-webkit-details-marker { display: none; }
.capability-area[open] .chevron { transform: rotate(180deg); }
</style>
