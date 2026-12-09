import { afterEach, describe, expect, it, vi } from 'vitest'
import { AdminApiService } from '../../../services/admin/adminService'

// After Restart, a backend that answers counts as back: healthy, or up and asking to sign in again.
afterEach(() => vi.unstubAllGlobals())

describe('AdminApiService.probeHealth', () => {
  it.each([
    [200, true],
    [401, true],
    [503, false],
  ])('a %i from the health route counts as up: %s', async (status, up) => {
    const f = vi.fn().mockResolvedValue(new Response('{}', { status }))
    vi.stubGlobal('fetch', f)
    expect(await AdminApiService.probeHealth()).toBe(up)
    expect(f.mock.calls[0]![0]).toBe('/admin/api/health')
  })

  it('a backend that does not answer is down', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    expect(await AdminApiService.probeHealth()).toBe(false)
  })
})
