import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SourceDiscover from '../../../components/agents/SourceDiscover.vue'
import { blankSourceForm } from '../../../domain/sources'

const service = vi.hoisted(() => ({ discover: vi.fn() }))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: service }))
vi.mock('../../../services/httpClient', () => ({ isPassphraseRefused: () => false }))

const form = { ...blankSourceForm(), name: 'jellyfin', url: 'http://192.168.50.10:8096', auth_kind: 'header' as const, auth_header: 'X-Emby-Token', secret: 'k' }

describe('SourceDiscover', () => {
  beforeEach(() => vi.clearAllMocks())

  it('sends the form with the typed description path, lists what was found, and hands on only the ticked reads', async () => {
    service.discover.mockResolvedValue({ ok: true, found: { spec_path: '/api-docs/openapi.json', title: 'Jellyfin API', reads: [
      { path: '/System/Info', name: 'info', about: 'Gets information.' }, { path: '/Items/Counts', name: 'counts' }], need_values: 40 } })
    const w = mount(SourceDiscover, { props: { form, canRun: true, room: 16 }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="source-discover-toggle"]').trigger('click')
    await w.get('[data-test="source-discover-path"]').setValue('/api-docs/openapi.json')
    await w.get('[data-test="source-discover-run"]').trigger('click')
    await flushPromises()
    expect(service.discover).toHaveBeenCalledWith(expect.objectContaining({ url: form.url, secret: 'k', spec_path: '/api-docs/openapi.json' }))
    expect(w.get('[data-test="source-discover-found"]').text()).toContain('Jellyfin API')
    expect(w.text()).toContain('40 more need a value')
    await w.findAll('[data-test="source-discover-pick"]')[1]!.setValue(true)
    await w.get('[data-test="source-discover-add"]').trigger('click')
    expect(w.emitted('add')).toEqual([[[{ path: '/Items/Counts', name: 'counts' }]]])
  })

  it('says why nothing was found', async () => {
    service.discover.mockResolvedValue({ ok: false, problem: 'the API description is not JSON (it looks like YAML), which is not read: add reads by hand' })
    const w = mount(SourceDiscover, { props: { form, canRun: true, room: 16 }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="source-discover-toggle"]').trigger('click')
    await w.get('[data-test="source-discover-run"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="source-discover-problem"]').text()).toContain('YAML')
  })

  it('stays folded to one button until it is asked for', () => {
    const w = mount(SourceDiscover, { props: { form, canRun: true, room: 16 }, global: { stubs: { Icon: true } } })
    expect(w.find('[data-test="source-discover-panel"]').exists()).toBe(false)
  })

  it('cannot run without what a test needs', async () => {
    const w = mount(SourceDiscover, { props: { form, canRun: false, room: 16 }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="source-discover-toggle"]').trigger('click')
    expect(w.get('[data-test="source-discover-run"]').attributes('disabled')).toBeDefined()
  })
})
