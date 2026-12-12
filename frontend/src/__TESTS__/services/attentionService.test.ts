import { describe, it, expect, vi, afterEach } from 'vitest'
import { AttentionService } from '../../services/attentionService'

afterEach(() => vi.unstubAllGlobals())

describe('AttentionService', () => {
  it('reads the held messages', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ enabled: true, digest_at: '08:00', items: [] }) })
    vi.stubGlobal('fetch', fetchMock)
    expect(await AttentionService.held()).toEqual({ enabled: true, digest_at: '08:00', items: [] })
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/attention/held')
  })

  it('reads a missing list as empty and reports a refusal', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({ enabled: false, digest_at: '08:00' }) }))
    expect((await AttentionService.held()).items).toEqual([])
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 500, text: async () => '{"error":"nope"}' }))
    await expect(AttentionService.held()).rejects.toThrow()
  })
})
