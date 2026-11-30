import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const grantsService = vi.hoisted(() => ({ get: vi.fn(), preview: vi.fn(), save: vi.fn(), narrow: vi.fn() }))
vi.mock('../../../../services/admin/grantsService', () => ({ GrantsService: grantsService }))

import WorkspaceGrants from '../../../../components/AgentIde/workspace/WorkspaceGrants.vue'

const PLATFORM = 'On this computer the kernel does not confine the terminal.'

async function mountGrants(grants: { path: string; mode: 'read' | 'write' }[] = [], moved?: unknown) {
  grantsService.get.mockResolvedValue({ grants, platform: PLATFORM, moved })
  const w = mount(WorkspaceGrants, { props: { workspaceId: 'ws' }, global: { stubs: { Icon: true } } })
  await flushPromises()
  const button = (name: RegExp) => w.findAll('button').find((b) => name.test(b.text()))
  return { w, button }
}

describe('WorkspaceGrants', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists the folders with what each allows, and says what a grant is on this computer', async () => {
    const { w } = await mountGrants([{ path: '/a', mode: 'read' }, { path: '/b', mode: 'write' }])
    const rows = w.findAll('[data-test="grant"]').map((r) => r.text())
    expect(rows[0]).toContain('/a')
    expect(rows[0]).toMatch(/read only/i)
    expect(rows[1]).toMatch(/read and change/i)
    expect(w.get('[data-test="grants-platform"]').text()).toBe(PLATFORM)
  })

  it('adds a folder only after a preview, and saves it through the passphrase route', async () => {
    const { w, button } = await mountGrants()
    await w.get('input[type="text"]').setValue('/x')
    grantsService.preview.mockResolvedValue({ verdicts: [{ path: '/x', mode: 'read', change: 'added' }], widens: true, refused: false })
    await button(/^check$/i)!.trigger('click')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(grantsService.preview).toHaveBeenCalledWith('ws', [{ path: '/x', mode: 'read' }])
    expect(grantsService.save).not.toHaveBeenCalled()
    grantsService.save.mockResolvedValue({ grants: [{ path: '/x', mode: 'read' }], platform: PLATFORM })
    await button(/add the folder/i)!.trigger('click')
    await flushPromises()
    expect(grantsService.save).toHaveBeenCalledWith('ws', [{ path: '/x', mode: 'read' }])
    expect(w.text()).toContain('/x')
  })

  it('says why a folder cannot be granted and offers no way to add it', async () => {
    const { w, button } = await mountGrants()
    await w.get('input[type="text"]').setValue('/')
    grantsService.preview.mockResolvedValue({
      verdicts: [{ path: '/', mode: 'read', change: 'added', refused: 'grant refused: the system root is never a valid target' }],
      widens: true,
      refused: true,
    })
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.text()).toMatch(/cannot be granted/i)
    expect(w.text()).toContain('system root')
    expect(button(/add the folder/i)).toBeUndefined()
  })

  it('narrows without the passphrase route: make read only and remove', async () => {
    const { button } = await mountGrants([{ path: '/b', mode: 'write' }])
    grantsService.narrow.mockResolvedValue({ grants: [{ path: '/b', mode: 'read' }], platform: PLATFORM })
    await button(/make read only/i)!.trigger('click')
    await flushPromises()
    expect(grantsService.narrow).toHaveBeenCalledWith('ws', [{ path: '/b', mode: 'read' }])
    grantsService.narrow.mockResolvedValue({ grants: [], platform: PLATFORM })
    await button(/^remove$/i)!.trigger('click')
    await flushPromises()
    expect(grantsService.narrow).toHaveBeenLastCalledWith('ws', [])
    expect(grantsService.save).not.toHaveBeenCalled()
  })

  it('letting the assistant change a read folder goes through save (the passphrase route)', async () => {
    const { button } = await mountGrants([{ path: '/a', mode: 'read' }])
    grantsService.save.mockResolvedValue({ grants: [{ path: '/a', mode: 'write' }], platform: PLATFORM })
    await button(/allow changes/i)!.trigger('click')
    await flushPromises()
    expect(grantsService.save).toHaveBeenCalledWith('ws', [{ path: '/a', mode: 'write' }])
    expect(grantsService.narrow).not.toHaveBeenCalled()
  })

  it('shows the notice of the move from the old lists, with what was dropped', async () => {
    const { w } = await mountGrants([], { moved: [], dropped: [{ workspace: 'ws', path: '/', reason: 'it is the system root' }] })
    expect(w.text()).toContain('Your folder lists were moved')
    expect(w.text()).toContain('it is the system root')
  })
})
