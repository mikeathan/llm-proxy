import { describe, expect, it, vi, beforeEach } from 'vitest'
import { ref } from 'vue'

const service = vi.hoisted(() => ({ get: vi.fn(), preview: vi.fn(), save: vi.fn() }))
vi.mock('../../../services/admin/grantsService', () => ({ GrantsService: service }))

import { useFolderSetup } from '../../../composables/assistant/useFolderSetup'
import { HttpError } from '../../../services/httpClient'

const setup = (mode: 'read' | 'write' = 'read') => useFolderSetup(ref('ws'), ref('/data/a'), ref(mode))
const state = (grants: { path: string; mode: 'read' | 'write' }[] = []) => ({ grants, platform: '' })

describe('useFolderSetup', () => {
  beforeEach(() => vi.clearAllMocks())

  it('offers a folder the server says would widen the grants, previewing the list with the folder added', async () => {
    service.get.mockResolvedValue(state([{ path: '/data/b', mode: 'read' }]))
    service.preview.mockResolvedValue({ verdicts: [{ path: '/data/a', mode: 'read', change: 'added' }], widens: true, refused: false })
    const s = setup()
    await s.load()
    expect(service.preview).toHaveBeenCalledWith('ws', [{ path: '/data/b', mode: 'read' }, { path: '/data/a', mode: 'read' }])
    expect(s.state.value).toBe('offered')
  })

  it('reads a folder already allowed (a replayed card) as added', async () => {
    service.get.mockResolvedValue(state([{ path: '/data/a', mode: 'write' }]))
    service.preview.mockResolvedValue({ verdicts: [{ path: '/data/a', mode: 'read', change: 'narrowed' }], widens: false, refused: false })
    const s = setup()
    await s.load()
    expect(s.state.value).toBe('added')
  })

  it('says a folder that can never be granted is refused, with the reason', async () => {
    service.get.mockResolvedValue(state())
    service.preview.mockResolvedValue({ verdicts: [{ path: '/data/a', mode: 'read', change: 'added', refused: 'it holds keys' }], widens: true, refused: true })
    const s = setup()
    await s.load()
    expect(s.state.value).toBe('refused')
    expect(s.message.value).toBe('it holds keys')
  })

  it('asking for write on a read folder replaces the entry instead of listing the folder twice', async () => {
    service.get.mockResolvedValue(state([{ path: '/data/a', mode: 'read' }]))
    service.save.mockResolvedValue(state())
    const s = setup('write')
    await s.add()
    expect(service.save).toHaveBeenCalledWith('ws', [{ path: '/data/a', mode: 'write' }])
    expect(s.state.value).toBe('added')
  })

  it('a cancelled passphrase leaves the card offered with a plain message', async () => {
    service.get.mockResolvedValue(state())
    service.preview.mockResolvedValue({ verdicts: [{ path: '/data/a', mode: 'read', change: 'added' }], widens: true, refused: false })
    service.save.mockRejectedValue(new HttpError('reauth_required', '', 403))
    const s = setup()
    await s.load()
    await s.add()
    expect(s.state.value).toBe('offered')
    expect(s.message.value).not.toBe('')
  })
})
