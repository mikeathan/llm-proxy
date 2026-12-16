import { ref, watch } from 'vue'
import { SourcesService } from '../../services/agents/sourcesService'
import { errorMessage } from '../../utils/errors'
import { bodyOf, formOf } from '../../domain/sources'
import { useAgentsRefresh } from './useAgentsRefresh'
import type { HttpSource, SourceBody, SourceForm, SourcesAnswer, SourceTestAnswer } from '../../types/panels'

/** The HTTP sources of Agents · Tools. Every write and test needs the passphrase; the shared HTTP client asks for it. */
export function useHttpSources() {
  const answer = ref<SourcesAnswer | null>(null)
  const loading = ref(true)
  const error = ref('')
  const actionError = ref('')
  const saving = ref(false)
  const testing = ref(false)
  const test = ref<SourceTestAnswer | null>(null)
  const refresh = useAgentsRefresh()
  // The read the shown test answer is for: the source's name and the read's name.
  const tested = ref<{ source: string; read: string } | null>(null)
  // The last test of each read of the open source, by the read's name, so a list of reads can say how each one stands (Test all).
  const results = ref<Record<string, SourceTestAnswer>>({})
  // The read being tested now, '' when none.
  const testingRead = ref('')

  async function load(): Promise<void> {
    try {
      const next = await SourcesService.list()
      answer.value = { enabled: next.enabled, sources: next.sources ?? [], presets: next.presets ?? [] }
      error.value = ''
    } catch (e) {
      error.value = errorMessage(e, 'The HTTP sources could not be read.')
    } finally {
      loading.value = false
    }
  }

  async function act(run: () => Promise<unknown>): Promise<boolean> {
    saving.value = true
    actionError.value = ''
    try {
      await run()
      await load()
      refresh.bump()
      return true
    } catch (e) {
      actionError.value = errorMessage(e, 'The change was not saved.')
      return false
    } finally {
      saving.value = false
    }
  }

  const add = (f: SourceForm) => act(() => SourcesService.add(bodyOf(f)))
  const save = (f: SourceForm, current: HttpSource) => act(() => SourcesService.update({ ...bodyOf(f), enabled: current.enabled }))
  const setEnabled = (s: HttpSource, enabled: boolean) => act(() => SourcesService.update({ ...bodyOf(formOf(s)), enabled }))
  const remove = (name: string) => act(() => SourcesService.remove(name))

  /** Tests one read: of the form as typed (testForm), or of a saved source by its name with its stored key (testSaved). */
  async function runTest(body: SourceBody): Promise<void> {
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
    test.value = answer
    const read = answer.read ?? body.read ?? ''
    if (read) results.value = { ...results.value, [read]: answer }
    testing.value = false
    testingRead.value = ''
  }
  const testForm = (f: SourceForm, read: string) => runTest({ ...bodyOf(f), read })
  const testSaved = (name: string, read: string) => runTest({ name, read })
  /** Tests every read of the form as typed, one after another: a service is never asked for all of them at once. */
  async function testAllForm(f: SourceForm): Promise<void> {
    for (const r of f.reads.filter((r) => r.name.trim() !== '' && r.path.trim() !== '')) await testForm(f, r.name.trim())
  }
  const clearTest = () => {
    test.value = null
    tested.value = null
    results.value = {}
  }

  // A change made elsewhere on the page (an undo) reloads this list.
  watch(refresh.tick, load)

  return { answer, loading, error, actionError, saving, testing, testingRead, test, tested, results, load, add, save, setEnabled, remove, testForm, testAllForm, testSaved, clearTest }
}
