import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { holdBuild, releaseBuild, startBuildFollow } from '../../../composables/agents/buildFollow'
import { HttpError } from '../../../services/httpClient'
import { isBuilding, markBuilding } from '../../../utils/assistant/buildingSessions'
import type { FollowedBuild } from '../../../types/agentHousekeeping'

const scripts = vi.hoisted(() => ({ build: vi.fn() }))
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))

const build: FollowedBuild = { id: 'b1', conversationId: 'c1', workspace: 'ws', title: 'Globe', builds: 'widget' }
const publishBuilds = vi.fn()

describe('buildFollow', () => {
  beforeEach(() => { vi.resetAllMocks(); vi.useFakeTimers(); startBuildFollow({ publishBuilds }); markBuilding('c1', true) })
  afterEach(() => { holdBuild('b1'); releaseBuild(build, false); vi.useRealTimers() })

  it('takes over a running build when its last card leaves, and says when it is done', async () => {
    holdBuild('b1')
    holdBuild('b1')
    releaseBuild(build, true)
    await vi.advanceTimersByTimeAsync(20000)
    expect(scripts.build, 'another card still shows it').not.toHaveBeenCalled()
    scripts.build.mockResolvedValueOnce({ state: 'building' }).mockResolvedValue({ state: 'ready' })
    releaseBuild(build, true)
    await vi.advanceTimersByTimeAsync(5000)
    expect(isBuilding('c1')).toBe(true)
    await vi.advanceTimersByTimeAsync(5000)
    expect(isBuilding('c1')).toBe(false)
    expect(publishBuilds).toHaveBeenCalledWith([expect.objectContaining({ kind: 'build', outcome: 'ready', title: 'Globe', conversationId: 'c1', destination: 'workspaces' })])
    await vi.advanceTimersByTimeAsync(20000)
    expect(scripts.build).toHaveBeenCalledTimes(2)
  })

  it('stops when a card shows the build again, and never starts for one that had ended', async () => {
    holdBuild('b1')
    releaseBuild(build, true)
    holdBuild('b1')
    await vi.advanceTimersByTimeAsync(20000)
    releaseBuild(build, false)
    await vi.advanceTimersByTimeAsync(20000)
    expect(scripts.build).not.toHaveBeenCalled()
  })

  it('takes the mark off quietly when the build is gone, and gives up on a service that stays down', async () => {
    scripts.build.mockRejectedValueOnce(new HttpError('gone', '', 404))
    holdBuild('b1')
    releaseBuild(build, true)
    await vi.advanceTimersByTimeAsync(5000)
    expect(isBuilding('c1')).toBe(false)
    scripts.build.mockRejectedValue(new Error('down'))
    holdBuild('b1')
    releaseBuild(build, true)
    await vi.advanceTimersByTimeAsync(5000 * 60)
    expect(scripts.build).toHaveBeenCalledTimes(25)
    expect(publishBuilds).not.toHaveBeenCalled()
  })

  it('leads a build started on a page back to that page', async () => {
    scripts.build.mockResolvedValue({ state: 'failed' })
    const own = { ...build, conversationId: '', workspace: '', builds: 'script' as const }
    holdBuild('b1')
    releaseBuild(own, true)
    await vi.advanceTimersByTimeAsync(5000)
    expect(publishBuilds.mock.calls[0]![0][0]).toMatchObject({ outcome: 'failed', destination: 'agents', target: { query: { section: 'scripts' } } })
  })
})
