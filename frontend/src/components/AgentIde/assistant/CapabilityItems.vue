<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import StatusTag from '../../common/display/StatusTag.vue'
import Icon from '../../icons/Icon.vue'
import {
  CAPABILITY_DETAILS, CAPABILITY_SOURCE_KIND, CAPABILITY_SOURCES_LABEL, CAPABILITY_STATUS_LABEL,
  CAPABILITY_STATUS_STATE, capabilityMoreLabel, capabilityOffLine,
} from '../../../constants/capabilities'
import { CAPABILITY_FIX_LABEL, capabilityFixRoute } from '../../../utils/capabilities'
import type { CapabilityItem } from '../../../types/capabilities'

// One area's lines: what, how it stands, and for a line that waits on the owner (or is off) the one sentence that says what to do, with
// a link to the place where it is done. Following the link is the owner's own step: nothing here widens anything. A ready line is a button
// that puts its sentence in the message box for the owner to send or finish; nothing is sent from here. A line may offer more such
// sentences (a service's other reads, a panel from it, an automation example), each worded by the server's code around the owner's own
// names or data (a new device's address; its name is a note beside it, never sent). Those and the detail start folded, so the sheet stays
// calm; the line's toggle opens them. While a search is on, everything shows. Quiet (the home) leaves out each ready line's sentence and
// status, and folds the off lines into one muted row.
const props = defineProps<{ items: CapabilityItem[]; workspaceId: string; expanded?: boolean; quiet?: boolean }>()
const emit = defineEmits<{ navigate: []; use: [text: string, tool?: string] }>()

// A draft tool is sent along with the sentence the owner picks: a small model reads "build a script" as "write code" and calls a file tool,
// so the backend tells it which tool the line is for. Other lines (a read, a lookup) need no such nudge.
const use = (text: string, item: CapabilityItem) => (item.tool?.startsWith('propose_') ? emit('use', text, item.tool) : emit('use', text))

const shownItems = computed(() => (props.quiet ? props.items.filter((i) => i.status !== 'off') : props.items))
const offLabels = computed(() => (props.quiet ? props.items.filter((i) => i.status === 'off').map((i) => i.label) : []))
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
const moreOf = (item: CapabilityItem) => (item.status === 'ready' ? (item.more ?? []) : [])
const sourcesOf = (item: CapabilityItem) => (item.status === 'ready' ? (item.sources ?? []) : [])
const foldable = (item: CapabilityItem) => moreOf(item).length > 0 || sourcesOf(item).length > 0 || !!item.detail
const isOpen = (item: CapabilityItem) => props.expanded || opened.value.has(item.label)
// The ideas are bullets. When every one starts with the line's own sentence ("Build a script that ") that sentence is said once above them and
// each bullet shows only what follows it; otherwise a bullet shows its whole sentence. A tap still puts the whole sentence in the box.
const leadOf = (item: CapabilityItem) => {
  const lead = item.try?.trim() ?? ''
  const more = moreOf(item)
  return lead && more.length > 0 && more.every((m) => m.say.startsWith(item.try ?? '')) ? lead : ''
}
const bulletText = (item: CapabilityItem, say: string) => (leadOf(item) ? say.slice((item.try ?? '').length) : say)
function toggle(item: CapabilityItem) {
  const next = new Set(opened.value)
  if (!next.delete(item.label)) next.add(item.label)
  opened.value = next
}
// One id per list (each area has its own), so a line's region id is unique on the page.
const listId = useId()
const regionId = (i: number) => `${listId}-line-${i}`
</script>

<template>
  <ul class="m-0 flex list-none flex-col p-0">
    <li v-for="(item, i) in shownItems" :key="item.label" :class="['flex items-start justify-between gap-3 border-t border-hairline first:border-t-0', quiet ? 'py-1' : 'py-2.5']" data-test="capability-item">
      <span class="flex min-w-0 flex-col gap-0.5">
        <!-- Quiet home: the fold toggle sits beside the line, not under it, so a line with more ways to ask costs no height. Elsewhere the wrapper is "contents" and "order" keeps the toggle below the "Says" line and the fix link, where it always was. -->
        <span :class="quiet ? 'flex flex-wrap items-center gap-x-3' : 'contents'">
          <button
            v-if="item.try"
            type="button"
            :class="['self-start', quiet ? 'min-h-8 [@media(pointer:coarse)]:min-h-11' : 'min-h-11']"
            class="text-left text-[length:var(--text-body)] text-primary underline decoration-dotted underline-offset-4 hover:decoration-solid focus-visible:outline-none focus-visible:ring-2"
            data-test="capability-use"
            @click="use(item.try, item)"
          >{{ item.label }}</button>
          <span v-else class="text-[length:var(--text-body)] text-primary">{{ item.label }}</span>
          <button
            v-if="foldable(item) && !expanded"
            type="button"
            :class="['inline-flex items-center gap-1 self-start text-[length:var(--text-small)] text-muted hover:text-primary focus-visible:outline-none focus-visible:ring-2', quiet ? 'min-h-7 [@media(pointer:coarse)]:min-h-11' : 'order-5 min-h-11']"
            :aria-expanded="isOpen(item)"
            :aria-controls="regionId(i)"
            data-test="capability-expand"
            @click="toggle(item)"
          >
            {{ moreOf(item).length ? capabilityMoreLabel(moreOf(item).length) : CAPABILITY_DETAILS }}
            <Icon name="chevron-down" size="xs" :class-name="isOpen(item) ? 'rotate-180' : ''" />
          </button>
        </span>
        <span v-if="item.try && !quiet" class="text-[length:var(--text-small)] text-muted" data-test="capability-try">Says: “{{ item.try.trim() }}”</span>
        <span v-if="item.notice" class="text-[length:var(--text-small)] text-muted" data-test="capability-notice">{{ item.notice }}</span>
        <span v-if="sameFixAs(item)" class="text-[length:var(--text-small)] text-muted" data-test="capability-same-fix">Same step as “{{ sameFixAs(item) }}”.</span>
        <span v-else-if="item.fix" class="text-[length:var(--text-small)] text-muted">{{ item.fix }}</span>
        <RouterLink
          v-if="item.fix_to && !sameFixAs(item)"
          :to="capabilityFixRoute(item.fix_to, workspaceId)"
          class="inline-flex min-h-11 items-center self-start text-[length:var(--text-small)] text-accent-info-text underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2"
          data-test="capability-fix-link"
          @click="emit('navigate')"
        >{{ CAPABILITY_FIX_LABEL[item.fix_to] }}</RouterLink>
        <span v-if="foldable(item) && isOpen(item)" :id="regionId(i)" class="order-6 flex flex-col gap-0.5">
          <span v-if="sourcesOf(item).length" class="flex flex-wrap items-center gap-x-2 gap-y-1" data-test="capability-sources">
            <span class="text-[length:var(--text-small)] text-faint">{{ CAPABILITY_SOURCES_LABEL }}</span>
            <button
              v-for="s in sourcesOf(item)" :key="s.name" type="button"
              :class="quiet ? 'min-h-6 [@media(pointer:coarse)]:min-h-11' : 'min-h-11'"
              class="inline-flex items-center gap-1.5 text-left text-[length:var(--text-small)] text-accent-info-text underline decoration-dotted underline-offset-4 hover:decoration-solid focus-visible:outline-none focus-visible:ring-2"
              data-test="capability-source" @click="use(s.say, item)"
            >{{ s.name }} <span class="rounded-[var(--radius-sm)] border border-hairline px-1 font-mono text-[length:var(--text-micro)] text-muted no-underline">{{ CAPABILITY_SOURCE_KIND[s.kind] }}</span></button>
          </span>
          <span v-if="moreOf(item).length" class="flex flex-col" data-test="capability-more">
            <span v-if="leadOf(item)" class="text-[length:var(--text-small)] text-faint" data-test="capability-more-lead">{{ leadOf(item) }}…</span>
            <ul class="m-0 flex list-none flex-col p-0">
              <li v-for="m in moreOf(item)" :key="m.say" class="flex flex-wrap items-baseline gap-x-2">
                <span class="flex items-baseline gap-2">
                  <span class="text-faint" aria-hidden="true">•</span>
                  <button
                    type="button"
                    :class="quiet ? 'min-h-6 [@media(pointer:coarse)]:min-h-11' : 'min-h-11'"
                    class="text-left text-[length:var(--text-small)] text-accent-info-text decoration-dotted underline-offset-4 hover:underline focus-visible:underline focus-visible:outline-none focus-visible:ring-2"
                    data-test="capability-more-use"
                    @click="use(m.say, item)"
                  >{{ bulletText(item, m.say) }}</button>
                </span>
                <span v-if="m.note" class="text-[length:var(--text-small)] text-faint" data-test="capability-more-note">{{ m.note }}</span>
              </li>
            </ul>
          </span>
          <span v-if="item.note" class="text-[length:var(--text-small)] text-faint" data-test="capability-note">{{ item.note }}</span>
          <span v-if="item.detail" class="break-words font-mono text-[length:var(--text-micro)] text-faint">{{ item.detail }}</span>
        </span>
      </span>
      <StatusTag v-if="!quiet || item.status !== 'ready'" :state="CAPABILITY_STATUS_STATE[item.status]" :label="CAPABILITY_STATUS_LABEL[item.status]" class="flex-none" />
    </li>
    <li v-if="offLabels.length" class="border-t border-hairline py-2 text-[length:var(--text-small)] text-faint first:border-t-0" data-test="capability-off">{{ capabilityOffLine(offLabels) }}</li>
  </ul>
</template>
