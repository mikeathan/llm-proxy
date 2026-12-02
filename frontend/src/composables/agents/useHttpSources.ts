import { ref } from 'vue'
import { SourcesService } from '../../services/agents/sourcesService'
import { errorMessage } from '../../utils/errors'
import type { HttpSource, SourceBody, SourceForm, SourcesAnswer, SourceTestAnswer } from '../../types/panels'

export const blankSourceForm = (): SourceForm => ({ name: '', about: '', url: '', auth_kind: 'none', auth_header: '', secret: '', fields: [] })

export const formOf = (s: HttpSource): SourceForm => ({
  name: s.name, about: s.about ?? '', url: s.url, auth_kind: s.auth_kind, auth_header: s.auth_header ?? '', secret: '', fields: s.fields.map((f) => ({ ...f })),
})

/** The body a form sends: rows with no path are left out, and the key only when one was typed (an empty box keeps the stored one). */
export function bodyOf(f: SourceForm): SourceBody {
  const fields = f.fields.map((x) => ({ label: x.label.trim(), path: x.path.trim(), ...(x.unit?.trim() ? { unit: x.unit.trim() } : {}) })).filter((x) => x.path !== '')
  return {
    name: f.name.trim(), about: f.about.trim(), url: f.url.trim(), auth_kind: f.auth_kind,
    ...(f.auth_kind === 'header' ? { auth_header: f.auth_header.trim() } : {}),
    ...(f.auth_kind !== 'none' && f.secret !== '' ? { secret: f.secret } : {}),
    fields,
  }
}

/** The HTTP sources of Agents · Tools. Every write and test needs the passphrase; the shared HTTP client asks for it. */
export function useHttpSources() {
  const answer = ref<SourcesAnswer | null>(null)
  const loading = ref(true)
  const error = ref('')
  const actionError = ref('')
  const saving = ref(false)
  const testing = ref(false)
  const test = ref<SourceTestAnswer | null>(null)

  async function load(): Promise<void> {
    try {
      const next = await SourcesService.list()
      answer.value = { enabled: next.enabled, sources: next.sources ?? [] }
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

  /** Tests the form as typed (testForm), or a saved source by its name with its stored key (testSaved). */
  async function runTest(body: SourceBody): Promise<void> {
    testing.value = true
    test.value = null
    try {
      test.value = await SourcesService.test(body)
    } catch (e) {
      test.value = { ok: false, problem: errorMessage(e, 'The test could not run.') }
    } finally {
      testing.value = false
    }
  }
  const testForm = (f: SourceForm) => runTest(bodyOf(f))
  const testSaved = (name: string) => runTest({ name })
  const clearTest = () => { test.value = null }

  return { answer, loading, error, actionError, saving, testing, test, load, add, save, setEnabled, remove, testForm, testSaved, clearTest }
}
