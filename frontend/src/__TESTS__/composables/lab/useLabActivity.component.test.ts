import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import DashboardBoardTabs from '../../../components/dashboard/DashboardBoardTabs.vue'
import { LAB_BOARD } from '../../../constants/lab'
import { LabService } from '../../../services/lab/labService'
import { labMark, noteLabList, resetLabActivity, seeLab } from '../../../composables/lab/useLabActivity'
import type { LabBrief, LabState } from '../../../types/lab'

const at = (id: string, state: LabState): LabBrief => ({ id, title: id, pinned: false, state, updated_at: '2026-12-31T00:00:00Z' })

afterEach(() => {
  resetLabActivity()
  localStorage.clear()
  vi.restoreAllMocks()
})

describe('the mark on the Lab tab', () => {
  it('says nothing of experiments that were finished before anything was waited for', () => {
    noteLabList([at('a', 'ready'), at('b', 'failed')])
    expect(labMark()).toBeNull()
  })

  it('says a build is being waited for, then that it is done, until the Lab is looked at', () => {
    noteLabList([at('a', 'building')])
    expect(labMark()).toBe('building')
    noteLabList([at('a', 'ready')])
    expect(labMark()).toBe('ready')
    noteLabList([at('a', 'ready')])
    expect(labMark()).toBe('ready')
    seeLab()
    expect(labMark()).toBeNull()
  })

  it('tells a failed build from a finished one, and waiting goes before both', () => {
    noteLabList([at('a', 'building'), at('b', 'building'), at('c', 'building')])
    noteLabList([at('a', 'ready'), at('b', 'failed'), at('c', 'building')])
    expect(labMark()).toBe('building')
    seeLab()
    expect(labMark()).toBe('building')
    noteLabList([at('c', 'failed')])
    expect(labMark()).toBe('failed')
  })

  it('forgets a build whose experiment was deleted', () => {
    noteLabList([at('a', 'building')])
    noteLabList([])
    expect(labMark()).toBeNull()
  })
})

describe('the Lab tab', () => {
  const boards = [{ id: 'home', name: 'Home', cards: [] }, { id: LAB_BOARD, name: 'Lab', cards: [] }]
  const tabs = (activeId: string) => mount(DashboardBoardTabs, { props: { boards, activeId, arrange: false, stacksOn: null } })

  it('shows the mark, says it to a screen reader, and drops an ended one once the Lab is opened', async () => {
    vi.spyOn(LabService, 'list').mockResolvedValue({ experiments: [at('a', 'ready')], models: [] })
    noteLabList([at('a', 'building')])
    const wrapper = tabs('home')
    await flushPromises()
    const mark = () => wrapper.find('[data-test="board-tab-lab"]')
    expect(mark().attributes('data-mark')).toBe('ready')
    expect(wrapper.text()).toContain('an experiment is finished')
    await wrapper.setProps({ activeId: LAB_BOARD })
    expect(mark().exists()).toBe(false)
    wrapper.unmount()
  })
})
