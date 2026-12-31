import { computed, onMounted, ref, watch } from 'vue'
import { LAB_NOT_READ, LAB_NOT_SAVED, LAB_NOT_STARTED, LAB_POLL_MS } from '../../constants/lab'
import { LabService } from '../../services/lab/labService'
import { HttpError } from '../../services/httpClient'
import { errorMessage } from '../../utils/errors'
import { usePersistedState } from '../ui/usePersistedState'
import { usePolling } from '../ui/usePolling'
import { noteLabList } from './useLabActivity'
import type { LabBrief, LabChange, LabEdit, LabExperiment, LabModelTotal, LabPurpose, LabVersion } from '../../types/lab'
import type { WidgetFault } from '../../types/widgets'

const NOT_THERE = 404
const newest = (versions: readonly LabVersion[]): LabVersion | null => versions[versions.length - 1] ?? null

/**
 * The Lab's experiments and the one that is open (ADR-0188). The server keeps them and goes on building when this page is closed, so everything here is read
 * from it: the list, the open experiment while its build runs, and a version's page when it is first shown. The page shown is the newest finished one until
 * the owner picks another, so a change that is being built, or that failed, leaves what they had on the screen.
 */
export function useLab() {
  const list = ref<LabBrief[]>([])
  /** What each model took for all of them. */
  const models = ref<LabModelTotal[]>([])
  const loading = ref(true)
  /** Why the last read failed, gone with the next that works, and why the last thing the owner asked for was refused, which stays until they ask again. */
  const unread = ref('')
  const refused = ref('')
  const problem = computed(() => refused.value || unread.value)
  const busy = ref(false)
  const openId = usePersistedState<string>('lab-open', { version: 1, parse: (d) => (typeof d === 'string' ? d : null), fallback: '' })
  const experiment = ref<LabExperiment | null>(null)
  const picked = ref(0)
  const code = ref('')
  /** A second version beside the one that is shown, 0 for none, and its page. */
  const compared = ref(0)
  const comparedCode = ref('')
  // A version never changes once it is finished, so its page is read once.
  const pages = new Map<string, string>()

  const last = computed<LabVersion | null>(() => newest(experiment.value?.versions ?? []))
  const building = computed(() => last.value?.state === 'building')
  const shown = computed<LabVersion | null>(() => {
    const ready = experiment.value?.versions.filter((v) => v.state === 'ready') ?? []
    return ready.find((v) => v.n === picked.value) ?? newest(ready)
  })

  function close(): void {
    openId.value = ''
    experiment.value = null
    picked.value = 0
    refused.value = ''
    stopComparing()
  }

  /** Shows an answer about the experiment that is open; one that comes late, after another was opened, is dropped. */
  function take(e: LabExperiment): void {
    if (e.id === openId.value) experiment.value = e
  }

  async function refresh(): Promise<void> {
    try {
      const id = openId.value
      const [kept, open] = await Promise.all([LabService.list(), id ? LabService.open(id).catch(goneOr) : null])
      list.value = kept.experiments
      noteLabList(kept.experiments)
      models.value = kept.models
      if (open) take(open)
      else if (id && id === openId.value) close()
      unread.value = ''
    } catch (e) {
      unread.value = errorMessage(e, LAB_NOT_READ)
    } finally {
      loading.value = false
    }
  }
  /** An experiment deleted in another browser is simply no longer open here. */
  function goneOr(e: unknown): null {
    if (e instanceof HttpError && e.status === NOT_THERE) return null
    throw e
  }

  async function open(id: string): Promise<void> {
    close()
    openId.value = id
    await refresh()
  }

  watch(() => (experiment.value && shown.value ? `${experiment.value.id}/${shown.value.n}` : ''), async (key) => {
    code.value = pages.get(key) ?? ''
    if (shown.value?.n === compared.value) stopComparing()
    if (!key || code.value || !experiment.value || !shown.value) return
    const page = await pageOf(experiment.value.id, shown.value.n)
    if (experiment.value && shown.value && key === `${experiment.value.id}/${shown.value.n}`) code.value = page
  })
  /** The page of a version, '' with the reason said when it cannot be read. */
  async function pageOf(id: string, n: number): Promise<string> {
    const key = `${id}/${n}`
    try {
      const page = pages.get(key) ?? (await LabService.code(id, n))
      pages.set(key, page)
      return page
    } catch (e) {
      unread.value = errorMessage(e, LAB_NOT_READ)
      return ''
    }
  }
  function stopComparing(): void {
    compared.value = 0
    comparedCode.value = ''
  }
  async function compare(n: number): Promise<void> {
    stopComparing()
    compared.value = n
    const page = n ? await pageOf(openId.value, n) : ''
    if (compared.value === n) comparedCode.value = page
  }
  /** Only for the log: a report that does not arrive changes nothing on the screen. */
  function reportFault(n: number, fault: WidgetFault): void {
    void LabService.fault(openId.value, n, fault).catch(() => {})
  }

  /** Keeps the small picture of a version for the list. The owner did not ask for it, so one that cannot be kept is no fault to tell of: the next time it is shown, it is taken again. */
  async function keepPicture(n: number, picture: Blob): Promise<void> {
    try {
      await LabService.savePicture(openId.value, n, picture)
      await refresh()
    } catch { /* as said above */ }
  }

  /** Runs something the owner asked for and reads the list again; false, with why, when it was refused. */
  async function act(run: () => Promise<unknown>, failed: string): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    refused.value = ''
    try {
      await run()
      await refresh()
      return true
    } catch (e) {
      refused.value = errorMessage(e, failed)
      return false
    } finally {
      busy.value = false
    }
  }
  /** Starts a build and follows it: the newest finished version is shown again once it is done. */
  const build = (start: () => Promise<LabExperiment>) => act(async () => {
    const e = await start()
    openId.value = e.id
    picked.value = 0
    take(e)
  }, LAB_NOT_STARTED)

  const create = (request: string, model: string, purpose: LabPurpose) => build(() => LabService.create(request, model, purpose))
  const change = (asked: LabChange) => build(() => LabService.change(openId.value, shown.value?.n ?? 0, asked))
  const retry = () => build(() => LabService.retry(openId.value))
  const stop = (id: string) => act(() => LabService.stop(id), LAB_NOT_SAVED)
  const update = (id: string, edit: LabEdit) => act(() => LabService.update(id, edit), LAB_NOT_SAVED)
  const remove = (id: string) => act(() => LabService.remove(id), LAB_NOT_SAVED)
  const removeAll = () => act(() => LabService.removeAll(), LAB_NOT_SAVED)
  const pick = (n: number) => { picked.value = n }

  const anyBuilding = computed(() => building.value || list.value.some((e) => e.state === 'building'))
  usePolling(() => { if (anyBuilding.value || unread.value) void refresh() }, LAB_POLL_MS)
  onMounted(refresh)

  return { list, models, loading, problem, busy, openId, experiment, last, building, shown, code, compared, comparedCode, compare, keepPicture, reportFault, open, close, create, change, retry, stop, update, remove, removeAll, pick, refresh }
}
