import { computed, ref, watch } from 'vue'
import { SourcesService } from '../../services/agents/sourcesService'
import { errorMessage } from '../../utils/errors'
import { bodyOf, formOf } from '../../domain/sources'
import { useAgentsRefresh } from './useAgentsRefresh'
import { useToast } from '../useToast'
import { SOURCES_RELOAD_FAILED } from '../../constants/panels'
import type { HttpSource, SourceBody, SourceForm, SourcesAnswer, SourceTestAnswer } from '../../types/panels'

/**
 * The sources of Agents · Tools. A change and a test need only the sign-in (ADR-0150).
 * Sources review 2026-12-17: a test answer belongs to the source that was open when it was asked; opening another (clearTest) drops a late
 * answer and stops Test all. A list read again after the page already has one keeps the old list on a failure and says so in a notice. Turning a
 * source on or off, or removing it, says a failure in a notice only (the form's error line is for Save). `failing` remembers, for this visit,
 * which saved sources had a read fail its last test, so the rail can mark them after the owner moves on.
 */
export function useHttpSources() {
  const answer = ref<SourcesAnswer | null>(null)
  const loading = ref(true)
  const error = ref('')
  const actionError = ref('')
  const saving = ref(false)
  const testing = ref(false)
  const test = ref<SourceTestAnswer | null>(null)
  const refresh = useAgentsRefresh()
  const toast = useToast()
  const self = {}
  // The read the shown test answer is for: the source's name and the read's name.
  const tested = ref<{ source: string; read: string } | null>(null)
  // The last test of each read of the open source, by the read's name, so a list of reads can say how each one stands (Test all).
  const results = ref<Record<string, SourceTestAnswer>>({})
  // The read being tested now, '' when none.
  const testingRead = ref('')
  // Which open source the tests are for: clearTest moves it on, and an answer asked under an older one is dropped.
  let epoch = 0
  // The last test of each read, by source name, for this visit: a source is failing while any of its reads failed its last test.
  const lastTests = ref<Record<string, Record<string, boolean>>>({})
  const failing = computed(() => new Set(Object.entries(lastTests.value).filter(([, reads]) => Object.values(reads).some((ok) => !ok)).map(([name]) => name)))

  async function load(): Promise<void> {
    try {
      const next = await SourcesService.list()
      answer.value = { enabled: next.enabled, sources: next.sources ?? [], presets: next.presets ?? [] }
      error.value = ''
    } catch (e) {
      // The page already shows a list: keep it rather than swap the whole section for an error.
      if (answer.value) toast.error(errorMessage(e, SOURCES_RELOAD_FAILED))
      else error.value = errorMessage(e, 'The sources could not be read.')
    } finally {
      loading.value = false
    }
  }

  async function act(run: () => Promise<unknown>, inline = true): Promise<boolean> {
    saving.value = true
    actionError.value = ''
    try {
      await run()
      await load()
      refresh.bump(self)
      return true
    } catch (e) {
      const said = errorMessage(e, 'The change was not saved.')
      if (inline) actionError.value = said
      else toast.error(said)
      return false
    } finally {
      saving.value = false
    }
  }

  const add = (f: SourceForm) => act(() => SourcesService.add(bodyOf(f)))
  const save = (f: SourceForm, current: HttpSource) => act(() => SourcesService.update({ ...bodyOf(f), enabled: current.enabled }))
  const setEnabled = (s: HttpSource, enabled: boolean) => act(() => SourcesService.update({ ...bodyOf(formOf(s)), enabled }), false)
  async function remove(name: string): Promise<boolean> {
    const done = await act(() => SourcesService.remove(name), false)
    if (done) {
      const { [name]: _gone, ...rest } = lastTests.value
      lastTests.value = rest
    }
    return done
  }

  /** Tests one read: of the form as typed (testForm), or of a saved source by its name with its stored key (testSaved). */
  async function runTest(body: SourceBody): Promise<void> {
    const mine = epoch
    testing.value = true
    test.value = null
    tested.value = { source: body.name, read: body.read ?? '' }
    testingRead.value = body.read ?? ''
    let answer: SourceTestAnswer
    try {
      answer = await SourcesService.test(body)
    } catch (e) {
      answer = { ok: false, problem: errorMessage(e, 'The test could not run.') }
    }
    if (mine !== epoch) return
    test.value = answer
    const read = answer.read ?? body.read ?? ''
    if (read) {
      results.value = { ...results.value, [read]: answer }
      lastTests.value = { ...lastTests.value, [body.name]: { ...lastTests.value[body.name], [read]: answer.ok } }
    }
    testing.value = false
    testingRead.value = ''
  }
  const testForm = (f: SourceForm, read: string) => runTest({ ...bodyOf(f), read })
  const testSaved = (name: string, read: string) => runTest({ name, read })
  /** Tests every read of the form as typed, one after another: a service is never asked for all of them at once. Opening another source stops it. */
  async function testAllForm(f: SourceForm): Promise<void> {
    const mine = epoch
    for (const r of f.reads.filter((r) => r.name.trim() !== '' && r.path.trim() !== '')) {
      if (mine !== epoch) return
      await testForm(f, r.name.trim())
    }
  }
  const clearTest = () => {
    epoch += 1
    test.value = null
    tested.value = null
    results.value = {}
    testing.value = false
    testingRead.value = ''
  }

  // A change made elsewhere on the page (an undo, a panel) reloads this list; its own change has read it already.
  watch(refresh.tick, () => { if (refresh.byOther(self)) void load() })

  return { answer, loading, error, actionError, saving, testing, testingRead, test, tested, results, failing, load, add, save, setEnabled, remove, testForm, testAllForm, testSaved, clearTest }
}
