import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { useDashboard } from '../../../composables/dashboard/useDashboard'
import { DashboardService } from '../../../services/dashboard/dashboardService'
import { useToast } from '../../../composables/useToast'
import { BOARD_TEMPLATES, HOME_BOARD_ID } from '../../../constants/dashboard'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { DashboardLayout } from '../../../types/dashboard'

vi.mock('../../../services/dashboard/dashboardService', () => ({
  DashboardService: { layout: vi.fn(), save: vi.fn(), reset: vi.fn() },
}))

const known = new Set(BOARD_TEMPLATES.flatMap((t) => t.cards.map((c) => c.id)))
const service = vi.mocked(DashboardService)

// Home ships minimal, so tests that arrange cards start from a Home a person has filled.
const filledHome: DashboardLayout = { boards: [{ id: HOME_BOARD_ID, name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }, { id: 'running-now', cols: 4, rows: 1 }, { id: 'recent-runs', cols: 8, rows: 1 }] }] }

async function opened(stored: DashboardLayout = { boards: [] }) {
  service.layout.mockResolvedValue(stored)
  service.save.mockImplementation(async (l) => l)
  const d = useDashboard(known)
  await d.load()
  return d
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.stubGlobal('localStorage', memoryStorage())
  useToast().toasts.value = []
})

describe('useDashboard', () => {
  it('shows the shipped boards while the server has nothing, and opens on Home', async () => {
    const d = await opened()
    expect(d.boards.value.map((b) => b.id)).toEqual(BOARD_TEMPLATES.map((t) => t.id))
    expect(d.board.value?.id).toBe(HOME_BOARD_ID)
    expect(d.arrangement.value).toBe('shipped')
    expect(service.save).not.toHaveBeenCalled()
  })

  it('still shows the shipped boards, and says why, when the layout cannot be read', async () => {
    service.layout.mockRejectedValue(new Error('down'))
    const d = useDashboard(known)
    await d.load()
    expect(d.error.value).toBe('down')
    expect(d.boards.value.length).toBeGreaterThan(0)
  })

  it('shows an edit at once and saves the whole layout', async () => {
    const d = await opened(filledHome)
    d.resize('host-health', { cols: 6 })
    expect(d.board.value?.cards[0]?.cols).toBe(6)
    expect(d.arrangement.value).toBe('custom')
    await flushPromises()
    expect(service.save).toHaveBeenCalledTimes(1)
    expect(service.save.mock.calls[0]![0].boards[0]!.cards[0]!.cols).toBe(6)
  })

  it('puts the layout back and says so when a save fails', async () => {
    const d = await opened(filledHome)
    service.save.mockRejectedValue(new Error('no'))
    d.remove('running-now')
    expect(d.board.value?.cards.some((c) => c.id === 'running-now')).toBe(false)
    await flushPromises()
    expect(d.board.value?.cards.some((c) => c.id === 'running-now')).toBe(true)
    expect(useToast().toasts.value.map((t) => t.type)).toContain('error')
  })

  it('arranges the open board in one choice of columns, keeps heights, and goes back to shipped', async () => {
    const d = await opened(filledHome)
    d.resize('host-health', { rows: 2 })
    d.arrangeBoard([[12]])
    // The untitled sections an old board reads as join into one, so the choice gives one section, not one per wide card.
    expect(d.board.value?.sections?.map((x) => x.columns)).toEqual([[12]])
    expect(d.board.value?.cards.find((c) => c.id === 'host-health')?.rows).toBe(2)
    expect(d.arrangement.value).toBe('one')
    d.setSpacing('roomy')
    expect(d.board.value?.spacing).toBe('roomy')
    d.resetBoard()
    expect(d.arrangement.value).toBe('shipped')
    expect(d.board.value?.spacing).toBe('roomy')
  })

  it('takes a card off the open board with an undo that puts it back in its place', async () => {
    const d = await opened(filledHome)
    const before = d.board.value!.cards.map((c) => c.id)
    const undo = d.remove('recent-runs')
    expect(d.board.value!.cards.some((c) => c.id === 'recent-runs')).toBe(false)
    undo()
    expect(d.board.value!.cards.map((c) => c.id)).toEqual(before)
  })

  // filledHome has a full-width card and two narrower: it reads as a section of one column and a section of two.
  it('reads a layout saved without sections as sections, and saves them with the first edit', async () => {
    const d = await opened(filledHome)
    expect(d.board.value!.sections).toBeUndefined()
    d.moveTo('running-now', 'section-2', 1, null)
    expect(d.board.value!.sections).toEqual([{ id: 'main', name: '', columns: [12] }, { id: 'section-2', name: '', columns: [6, 6] }])
    expect(d.board.value!.cards.map((c) => [c.id, c.section, c.column])).toEqual([['host-health', 'main', 0], ['recent-runs', 'section-2', 1], ['running-now', 'section-2', 1]])
    await flushPromises()
    expect(service.save.mock.calls[0]![0].boards[0]!.cards.every((c) => c.section !== undefined)).toBe(true)
  })

  it('moves a card one place inside its column, and changes nothing at the end of it', async () => {
    const d = await opened(filledHome)
    d.moveTo('running-now', 'section-2', 1, null)
    d.moveWithin('running-now', -1)
    expect(d.board.value!.cards.map((c) => c.id)).toEqual(['host-health', 'running-now', 'recent-runs'])
    await flushPromises()
    service.save.mockClear()
    d.moveWithin('running-now', -1)
    d.moveWithin('nothing-here', 1)
    await flushPromises()
    expect(service.save).not.toHaveBeenCalled()
  })

  it('adds, renames, resizes, orders and removes sections, and keeps every card in a real place', async () => {
    const d = await opened(filledHome)
    d.addSection()
    const added = d.board.value!.sections![2]!.id
    d.renameSection(added, 'Garden')
    d.setColumns(added, [4, 8])
    d.moveTo('running-now', added, 1, null)
    expect(d.board.value!.sections![2]).toEqual({ id: added, name: 'Garden', columns: [4, 8] })
    d.moveSection(added, -1)
    expect(d.board.value!.sections!.map((x) => x.id)).toEqual(['main', added, 'section-2'])
    d.removeSection(added)
    expect(d.board.value!.sections!.map((x) => x.id)).toEqual(['main', 'section-2'])
    expect(d.board.value!.cards.find((c) => c.id === 'running-now')).toMatchObject({ section: 'main', column: 0 })
  })

  it('settles a card added to a board that has sections', async () => {
    const d = await opened(filledHome)
    d.arrangeBoard([[6, 6]])
    d.add({ id: 'radio-findings', cols: 4, rows: 1 })
    expect(d.board.value!.cards.find((c) => c.id === 'radio-findings')).toMatchObject({ section: 'main' })
  })

  it('pins a card from a stack board to Home', async () => {
    const d = await opened()
    d.open('radio')
    expect(d.pinned('radio-findings')).toBe(false)
    d.pin('radio-findings')
    expect(d.pinned('radio-findings')).toBe(true)
    await flushPromises()
    expect(service.save).toHaveBeenCalled()
  })

  it('adds a board, opens it, and falls back to Home when the open board is removed', async () => {
    const d = await opened()
    d.addBoardFrom()
    expect(d.board.value?.name).toBe('New board')
    const id = d.activeId.value
    d.removeBoardById(id)
    expect(d.board.value?.id).toBe(HOME_BOARD_ID)
  })

  it('opens Home when the remembered board no longer exists', async () => {
    vi.stubGlobal('localStorage', memoryStorage({ 'admin-ui:dashboard-board': JSON.stringify({ version: 1, data: 'gone' }) }))
    const d = await opened()
    expect(d.board.value?.id).toBe(HOME_BOARD_ID)
  })

  it('forgets the stored layout on request', async () => {
    const d = await opened()
    service.reset.mockResolvedValue({ boards: [] })
    service.layout.mockResolvedValue({ boards: [] })
    d.removeBoardById('radio')
    await d.resetAll()
    expect(service.reset).toHaveBeenCalled()
    expect(d.boards.value.some((b) => b.id === 'radio')).toBe(true)
  })
})
