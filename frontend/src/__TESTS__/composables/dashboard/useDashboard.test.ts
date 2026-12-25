import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { useDashboard } from '../../../composables/dashboard/useDashboard'
import { DashboardService } from '../../../services/dashboard/dashboardService'
import * as grid from '../../../domain/dashboardGrid'
import { useToast } from '../../../composables/useToast'
import { BOARD_TEMPLATES, HOME_BOARD_ID, MAX_BOARDS } from '../../../constants/dashboard'
import { LAB_BOARD } from '../../../constants/lab'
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
    d.editOpen((b) => grid.sizeCard(b, 'host-health', { cols: 6 }))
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
    d.editOpen((b) => grid.sizeCard(b, 'host-health', { h: 6 }))
    d.arrangeBoard([[12]])
    expect(d.board.value?.cards.every((c) => c.cols === 12)).toBe(true)
    expect(d.board.value?.cards.find((c) => c.id === 'host-health')?.h).toBe(6)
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

  it('reads a layout saved before the grid, and saves it as one with the first edit', async () => {
    const d = await opened(filledHome)
    expect(d.board.value!.grid).toBeUndefined()
    d.editOpen((b) => grid.setNarrow(b, 'running-now', 'half'))
    await flushPromises()
    const saved = service.save.mock.calls[0]![0].boards[0]!
    expect(saved.grid).toBe(true)
    expect(saved.cards.map((c) => [c.id, c.section, c.x])).toEqual([['host-health', 'main', 0], ['running-now', 'main', 0], ['recent-runs', 'main', 4]])
  })

  it('saves nothing for an edit that changes nothing', async () => {
    const d = await opened(filledHome)
    d.editOpen((b) => grid.sizeCard(b, 'nothing-here', { cols: 3 }))
    await flushPromises()
    expect(service.save).not.toHaveBeenCalled()
  })

  it('adds a tab and opens it, adds cards to the open tab, and arranges only that tab', async () => {
    const d = await opened(filledHome)
    d.addTab()
    const added = d.tab.value!
    expect(d.board.value!.sections!.map((s) => s.id)).toEqual(['main', added])
    d.add({ id: 'radio-findings', cols: 4, rows: 1 })
    expect(d.board.value!.cards.find((c) => c.id === 'radio-findings')).toMatchObject({ section: added })
    d.arrangeBoard([[12]])
    expect(d.board.value!.cards.find((c) => c.id === 'radio-findings')!.cols).toBe(12)
    expect(d.board.value!.cards.find((c) => c.id === 'running-now')!.cols).toBe(4)
  })

  it('remembers the open tab of each board, shows all when it is gone, and opens the tab a linked card is on', async () => {
    const d = await opened(filledHome)
    d.addTab()
    const added = d.tab.value!
    d.open('radio')
    expect(d.tab.value).toBeNull()
    d.open(HOME_BOARD_ID)
    expect(d.tab.value).toBe(added)
    d.showCard('running-now')
    expect(d.tab.value).toBe('main')
    d.openTab(added)
    d.editOpen((b) => grid.removeSection(b, added))
    expect(d.tab.value).toBeNull()
  })

  it('opens the tab a linked card is on when the board is still stored as titled and untitled sections', async () => {
    // The untitled section is read as part of the tab above it, so it is no tab of its own.
    const d = await opened({ boards: [{ id: HOME_BOARD_ID, name: 'Home',
      sections: [{ id: 's1', name: 'One', columns: [12] }, { id: 's2', name: '', columns: [12] }, { id: 's3', name: 'Two', columns: [12] }],
      cards: [{ id: 'host-health', cols: 12, rows: 1, section: 's1' }, { id: 'running-now', cols: 12, rows: 1, section: 's2' }, { id: 'recent-runs', cols: 12, rows: 1, section: 's3' }] }] })
    d.openTab('s3')
    d.showCard('running-now')
    expect(d.tab.value).toBe('s1')
    d.openTab('s2')
    expect(d.tab.value).toBeNull()
  })

  it('takes back the edits made since Edit was pressed, one at a time, and saves each step', async () => {
    const d = await opened(filledHome)
    d.arrange.value = true
    await flushPromises()
    d.arrangeBoard([[12]])
    d.setSpacing('tight')
    d.undo()
    expect(d.board.value!.spacing).toBeUndefined()
    expect(d.canUndo.value).toBe(true)
    d.undo()
    expect(d.board.value!.cards.map((c) => c.cols)).toEqual([12, 4, 8])
    expect(d.canUndo.value).toBe(false)
    await flushPromises()
    expect(service.save).toHaveBeenCalledTimes(4)
    d.tidy()
    d.arrange.value = false
    await flushPromises()
    expect(d.canUndo.value).toBe(false)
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

describe('a shipped board that is newer than the saved layout', () => {
  const ids = (d: { boards: { value: { id: string }[] } }) => d.boards.value.map((b) => b.id)

  it('is put on it once, and saved with the next edit', async () => {
    const d = await opened(filledHome)
    expect(ids(d)).toEqual([HOME_BOARD_ID, LAB_BOARD])
    expect(service.save).not.toHaveBeenCalled()
    d.removeBoardById(LAB_BOARD)
    await flushPromises()
    const saved = service.save.mock.calls[0]![0]
    expect(saved.introduced).toEqual([LAB_BOARD])
    expect(ids(await opened(saved))).toEqual([HOME_BOARD_ID])
  })

  it('waits while the layout is full', async () => {
    const full = { boards: Array.from({ length: MAX_BOARDS }, (_, i) => ({ id: i ? `b${i}` : HOME_BOARD_ID, name: 'B', cards: [] })) }
    const d = await opened(full)
    expect(ids(d)).not.toContain(LAB_BOARD)
    d.removeBoardById('b1')
    await flushPromises()
    const saved = service.save.mock.calls[0]![0]
    expect(saved.introduced).toEqual([])
    expect(ids(await opened(saved))).toContain(LAB_BOARD)
  })
})
