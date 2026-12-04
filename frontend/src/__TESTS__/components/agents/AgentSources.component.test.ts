import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AgentSources from '../../../components/agents/AgentSources.vue'
import { useAskPanel } from '../../../composables/ui/useAskPanel'
import { useLastWorkspace } from '../../../composables/ui/useLastWorkspace'
import { memoryStorage } from '../../helpers/memoryStorage'

const service = vi.hoisted(() => ({ list: vi.fn(), test: vi.fn() }))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: service }))

const source = {
  name: 'jellyfin', url: 'https://jf.example/Items', host: 'jf.example', enabled: true, auth_kind: 'none', has_secret: false, tool: 'source__jellyfin',
  reads: [{ name: 'movies', about: '', fields: [] }],
}

function mountSources() {
  return mount(AgentSources, { global: { stubs: { Icon: true, RouterLink: true } } })
}

describe('AgentSources: Fix with the assistant', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('localStorage', memoryStorage())
    useLastWorkspace().remember('workspace-1')
    useAskPanel().hide()
    useAskPanel().pending.value = ''
    service.list.mockResolvedValue({ enabled: true, sources: [source] })
  })

  const testRead = async (answer: { ok: boolean; problem?: string }) => {
    service.test.mockResolvedValue(answer)
    const w = mountSources()
    await flushPromises()
    await w.get('[data-test="source-row-read"] button').trigger('click')
    await flushPromises()
    return w
  }

  it('is not on a row that was not tested or whose test passed', async () => {
    const w = mountSources()
    await flushPromises()
    expect(w.find('[data-test="source-fix"]').exists()).toBe(false)
    expect((await testRead({ ok: true })).find('[data-test="source-fix"]').exists()).toBe(false)
  })

  it('appears after a failed test and puts the source and read in the assistant, without the problem text', async () => {
    const w = await testRead({ ok: false, problem: 'HTTP 401 for secret-token' })
    await w.get('[data-test="source-fix"]').trigger('click')
    const { open, pending } = useAskPanel()
    expect(open.value).toBe(true)
    expect(pending.value).toBe('My "jellyfin" HTTP source, read "movies" failed its test. Check what is saved and fix it.')
    expect(pending.value).not.toContain('401')
  })

  it('is not offered when no workspace is known to ask in', async () => {
    useLastWorkspace().forget('workspace-1')
    expect((await testRead({ ok: false, problem: 'x' })).find('[data-test="source-fix"]').exists()).toBe(false)
  })
})
