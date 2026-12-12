<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { MemoryService } from '../../../services/memory/memoryService'
import { useToast } from '../../../composables/useToast'
import { asUtc, formatAbsoluteTime, formatRelativeTime } from '../../../utils/format/time'
import type { ArchivedMemory, DuplicateGroup, StaleMemory } from '../../../types/memory'
import BaseButton from '../../common/buttons/BaseButton.vue'
import LoadingState from '../../common/feedback/LoadingState.vue'

// Clean-up: the facts the model has never used and nobody has touched for a month. Tick the ones to archive (they leave memory,
// nothing is deleted, and Undo or Restore brings them back) or press Keep on one that matters, and it is not suggested for another
// month. Facts always sent with a run, pinned facts and facts about you are never suggested.
const props = defineProps<{ workspaceId: string }>()
const emit = defineEmits<{ (e: 'changed'): void }>()
const toast = useToast()

const SNIPPET_CHARS = 90
const proposals = ref<StaleMemory[]>([])
const archived = ref<ArchivedMemory[]>([])
const groups = ref<DuplicateGroup[]>([])
const afterDays = ref(30)
const loading = ref(true)
const busy = ref(false)
const ticked = ref<Set<number>>(new Set())

const allTicked = computed(() => proposals.value.length > 0 && ticked.value.size === proposals.value.length)
const snippet = (text: string) => (text.length > SNIPPET_CHARS ? `${text.slice(0, SNIPPET_CHARS)}…` : text)
const plural = (n: number) => (n === 1 ? '1 fact' : `${n} facts`)

async function load() {
  loading.value = true
  try {
    const [stale, gone, repeated] = await Promise.all([MemoryService.stale(props.workspaceId), MemoryService.archived(props.workspaceId), MemoryService.duplicates(props.workspaceId)])
    proposals.value = stale.proposals
    afterDays.value = stale.after_days
    archived.value = gone
    groups.value = repeated
    ticked.value = new Set()
  } catch (err) {
    toast.error(err instanceof Error ? err.message : 'Could not load the clean-up list')
  } finally {
    loading.value = false
  }
}
watch(() => props.workspaceId, load, { immediate: true })

function toggle(id: number, on: boolean) {
  const next = new Set(ticked.value)
  if (on) next.add(id)
  else next.delete(id)
  ticked.value = next
}
const toggleAll = (on: boolean) => { ticked.value = on ? new Set(proposals.value.map((p) => p.id)) : new Set() }

// Runs one action with the buttons held, then redraws the lists from the server so what is shown is what is stored.
async function act(work: () => Promise<void>) {
  busy.value = true
  try {
    await work()
    emit('changed')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : 'That did not work')
  } finally {
    busy.value = false
    await load()
  }
}

const archive = (ids: number[]) => act(async () => {
  const done = await MemoryService.archive(props.workspaceId, ids)
  const moved = done.archived.length
  if (moved > 0) {
    toast.undoable(`Archived ${plural(moved)}.`, () => void act(async () => { await MemoryService.restore(props.workspaceId, { run: done.run }) }))
  }
  if (done.skipped.length > 0) {
    toast.warn(`${plural(done.skipped.length)} not archived: used, edited or kept since this list was drawn.`)
  }
})
// The copies of one repeated fact, archived together; the fact kept is never in the list.
const archiveCopies = (g: DuplicateGroup) => act(async () => {
  const done = await MemoryService.archiveDuplicates(props.workspaceId, g.copies.map((c) => c.id))
  if (done.archived.length > 0) {
    toast.undoable(`Archived ${plural(done.archived.length)}; the one that is used most stays.`, () => void act(async () => { await MemoryService.restore(props.workspaceId, { run: done.run }) }))
  }
  if (done.skipped.length > 0) toast.warn(`${plural(done.skipped.length)} not archived: no longer a copy.`)
})
const keep = (ids: number[]) => act(async () => { await MemoryService.keep(props.workspaceId, ids) })
const restore = (id: number) => act(async () => {
  const done = await MemoryService.restore(props.workspaceId, { ids: [id] })
  if (done.skipped.length > 0) toast.warn('Not restored: the same fact was saved again meanwhile.')
})
</script>

<template>
  <section class="flex flex-col gap-3" data-test="memory-cleanup" aria-label="Memory clean-up">
    <p class="m-0 text-[length:var(--text-small)] text-muted">
      Facts never used and not touched for {{ afterDays }} days. Archiving moves a fact out of memory so the model no longer sees it; nothing is deleted and you can restore it.
    </p>

    <LoadingState v-if="loading" label="Looking for unused facts" :rows="3" />
    <template v-else>
      <section v-if="groups.length > 0" class="flex flex-col gap-2" data-test="cleanup-repeated" aria-label="Repeated facts">
        <p class="m-0 text-[length:var(--text-small)] text-muted">The same fact saved more than once. Archiving the copies keeps the one that is used most; you can restore them.</p>
        <ul class="m-0 flex list-none flex-col gap-2 p-0">
          <li v-for="g in groups" :key="g.keep.id" class="flex flex-col gap-1 rounded-[var(--radius-md)] border border-hairline p-2" data-test="cleanup-group">
            <span class="text-[length:var(--text-small)] text-primary"><span class="font-mono text-[length:var(--text-micro)] uppercase text-state-success">Keeps</span> {{ snippet(g.keep.content) }}</span>
            <span v-for="c in g.copies" :key="c.id" class="text-[length:var(--text-small)] text-muted"><span class="font-mono text-[length:var(--text-micro)] uppercase text-faint">Copy</span> {{ snippet(c.content) }}</span>
            <BaseButton class="self-start" variant="secondary" size="sm" :disabled="busy" data-test="cleanup-archive-copies" @click="archiveCopies(g)">Archive {{ g.copies.length === 1 ? 'the copy' : `${g.copies.length} copies` }}</BaseButton>
          </li>
        </ul>
      </section>
      <p v-if="proposals.length === 0 && groups.length === 0" class="m-0 text-[length:var(--text-small)] text-muted" data-test="cleanup-empty">Nothing to clean up.</p>
      <template v-else-if="proposals.length > 0">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-[var(--radius-md)] border border-hairline bg-surface-raised p-2">
          <label class="flex min-h-6 cursor-pointer items-center gap-2 text-[length:var(--text-small)] text-primary">
            <input type="checkbox" aria-label="Select all" :checked="allTicked" :indeterminate="ticked.size > 0 && !allTicked" class="h-4 w-4 flex-none cursor-pointer sm:h-3.5 sm:w-3.5" @change="toggleAll(($event.target as HTMLInputElement).checked)" />
            Select all
          </label>
          <span role="status" class="font-mono text-[length:var(--text-small)] tabular-nums text-muted">{{ ticked.size }} selected</span>
          <BaseButton class="ml-auto" variant="secondary" size="sm" :disabled="busy || ticked.size === 0" data-test="cleanup-archive" @click="archive([...ticked])">Archive selected</BaseButton>
        </div>
        <ul class="m-0 flex list-none flex-col p-0" data-test="cleanup-list">
          <li v-for="p in proposals" :key="p.id" class="flex flex-wrap items-start gap-2 border-b border-hairline py-2 last:border-b-0">
            <input type="checkbox" :aria-label="`Select ${p.title || 'Untitled'}`" :checked="ticked.has(p.id)" class="mt-1 h-4 w-4 flex-none cursor-pointer sm:h-3.5 sm:w-3.5" @change="toggle(p.id, ($event.target as HTMLInputElement).checked)" />
            <span class="flex min-w-[12rem] flex-1 flex-col gap-1">
              <span class="truncate text-primary">{{ p.title || 'Untitled' }}</span>
              <span class="text-[length:var(--text-small)] text-muted">{{ snippet(p.content) }}</span>
              <time class="font-mono text-[length:var(--text-micro)] text-faint" :datetime="asUtc(p.created_at)" :title="formatAbsoluteTime(asUtc(p.created_at))">Saved {{ formatRelativeTime(asUtc(p.created_at)) }}</time>
            </span>
            <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="cleanup-keep" @click="keep([p.id])">Keep</BaseButton>
          </li>
        </ul>
      </template>

      <details v-if="archived.length > 0" class="border-t border-hairline pt-3" data-test="cleanup-archived">
        <summary class="cursor-pointer text-[length:var(--text-small)] text-secondary">Archived ({{ archived.length }})</summary>
        <ul class="m-0 mt-2 flex list-none flex-col p-0">
          <li v-for="a in archived" :key="a.id" class="flex flex-wrap items-start gap-2 border-b border-hairline py-2 last:border-b-0">
            <span class="flex min-w-[12rem] flex-1 flex-col gap-1">
              <span class="truncate text-primary">{{ a.title || 'Untitled' }}</span>
              <span class="text-[length:var(--text-small)] text-muted">{{ snippet(a.content) }}</span>
              <time class="font-mono text-[length:var(--text-micro)] text-faint" :datetime="asUtc(a.archived_at)" :title="formatAbsoluteTime(asUtc(a.archived_at))">Archived {{ formatRelativeTime(asUtc(a.archived_at)) }}</time>
            </span>
            <BaseButton variant="ghost" size="sm" :disabled="busy" data-test="cleanup-restore" @click="restore(a.id)">Restore</BaseButton>
          </li>
        </ul>
      </details>
    </template>
  </section>
</template>
