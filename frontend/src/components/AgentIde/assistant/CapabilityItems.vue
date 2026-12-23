<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import StatusTag from '../../common/display/StatusTag.vue'
import Icon from '../../icons/Icon.vue'
import {
  CAPABILITY_DETAILS, CAPABILITY_LESS, CAPABILITY_LINE_SENTENCES, CAPABILITY_SOURCE_KIND, CAPABILITY_SOURCES_LABEL, CAPABILITY_STATUS_LABEL,
  CAPABILITY_STATUS_STATE, capabilityMoreLabel, capabilityOffLine,
} from '../../../constants/capabilities'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute, shownSentence } from '../../../utils/capabilities'
import type { CapabilityHint, CapabilityItem } from '../../../types/capabilities'

// One area's lines: what it is, then (beside it on a wide screen, under it elsewhere) the sentences to say it with. A sentence is a button that puts it in the message box for the owner to send or
// finish; nothing is sent from here. The first few show, and the rest, the sources and the detail are behind one toggle, so an area reads at a glance.
// Only a line that is not ready says how it stands, with the one sentence that says what to do and a link to the place where it is done. Following it is
// the owner's own step: nothing here widens anything. Lines that cannot be used here at all are folded under the last one. While a search is on, everything
// shows. Each sentence is worded by the server's code around the owner's own names or data (a new device's address; its name is a note beside it, never sent).
const props = defineProps<{ items: CapabilityItem[]; workspaceId: string; expanded?: boolean }>()
const emit = defineEmits<{ navigate: []; use: [text: string, tool?: string] }>()

// A draft tool is sent along with the sentence the owner picks: a small model reads "build a script" as "write code" and calls a file tool,
// so the backend tells it which tool the line is for. Other lines (a read, a lookup) need no such nudge.
const use = (text: string, item: CapabilityItem) => (item.tool?.startsWith('propose_') ? emit('use', text, item.tool) : emit('use', text))

const shownItems = computed(() => (props.expanded ? props.items : props.items.filter((i) => i.status !== 'off')))
const offItems = computed(() => (props.expanded ? [] : props.items.filter((i) => i.status === 'off')))
// Lines that wait on the very same step (one switch hides several) say it once: later ones point back to the first instead of repeating
// the sentence and the link, so a list of four "Needs you" reads as one thing to do.
const fixKey = (i: CapabilityItem) => (i.fix ? `${i.fix_to ?? ''}|${i.fix}` : '')
const firstWithFix = computed(() => {
  const seen = new Map<string, string>()
  for (const i of shownItems.value) if (fixKey(i) && !seen.has(fixKey(i))) seen.set(fixKey(i), i.label)
  return seen
})
const sameFixAs = (item: CapabilityItem) => {
  const first = firstWithFix.value.get(fixKey(item))
  return first && first !== item.label ? first : ''
}
const opened = ref(new Set<string>())
const isOpen = (item: CapabilityItem) => props.expanded || opened.value.has(item.label)
const sentencesOf = (item: CapabilityItem): CapabilityHint[] => (item.status === 'ready' ? [...(item.try ? [{ say: item.try }] : []), ...(item.more ?? [])] : [])
const visibleOf = (item: CapabilityItem) => (isOpen(item) ? sentencesOf(item) : sentencesOf(item).slice(0, CAPABILITY_LINE_SENTENCES))
const foldedOf = (item: CapabilityItem) => Math.max(0, sentencesOf(item).length - CAPABILITY_LINE_SENTENCES)
const sourcesOf = (item: CapabilityItem) => (item.status === 'ready' ? (item.sources ?? []) : [])
const foldable = (item: CapabilityItem) => foldedOf(item) > 0 || sourcesOf(item).length > 0 || !!item.detail || !!item.note
const toggleLabel = (item: CapabilityItem) => (isOpen(item) ? CAPABILITY_LESS : foldedOf(item) ? capabilityMoreLabel(foldedOf(item)) : CAPABILITY_DETAILS)
// When every further sentence starts with the line's own ("Build a script that ") it is said once, on the first row, and the others show only what
// follows it. A tap still puts the whole sentence in the box.
const sharesLead = (item: CapabilityItem) => !!item.try?.endsWith(' ') && !!item.more?.length && item.more.every((m) => m.say.startsWith(item.try ?? ''))
const sentenceText = (item: CapabilityItem, say: string) => shownSentence(sharesLead(item) && say !== item.try ? say.slice((item.try ?? '').length) : say)
function toggle(item: CapabilityItem) {
  const next = new Set(opened.value)
  if (!next.delete(item.label)) next.add(item.label)
  opened.value = next
}
// One id per list (each area has its own), so a line's region id is unique on the page.
const listId = useId()
const regionId = (i: number) => `${listId}-line-${i}`
const LINK = 'inline-flex min-h-8 items-center self-start text-[length:var(--text-small)] text-accent-info-text underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11'
</script>

<template>
  <ul class="m-0 flex list-none flex-col p-0">
    <li v-for="(item, i) in shownItems" :key="item.label" class="grid min-w-0 grid-cols-1 gap-x-6 gap-y-1 border-t border-hairline py-4 first:border-t-0 first:pt-0 lg:grid-cols-[13rem_minmax(0,1fr)]" data-test="capability-item">
      <span class="flex items-start justify-between gap-3 lg:flex-col lg:justify-start lg:gap-1.5 lg:pt-1">
        <span class="min-w-0 text-[length:var(--text-body)] font-medium text-primary">{{ item.label }}</span>
        <StatusTag v-if="item.status !== 'ready'" :state="CAPABILITY_STATUS_STATE[item.status]" :label="CAPABILITY_STATUS_LABEL[item.status]" class="flex-none" />
      </span>
      <div class="flex min-w-0 flex-col gap-1">
      <ul v-if="visibleOf(item).length" :id="regionId(i)" class="-mx-2 m-0 flex list-none flex-col p-0" data-test="capability-sentences">
        <li v-for="s in visibleOf(item)" :key="s.say" class="flex flex-wrap items-center gap-x-2">
          <button
            type="button"
            class="min-h-8 min-w-0 rounded-[var(--radius-sm)] px-2 py-1 text-left text-[length:var(--text-small)] text-secondary hover:bg-surface-hover hover:text-primary focus-visible:outline-none focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11"
            :title="s.say.trim()" data-test="capability-use" @click="use(s.say, item)"
          >{{ sentenceText(item, s.say) }}</button>
          <span v-if="s.note" class="px-2 text-[length:var(--text-small)] text-faint" data-test="capability-use-note">{{ s.note }}</span>
        </li>
      </ul>
      <template v-if="isOpen(item)">
        <span v-if="sourcesOf(item).length" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[length:var(--text-small)]" data-test="capability-sources">
          <span class="text-faint">{{ CAPABILITY_SOURCES_LABEL }}</span>
          <button v-for="s in sourcesOf(item)" :key="s.name" type="button" :class="[LINK, 'gap-1.5']" data-test="capability-source" @click="use(s.say, item)">
            {{ s.name }} <span class="font-mono text-[length:var(--text-micro)] text-muted">{{ CAPABILITY_SOURCE_KIND[s.kind] }}</span>
          </button>
        </span>
        <span v-if="item.note" class="text-[length:var(--text-small)] text-faint" data-test="capability-note">{{ item.note }}</span>
        <span v-if="item.detail" class="break-words font-mono text-[length:var(--text-micro)] text-faint" data-test="capability-detail">{{ item.detail }}</span>
      </template>
      <button
        v-if="foldable(item) && !expanded" type="button"
        class="inline-flex min-h-8 items-center gap-1 self-start text-[length:var(--text-small)] text-muted hover:text-primary focus-visible:outline-none focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11"
        :aria-expanded="isOpen(item)" :aria-label="`${toggleLabel(item)}: ${item.label}`" data-test="capability-expand" @click="toggle(item)"
      >{{ toggleLabel(item) }}<Icon name="chevron-down" size="xs" :class-name="isOpen(item) ? 'rotate-180' : ''" /></button>
      <span v-if="item.notice" class="text-[length:var(--text-small)] text-muted" data-test="capability-notice">{{ item.notice }}</span>
      <span v-if="sameFixAs(item)" class="text-[length:var(--text-small)] text-muted" data-test="capability-same-fix">Same step as “{{ sameFixAs(item) }}”.</span>
      <span v-else-if="item.fix" class="text-[length:var(--text-small)] text-muted">{{ item.fix }}</span>
      <RouterLink v-if="item.fix_to && !sameFixAs(item)" :to="capabilityFixRoute(item.fix_to, workspaceId)" :class="LINK" data-test="capability-fix-link" @click="emit('navigate')">{{ CAPABILITY_FIX_LABEL[item.fix_to] }}</RouterLink>
      </div>
    </li>
    <li v-if="offItems.length" class="border-t border-hairline first:border-t-0" data-test="capability-off">
      <details>
        <summary class="flex min-h-11 cursor-pointer items-center gap-1 text-[length:var(--text-small)] text-muted hover:text-primary">{{ capabilityOffLine(offItems.length) }}<Icon name="chevron-down" size="xs" class-name="off-mark" /></summary>
        <ul class="m-0 flex list-none flex-col gap-2 p-0 pb-2 text-[length:var(--text-small)]">
          <li v-for="o in offItems" :key="o.label" class="flex flex-col">
            <span class="text-secondary">{{ o.label }}</span>
            <span v-if="o.fix" class="text-muted">{{ o.fix }}</span>
            <RouterLink v-if="o.fix_to" :to="capabilityFixRoute(o.fix_to, workspaceId)" :class="LINK" data-test="capability-off-link" @click="emit('navigate')">{{ CAPABILITY_FIX_LABEL[o.fix_to] }}</RouterLink>
          </li>
        </ul>
      </details>
    </li>
  </ul>
</template>

<style scoped>
details[open] > summary :deep(.off-mark) { @apply rotate-180; }
</style>
