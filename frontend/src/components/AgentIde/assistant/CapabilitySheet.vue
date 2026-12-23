<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import BaseButton from '../../common/buttons/BaseButton.vue'
import SearchInput from '../../common/forms/SearchInput.vue'
import SegmentedControl from '../../common/forms/SegmentedControl.vue'
import Icon from '../../icons/Icon.vue'
import CapabilityAsked from './CapabilityAsked.vue'
import CapabilityIdeas from './CapabilityIdeas.vue'
import CapabilityItems from './CapabilityItems.vue'
import CapabilityLook from './CapabilityLook.vue'
import {
  CAPABILITY_AREA_ICON, CAPABILITY_AREA_ICON_FALLBACK, CAPABILITY_BACK, CAPABILITY_EVERYTHING, CAPABILITY_EVERYTHING_LABEL, CAPABILITY_FIND, CAPABILITY_FIND_SHORT, CAPABILITY_IDEAS, CAPABILITY_IDEAS_HINT, CAPABILITY_IDEAS_LABEL, CAPABILITY_IDEAS_NONE,
  CAPABILITY_NAV_LABEL, CAPABILITY_NOTE, CAPABILITY_SETUP, CAPABILITY_SETUP_LABEL, CAPABILITY_TITLE, capabilityFindNone,
} from '../../../constants/capabilities'
import { findCapabilities } from '../../../utils/capabilities'
import { keepFocusInside } from '../../../utils/ui/keepFocusInside'
import type { CapabilityArea, CapabilityItem, CapabilityPanel } from '../../../types/capabilities'

// What the assistant can do here, opened from the new chat, the + menu or the /can command (ADR-0101, ADR-0168). On a roomy screen a window in the
// middle: the search and every section down its left side, the chosen one beside it. On a phone a bottom sheet with two tabs: Ideas, the examples by what
// they are for, and Everything, a list of the sections that opens one at a time with a way back. What waits on the owner has a section of its own. The
// search looks through all of them at once. It only reads.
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
const ideasSection = { id: CAPABILITY_IDEAS, title: CAPABILITY_IDEAS_LABEL, icon: 'thought', count: 0, summary: '' }
const parts = computed(() => [
  ...areas.value.map((a) => ({ id: a.id, title: a.title, icon: CAPABILITY_AREA_ICON[a.id] ?? CAPABILITY_AREA_ICON_FALLBACK, count: 0, summary: a.summary })),
  ...(needsYou.value.length || asked.value.length ? [{ id: CAPABILITY_SETUP, title: CAPABILITY_SETUP_LABEL, icon: 'warning', count: needsYou.value.length, summary: CAPABILITY_NOTE }] : []),
])
const picked = ref(CAPABILITY_IDEAS)
// A panel read again may no longer have the section that was open; the list of sections is a place of its own only on a phone.
const current = computed(() => (parts.value.some((s) => s.id === picked.value) || (props.compact && picked.value === CAPABILITY_EVERYTHING) ? picked.value : CAPABILITY_IDEAS))
const part = computed(() => parts.value.find((s) => s.id === current.value))
const TABS = [{ value: CAPABILITY_IDEAS, label: CAPABILITY_IDEAS_LABEL }, { value: CAPABILITY_EVERYTHING, label: CAPABILITY_EVERYTHING_LABEL }]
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
// On a phone the row or the back button that was pressed leaves the page, so the focus goes to what replaced it.
async function step(id: string, focus: string) {
  show(id)
  await nextTick()
  dialog.value?.querySelector<HTMLElement>(focus)?.focus()
}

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
          compact ? 'inset-x-0 bottom-0 h-[90%] rounded-t-[var(--radius-lg)] border-t' : 'window rounded-[var(--radius-lg)] border shadow-lg',
        ]"
      >
        <header :class="['flex flex-none items-center gap-1 py-2 pr-2', compact && part && !searching ? 'pl-1' : 'pl-5']">
          <BaseButton v-if="compact && part && !searching" data-test="capability-back" variant="ghost" size="lg" icon="chevron-left" icon-only :label="CAPABILITY_BACK" @click="step(CAPABILITY_EVERYTHING, '[data-test=capability-section]')" />
          <h2 class="m-0 min-w-0 flex-1 truncate font-sans text-[length:var(--text-heading)] font-semibold text-primary">{{ compact && part && !searching ? part.title : CAPABILITY_TITLE }}</h2>
          <BaseButton data-test="capability-close" variant="ghost" size="lg" icon="close" icon-only label="Close" class-name="[@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11" @click="emit('close')" />
        </header>
        <p v-if="loading && !panel" role="status" class="m-0 px-5 text-muted">Loading…</p>
        <p v-else-if="error" role="alert" class="m-0 px-5 text-state-error">{{ error }}</p>
        <template v-else-if="panel">
          <div :class="['flex min-h-0 flex-1', compact ? 'flex-col' : 'border-t border-hairline']">
            <div :class="compact ? 'flex-none' : 'flex w-60 flex-none flex-col border-r border-hairline bg-surface-raised'">
              <div v-if="!compact || !part || searching" :class="compact ? 'px-4 pb-2' : 'p-3'"><SearchInput v-model="query" :label="CAPABILITY_FIND" :placeholder="compact ? CAPABILITY_FIND : CAPABILITY_FIND_SHORT" class="capability-find" data-test="capability-find" /></div>
              <SegmentedControl
                v-if="compact && !part && !searching" :model-value="current" :options="TABS" :label="CAPABILITY_NAV_LABEL" variant="tabs" class="px-2" data-test="capability-tabs"
                @update:model-value="show"
              />
              <nav v-else-if="!compact" :aria-label="CAPABILITY_NAV_LABEL" class="flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto px-3 pb-3">
                <button
                  v-for="s in [ideasSection, ...parts]" :key="s.id" type="button" :aria-current="!searching && current === s.id ? 'page' : undefined"
                  class="section" data-test="capability-section" @click="show(s.id)"
                >
                  <Icon :name="s.icon" size="sm" class-name="flex-none text-faint" />
                  <span class="min-w-0 flex-1 truncate">{{ s.title }}</span>
                  <span v-if="s.count" class="count" data-test="capability-section-count">{{ s.count }}</span>
                </button>
              </nav>
            </div>
            <div ref="content" :class="['flex min-h-0 min-w-0 flex-1 flex-col gap-6 overflow-y-auto pb-6', compact ? 'px-4 pt-4' : 'px-6 pt-5']" data-test="capability-content">
              <template v-if="found">
                <CapabilityIdeas :groups="found.ideas" @use="useLine" />
                <section v-for="a in found.areas" :key="a.id" class="flex flex-col gap-2" data-test="capability-area">
                  <h3 class="m-0 font-sans text-[length:var(--text-body)] font-semibold text-primary">{{ a.title }}</h3>
                  <CapabilityItems :items="a.items" :workspace-id="workspaceId" expanded @navigate="emit('close')" @use="useLine" />
                </section>
                <p v-if="!found.ideas.length && !found.areas.length" role="status" class="m-0 text-muted" data-test="capability-find-none">{{ capabilityFindNone(query.trim()) }}</p>
              </template>
              <ul v-else-if="current === CAPABILITY_EVERYTHING" class="-mt-4 m-0 flex list-none flex-col p-0" data-test="capability-everything">
                <li v-for="s in parts" :key="s.id" class="border-b border-hairline last:border-b-0">
                  <button type="button" class="row" data-test="capability-section" @click="step(s.id, '[data-test=capability-back]')">
                    <Icon :name="s.icon" size="md" class-name="flex-none text-faint" />
                    <span class="flex min-w-0 flex-1 flex-col">
                      <span class="text-[length:var(--text-body)] font-medium text-primary">{{ s.title }}</span>
                      <span class="truncate text-[length:var(--text-small)] text-muted">{{ s.summary }}</span>
                    </span>
                    <span v-if="s.count" class="count" data-test="capability-section-count">{{ s.count }}</span>
                    <Icon name="chevron-right" size="sm" class-name="flex-none text-faint" />
                  </button>
                </li>
              </ul>
              <template v-else-if="current === CAPABILITY_IDEAS">
                <h3 v-if="!compact" class="title">{{ CAPABILITY_IDEAS_LABEL }}</h3>
                <p :class="['m-0 text-[length:var(--text-body)] text-muted', { '-mt-5': !compact }]">{{ panel.ideas?.length ? CAPABILITY_IDEAS_HINT : CAPABILITY_IDEAS_NONE }}</p>
                <CapabilityLook :items="panel.look ?? []" @use="useLine" @navigate="emit('close')" />
                <CapabilityIdeas :groups="panel.ideas ?? []" @use="useLine" />
              </template>
              <template v-else-if="current === CAPABILITY_SETUP">
                <div class="flex flex-col gap-1">
                  <h3 v-if="!compact" class="title">{{ CAPABILITY_SETUP_LABEL }}</h3>
                  <p class="m-0 text-[length:var(--text-body)] text-muted">{{ CAPABILITY_NOTE }}</p>
                </div>
                <CapabilityItems v-if="needsYou.length" :items="needsYou" :workspace-id="workspaceId" @navigate="emit('close')" @use="useLine" />
                <CapabilityAsked v-if="asked.length" :asked="asked" :workspace-id="workspaceId" @navigate="emit('close')" />
              </template>
              <section v-else-if="area" :key="area.id" class="flex flex-col gap-6" data-test="capability-area">
                <div class="flex flex-col gap-1">
                  <h3 v-if="!compact" class="title">{{ area.title }}</h3>
                  <p class="m-0 text-[length:var(--text-body)] text-muted">{{ area.summary }}</p>
                </div>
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
.capability-find :deep(input) { @apply h-10 font-sans text-[length:var(--text-body)] max-sm:h-11; }
/* A window in the middle of the screen, one size for every section, so it does not jump as they change. */
.window { @apply left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 overflow-hidden; width: min(64rem, calc(100vw - 3rem)); height: min(46rem, 85vh); }
.title { @apply m-0 font-sans text-[length:var(--text-heading)] font-semibold text-primary; }
.section { @apply flex min-h-9 w-full flex-none items-center gap-2.5 rounded-[var(--radius-md)] px-2.5 text-left text-[length:var(--text-body)] text-secondary hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset [@media(pointer:coarse)]:min-h-11; }
.section[aria-current] { @apply bg-surface-active font-medium text-primary; }
.row { @apply flex min-h-16 w-full items-center gap-3.5 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset; }
.count { @apply flex-none rounded-full bg-surface-active px-2 text-[length:var(--text-small)] tabular-nums text-state-running; }
</style>
