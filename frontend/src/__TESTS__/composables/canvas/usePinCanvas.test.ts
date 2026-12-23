import { beforeEach, describe, expect, it, vi } from 'vitest'
import { usePinCanvas } from '../../../composables/canvas/usePinCanvas'
import { DashboardService } from '../../../services/dashboard/dashboardService'
import { DispatcherService } from '../../../services/automation/dispatcherService'
import type { DashboardLayout } from '../../../types/dashboard'

vi.mock('../../../services/dashboard/dashboardService', () => ({ DashboardService: { layout: vi.fn(), save: vi.fn() } }))
vi.mock('../../../services/automation/dispatcherService', () => ({ DispatcherService: { writeWorkspaceFile: vi.fn(), deleteWorkspacePath: vi.fn() } }))

const dashboard = vi.mocked(DashboardService)

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(DispatcherService.writeWorkspaceFile).mockResolvedValue(undefined as never)
  dashboard.save.mockImplementation(async (l) => l)
})

describe('usePinCanvas', () => {
  it('saves a pin on a Home that has sections with a place for the new card', async () => {
    const stored: DashboardLayout = {
      boards: [{ id: 'home', name: 'Home', sections: [{ id: 'main', name: '', columns: [6, 6] }], cards: [{ id: 'host-health', cols: 12, rows: 1, section: 'main', column: 0 }] }],
    }
    dashboard.layout.mockResolvedValue(stored)
    expect(await usePinCanvas(() => 'ws').pin({ kind: 'svg', source: '<p>hi</p>' })).toBe(true)
    const saved = dashboard.save.mock.calls[0]![0] as DashboardLayout
    const pinned = saved.boards[0]!.cards.find((c) => c.canvas)!
    expect(pinned).toMatchObject({ section: 'main', x: expect.any(Number) })
  })

  it('saves a pin on a Home without sections as before, with no place on the card', async () => {
    dashboard.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] }] })
    expect(await usePinCanvas(() => 'ws').pin({ kind: 'svg', source: '<p>hi</p>' })).toBe(true)
    const saved = dashboard.save.mock.calls[0]![0] as DashboardLayout
    expect(saved.boards[0]!.cards.find((c) => c.canvas)!.section).toBeUndefined()
  })

  it('pins an image file that is already in the workspace: no file is written, and the card names the file', async () => {
    dashboard.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] }] })
    expect(await usePinCanvas(() => 'ws').pinImage('ws', 'snaps/door.webp')).toBe(true)
    expect(DispatcherService.writeWorkspaceFile).not.toHaveBeenCalled()
    const saved = dashboard.save.mock.calls[0]![0] as DashboardLayout
    expect(saved.boards[0]!.cards.find((c) => c.canvas)!.canvas).toMatchObject({ kind: 'image', workspace: 'ws', path: 'snaps/door.webp' })
  })
})
