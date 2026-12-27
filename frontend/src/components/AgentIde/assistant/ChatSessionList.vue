<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import type { ChatListWords, SessionBrief } from '../../../types/assistant'
import { formatAbsoluteTime } from '../../../utils/format/time'
import { buildSessionSections } from '../../../utils/assistant/sessionSections'
import { sourceIcon } from '../../../utils/assistant/source'
import { usePinnedSessions } from '../../../composables/assistant/usePinnedSessions'
import BaseButton from '../../common/buttons/BaseButton.vue'
import OverflowMenu from '../../common/buttons/OverflowMenu.vue'
import type { OverflowMenuItem } from '../../../types/ui'
import { isBuilding } from '../../../utils/assistant/buildingSessions'
import SearchInput from '../../common/forms/SearchInput.vue'
import Icon from '../../icons/Icon.vue'

// The workspace's chats (plan D14, ADR-0168): plain titles, grouped Pinned · Today · Yesterday · This week · Older, with webhook conversations in their own
// folder. A row says in a word when it runs, builds or failed; its actions sit in one ⋯ menu, shown on hover, on keyboard focus, on the open chat and
// always on a touch screen. Search opens from its icon, and the bin beside it deletes every chat. Pins are kept per workspace in this browser. Deleting is confirmed by the chat. It draws no frame of
// its own: the sidebar, the phone's menu and the ask panel's drawer each hold it. The Lab lists its experiments with it too: `words` are then its own, and `pins`
// are the ones its server keeps, so a pin is asked for (`pin`) and not kept here.
const CHATS: ChatListWords = {
  heading: 'Chats', search: 'Search chats', clear: 'Delete all chats…', empty: 'No chats yet. Ask something to start one.', noMatch: 'No chat matches',
  untitled: 'Empty conversation', title: 'Conversation title', running: 'Running', stop: 'Stop the run',
}
const props = defineProps<{
  sessions: SessionBrief[]
  currentSessionId: string | null
  workspaceId: string
  words?: ChatListWords
  pins?: ReadonlySet<string>
}>()

const emit = defineEmits<{
  (e: 'load', sessionId: string): void
  (e: 'delete', sessionId: string): void
  (e: 'rename', sessionId: string, title: string): void
  (e: 'cancel', sessionId: string): void
  (e: 'pin', sessionId: string): void
  (e: 'clear-all'): void
  (e: 'delete-group', ids: string[]): void
}>()

const words = computed(() => props.words ?? CHATS)
const query = ref('')
const kept = usePinnedSessions(() => props.workspaceId)
const pinned = computed(() => props.pins ?? kept.pinned.value)
const togglePin = (id: string) => (props.pins ? emit('pin', id) : kept.toggle(id))
const sections = computed(() => buildSessionSections(props.sessions, { pinned: pinned.value, query: query.value, now: Date.now() }))
const titleOf = (session: SessionBrief) => session.snippet || words.value.untitled

const collapsed = ref(new Set<string>())
function toggleSection(key: string) {
  const next = new Set(collapsed.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsed.value = next
}

const renaming = ref<string | null>(null)
const renameInput = ref('')
const renameField = ref<HTMLInputElement[] | null>(null)

async function startRename(session: SessionBrief) {
  renaming.value = session.id
  renameInput.value = session.snippet
  await nextTick()
  renameField.value?.[0]?.focus()
}

function confirmRename() {
  if (renaming.value && renameInput.value.trim()) emit('rename', renaming.value, renameInput.value.trim())
  renaming.value = null
}

const cancelRename = () => {
  renaming.value = null
}

const PIN = 'pin'
const STOP = 'stop'
const RENAME = 'rename'
const DELETE = 'delete'
const rowMenu = (session: SessionBrief): OverflowMenuItem[] => [
  { id: PIN, label: pinned.value.has(session.id) ? 'Unpin' : 'Pin', dataTest: 'session-pin' },
  { id: RENAME, label: 'Rename', dataTest: 'session-rename' },
  ...(session.running ? [{ id: STOP, label: words.value.stop, dataTest: 'session-stop' }] : []),
  { id: DELETE, label: 'Delete…', danger: true, separated: true, dataTest: 'session-delete' },
]
function rowAction(id: string, session: SessionBrief) {
  if (id === PIN) togglePin(session.id)
  else if (id === RENAME) void startRename(session)
  else if (id === STOP) emit('cancel', session.id)
  else emit('delete', session.id)
}

// One word beside the title, only when there is something to say.
const stateOf = (s: SessionBrief) => {
  if (s.running) return { word: words.value.running, dot: 'bg-state-live' }
  if (isBuilding(s.id)) return { word: 'Building', dot: 'bg-state-live' }
  return s.failed ? { word: 'Failed', dot: 'bg-state-error' } : null
}

const searching = ref(false)
const searchBox = ref<HTMLElement | null>(null)
async function toggleSearch() {
  searching.value = !searching.value
  query.value = ''
  if (!searching.value) return
  await nextTick()
  searchBox.value?.querySelector('input')?.focus()
}
</script>

<template>
  <div class="flex h-full w-full flex-col">
    <div class="flex h-10 flex-none items-center justify-between pl-4 pr-2 max-sm:h-12">
      <h2 class="m-0 text-[length:var(--text-small)] font-medium text-muted">{{ words.heading }}</h2>
      <span v-if="sessions.length" class="flex items-center">
        <BaseButton variant="ghost" icon="search" icon-only :label="searching ? 'Close search' : words.search" :aria-expanded="searching" data-test="sessions-search" @click="toggleSearch" />
        <BaseButton variant="ghost" icon="trash" icon-only :label="words.clear" class-name="hover:enabled:!text-state-error" data-test="sessions-clear" @click="emit('clear-all')" />
      </span>
    </div>

    <p v-if="!sessions.length" class="m-0 px-4 py-2 text-[length:var(--text-small)] text-muted">{{ words.empty }}</p>

    <template v-else>
      <div v-if="searching" ref="searchBox" class="flex-none px-3 pb-2" @keydown.escape.stop="toggleSearch">
        <SearchInput v-model="query" :label="words.search" />
      </div>
      <p v-if="!sections.length" role="status" class="m-0 px-4 py-2 text-[length:var(--text-small)] text-muted">{{ words.noMatch }} “{{ query.trim() }}”.</p>

      <div class="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
        <section v-for="section in sections" :key="section.key" :aria-label="section.label" class="pb-2">
          <div data-test="session-group" class="flex min-h-7 items-center gap-1 px-2 text-[length:var(--text-small)] text-faint">
            <button
              v-if="section.kind === 'source'"
              type="button"
              :aria-expanded="!collapsed.has(section.key)"
              class="flex min-w-0 flex-1 items-center gap-1 rounded-[var(--radius-sm)] text-left hover:text-primary focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11"
              @click="toggleSection(section.key)"
            >
              <span>{{ section.label }}</span>
              <Icon :name="collapsed.has(section.key) ? 'chevron-right' : 'chevron-down'" size="xs" />
            </button>
            <h3 v-else class="m-0 flex-1 font-normal">{{ section.label }}</h3>
            <BaseButton
              v-if="section.kind === 'source'"
              variant="ghost"
              size="sm"
              icon="trash"
              icon-only
              :label="`Delete all ${section.label.toLowerCase()} conversations`"
              @click="emit('delete-group', section.sessions.map((s) => s.id))"
            />
          </div>

          <ul v-show="!collapsed.has(section.key)" class="m-0 list-none p-0">
            <li
              v-for="session in section.sessions"
              :key="session.id"
              :class="['session-row group relative flex min-h-9 min-w-0 items-center rounded-[var(--radius-md)] max-sm:min-h-11', currentSessionId === session.id ? 'is-current bg-surface-active' : 'hover:bg-surface-hover']"
            >
              <input
                v-if="renaming === session.id"
                ref="renameField"
                v-model="renameInput"
                :aria-label="words.title"
                class="form-control flex-1"
                @keydown.enter="confirmRename"
                @keydown.escape.stop="cancelRename"
                @blur="confirmRename"
              />
              <template v-else>
                <button
                  type="button"
                  :aria-current="currentSessionId === session.id ? 'true' : undefined"
                  :title="session.updated_at ? `${titleOf(session)}\n${formatAbsoluteTime(session.updated_at)}` : titleOf(session)"
                  class="flex min-w-0 flex-1 items-center gap-2 self-stretch rounded-[var(--radius-md)] px-2 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset"
                  @click="emit('load', session.id)"
                >
                  <img v-if="session.picture" :src="session.picture" alt="" loading="lazy" class="h-6 w-9 flex-none rounded-[var(--radius-sm)] object-cover" data-test="session-picture" />
                  <Icon v-if="sourceIcon(session.source)" :name="sourceIcon(session.source)!" size="xs" class-name="flex-none text-muted" />
                  <span :class="['min-w-0 flex-1 truncate text-[length:var(--text-body)]', currentSessionId === session.id ? 'text-primary' : 'text-secondary']">{{ titleOf(session) }}</span>
                  <span v-if="stateOf(session)" class="flex flex-none items-center gap-1.5 text-[length:var(--text-small)] text-muted">
                    <span aria-hidden="true" :class="['h-1.5 w-1.5 rounded-full', stateOf(session)!.dot]"></span>{{ stateOf(session)!.word }}
                  </span>
                </button>
                <OverflowMenu class="session-menu" floating :label="`Actions for ${titleOf(session)}`" :items="rowMenu(session)" data-test="session-more" width="sm:w-[200px]" @select="rowAction($event, session)" />
              </template>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
/* With a pointer the ⋯ takes no room until the row is hovered, holds focus, is the open chat or has its menu open. */
@media (hover: hover) {
  .session-menu { @apply absolute right-1 opacity-0; }
  .session-row:hover .session-menu, .session-row:focus-within .session-menu, .session-menu:has([aria-expanded='true']) { @apply relative right-0 opacity-100; }
  .session-row.is-current .session-menu { @apply relative right-0 opacity-100; }
}
</style>
