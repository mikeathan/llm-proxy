import { describe, expect, it, vi, beforeEach } from 'vitest'
import { ref } from 'vue'

const service = vi.hoisted(() => ({ previewScope: vi.fn(), scope: vi.fn(), updateScope: vi.fn() }))
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: service }))

import { useScanRangeSetup } from '../../../composables/assistant/useScanRangeSetup'
import { HttpError } from '../../../services/httpClient'

const offered = { ranges: ['192.168.1.0/24'], added: [{ cidr: '10.0.0.0/24', hosts: 254 }], widens: true }

describe('useScanRangeSetup', () => {
  beforeEach(() => vi.clearAllMocks())

  it('offers a block the server says would widen the ranges', async () => {
    service.previewScope.mockResolvedValue(offered)
    const s = useScanRangeSetup(ref('10.0.0.0/24'))
    await s.load()
    expect(service.previewScope).toHaveBeenCalledWith('10.0.0.0/24')
    expect(s.state.value).toBe('offered')
    expect(s.hosts.value).toBe(254)
    expect(s.tooBigForOneScan.value).toBe(false)
  })

  it('says a block that can never be added is refused, with the reason and no way to add it', async () => {
    service.previewScope.mockResolvedValue({ ranges: [], added: [], widens: false, refused: 'address cannot be scanned' })
    const s = useScanRangeSetup(ref('8.8.8.8/32'))
    await s.load()
    expect(s.state.value).toBe('refused')
  })

  it('reads a block already held (a replayed card) as added', async () => {
    service.previewScope.mockResolvedValue({ ranges: ['10.0.0.0/24'], added: [], widens: false })
    const s = useScanRangeSetup(ref('10.0.0.0/24'))
    await s.load()
    expect(s.state.value).toBe('added')
  })

  it('with nothing to add (scanning off, no block named) does not ask the server', async () => {
    const s = useScanRangeSetup(ref(''))
    await s.load()
    expect(s.state.value).toBe('scanning-off')
    expect(service.previewScope).not.toHaveBeenCalled()
  })

  it('warns when the block is more than one scan covers', async () => {
    service.previewScope.mockResolvedValue({ ranges: [], added: [{ cidr: '10.0.0.0/8', hosts: 16777214 }], widens: true })
    const s = useScanRangeSetup(ref('10.0.0.0/8'))
    await s.load()
    expect(s.tooBigForOneScan.value).toBe(true)
  })

  it('adds the block to the ranges read again just now, so a range edited elsewhere is kept', async () => {
    service.previewScope.mockResolvedValue(offered)
    service.scope.mockResolvedValue({ ranges: [{ cidr: '192.168.1.0/24', devices: 254 }, { cidr: '172.16.0.0/24', devices: 254 }] })
    service.updateScope.mockResolvedValue({})
    const s = useScanRangeSetup(ref('10.0.0.0/24'))
    await s.load()
    await s.add()
    expect(service.updateScope).toHaveBeenCalledWith({ entries: ['192.168.1.0/24', '172.16.0.0/24', '10.0.0.0/24'] })
    expect(s.state.value).toBe('added')
  })

  it('keeps the card offered and says nothing was added when the passphrase dialog is cancelled', async () => {
    service.previewScope.mockResolvedValue(offered)
    service.scope.mockResolvedValue({ ranges: [] })
    service.updateScope.mockRejectedValue(new HttpError('reauth_required', '', 403))
    const s = useScanRangeSetup(ref('10.0.0.0/24'))
    await s.load()
    await s.add()
    expect(s.state.value).toBe('offered')
    expect(s.message.value).toMatch(/nothing was changed.*passphrase/i)
    expect(s.busy.value).toBe(false)
  })

  it('keeps the card offered with the server\'s reason on another failure', async () => {
    service.previewScope.mockResolvedValue(offered)
    service.scope.mockResolvedValue({ ranges: [] })
    service.updateScope.mockRejectedValue(new HttpError('could not save', '', 500))
    const s = useScanRangeSetup(ref('10.0.0.0/24'))
    await s.load()
    await s.add()
    expect(s.state.value).toBe('offered')
    expect(s.message.value).toContain('could not save')
  })

  it('shows an error state, not a blank card, when the preview cannot be loaded', async () => {
    service.previewScope.mockRejectedValue(new Error('offline'))
    const s = useScanRangeSetup(ref('10.0.0.0/24'))
    await s.load()
    expect(s.state.value).toBe('error')
  })
})
