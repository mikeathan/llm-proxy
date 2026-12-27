import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetServerVersion, useServerVersion } from '../../../composables/system/useServerVersion'
import { AdminApiService } from '../../../services/admin/adminService'

vi.mock('../../../services/admin/adminService', () => ({ AdminApiService: { fetchVersion: vi.fn() } }))
const fetchVersion = vi.mocked(AdminApiService.fetchVersion)
const build = (version: string, commit = 'a', build_date = 'd') => ({ version, commit, build_date })

describe('the build this tab was loaded with', () => {
  beforeEach(() => { resetServerVersion(); vi.resetAllMocks() })

  it('is the first one the server told of, and a later one makes the tab old', async () => {
    const server = useServerVersion()
    fetchVersion.mockResolvedValue(build('v1'))
    await server.check()
    await server.check()
    expect(server.stale.value).toBe(false)
    fetchVersion.mockResolvedValue(build('v2'))
    await server.check()
    expect(server.stale.value).toBe(true)
    expect(server.version.value).toBe('v1')
  })

  it.each([['commit', build('v1', 'b')], ['build date', build('v1', 'a', 'e')]])('is told apart by its %s too', async (_name, next) => {
    const server = useServerVersion()
    fetchVersion.mockResolvedValueOnce(build('v1')).mockResolvedValueOnce(next)
    await server.check()
    await server.check()
    expect(server.stale.value).toBe(true)
  })

  it('takes the first answer that arrives, where the one at the start was refused', async () => {
    const server = useServerVersion()
    fetchVersion.mockRejectedValueOnce(new Error('401')).mockResolvedValue(build('v1'))
    await server.check()
    await server.check()
    expect(server.version.value).toBe('v1')
    expect(server.stale.value).toBe(false)
  })

  it('is not called old when the server does not answer', async () => {
    const server = useServerVersion()
    fetchVersion.mockResolvedValueOnce(build('v1')).mockRejectedValue(new Error('down'))
    await server.check()
    await server.check()
    expect(server.stale.value).toBe(false)
  })
})
