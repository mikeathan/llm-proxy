import { onMounted, ref, watch } from 'vue'
import { NewsroomService } from '../../services/newsroom/newsroomService'
import { usePolling } from '../ui/usePolling'
import { useAlertsUnread } from './useAlertsUnread'
import { POLL_INTERVAL_MS } from '../../constants/api'
import { withHeld, withRead } from '../../utils/newsroom/feedHold'
import { CHECK_POLL_MS, NEWSROOM_ACTION_FAILED, NEWSROOM_LOAD_FAILED } from '../../constants/newsroom'
import { browserTimeZone } from '../../utils/format/timezone'
import type { NewsroomDay, NewsroomCheck, NewsroomFeedFilter, NewsroomWatch, NewsroomWatchEdit } from '../../types/newsroom'

const reasonOf = (e: unknown, fallback: string): string => (e instanceof Error && e.message ? e.message : fallback)

/**
 * The Newsroom page's data: the watches and the feed under the current filter, refreshed on a timer while the page is on screen and `active` says the
 * tab that shows them is open (the brief, the page's first tab, does not need them). A refresh that was overtaken by a newer one (a filter changed while it
 * was in flight) is dropped, so the feed never shows the answer to an old filter. A refresh that fails leaves what
 * is on screen and says so (`stale`). A check asked for by hand runs on the server: the watches are read more often until it ends, and `onChecked` is told how.
 */
export function useNewsroom(active: () => boolean = () => true, onChecked: (watch: NewsroomWatch, check: NewsroomCheck) => void = () => {}) {
  const watches = ref<NewsroomWatch[]>([])
  const feed = ref<NewsroomDay[]>([])
  const filter = ref<NewsroomFeedFilter>({ watch: null, unreadOnly: false, days: null })
  const loading = ref(true)
  const error = ref<string | null>(null)
  // True while what is on screen may be behind because the last refresh failed.
  const stale = ref(false)
  // The server's reason for the last refused or failed change; empty when none.
  const actionError = ref('')
  const saving = ref(false)
  let loaded = false
  let latest = 0
  // Entries the owner opened while "Unread only" is on: they stay in the list, read, until the filter changes.
  let held = new Set<number>()
  // The Alerts count (the tab, the sidebar) is asked again after every change here, so reading or clearing moves it at once.
  const alerts = useAlertsUnread()

  async function load() {
    if (!active()) return
    const mine = ++latest
    try {
      const [t, f] = await Promise.all([NewsroomService.watches(), NewsroomService.feed(filter.value, browserTimeZone())])
      if (mine !== latest) return
      setWatches(t)
      feed.value = withHeld(f, feed.value, held)
      error.value = null
      stale.value = false
      loaded = true
    } catch (e) {
      if (mine !== latest) return
      if (loaded) stale.value = true
      else error.value = reasonOf(e, NEWSROOM_LOAD_FAILED)
    } finally {
      if (mine === latest) loading.value = false
    }
  }

  // Shows the watches, and tells of each check by hand that has ended since they were last read.
  function setWatches(now: NewsroomWatch[]) {
    const running = new Set(watches.value.filter((w) => w.check?.running).map((w) => w.id))
    watches.value = now
    for (const w of now) if (running.has(w.id) && w.check && !w.check.running) onChecked(w, w.check)
  }

  async function change<T>(action: () => Promise<T>): Promise<{ ok: true; value: T } | { ok: false }> {
    saving.value = true
    actionError.value = ''
    try {
      const value = await action()
      await Promise.all([load(), alerts.refresh()])
      return { ok: true, value }
    } catch (e) {
      actionError.value = reasonOf(e, NEWSROOM_ACTION_FAILED)
      return { ok: false }
    } finally {
      saving.value = false
    }
  }

  const create = async (edit: NewsroomWatchEdit): Promise<boolean> => (await change(() => NewsroomService.create(edit))).ok
  const save = async (id: number, edit: NewsroomWatchEdit): Promise<boolean> => (await change(() => NewsroomService.save(id, edit))).ok
  const remove = async (id: number): Promise<boolean> => (await change(() => NewsroomService.remove(id))).ok
  // Shown at once; the refresh that follows puts back what the server says when it was refused. `keepShown` holds the entry in an "Unread only" list.
  const markRead = async (ids: number[], read: boolean, keepShown = false): Promise<boolean> => {
    if (keepShown && filter.value.unreadOnly) ids.forEach((id) => held.add(id))
    feed.value = withRead(feed.value, new Set(ids), read)
    const done = await change(() => NewsroomService.markRead(ids, read))
    if (!done.ok) {
      ids.forEach((id) => held.delete(id))
      await load()
    }
    return done.ok
  }
  const keep = async (ids: number[]): Promise<boolean> => (await change(() => NewsroomService.keep(ids))).ok
  const skip = async (ids: number[], undo = false): Promise<boolean> => (await change(() => NewsroomService.skip(ids, undo))).ok
  const clear = async (what: { ids: number[] } | { scope: 'read' | 'all' }): Promise<number | null> => {
    const done = await change(() => NewsroomService.clear(what))
    return done.ok ? done.value : null
  }
  /** Asks for a check now; the row says it is running until the server says how it ended. */
  async function run(id: number): Promise<boolean> {
    actionError.value = ''
    try {
      const started = await NewsroomService.run(id)
      watches.value = watches.value.map((w) => (w.id === id ? started : w))
      return true
    } catch (e) {
      actionError.value = reasonOf(e, NEWSROOM_ACTION_FAILED)
      return false
    }
  }

  watch(filter, () => {
    held = new Set()
    void load()
  }, { deep: true })
  watch(active, (on) => { if (on) void load() })
  onMounted(load)
  usePolling(load, POLL_INTERVAL_MS)
  usePolling(() => { if (watches.value.some((w) => w.check?.running)) void load() }, CHECK_POLL_MS)

  return { watches, feed, filter, loading, error, stale, actionError, saving, load, create, save, remove, markRead, keep, skip, clear, run }
}
