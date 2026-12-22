import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, enableAutoUnmount } from '@vue/test-utils'
import WidgetDraftList from '../../../components/agents/WidgetDraftList.vue'
import { useConfirm } from '../../../composables/ui/useConfirm'

const widgets = vi.hoisted(() => ({ drafts: vi.fn(), discardDraft: vi.fn() }))
vi.mock('../../../services/agents/widgetsService', () => ({ WidgetsService: widgets }))
const draft = (over: Record<string, unknown> = {}) => ({ build: 'b1', title: 'Globe', request: 'a globe', at: '2026-12-22T09:00:00Z', state: 'ready', ...over })
const Card = { name: 'WidgetDraftCard', props: ['card'], emits: ['dismiss', 'added', 'changed', 'back'], template: '<i data-test="card">{{ card.build }} {{ card.before }}</i>' }

enableAutoUnmount(afterEach)
async function mountList(...drafts: unknown[]) {
  widgets.drafts.mockResolvedValue({ drafts, max: 12 })
  const w = mount(WidgetDraftList, { global: { stubs: { Icon: true, WidgetDraftCard: Card } } })
  await flushPromises()
  return w
}

describe('WidgetDraftList', () => {
  beforeEach(() => vi.clearAllMocks())
  afterEach(() => vi.useRealTimers())

  it('shows nothing when no widget waits, and no error when the list cannot be read', async () => {
    expect((await mountList()).find('[data-test="widget-drafts"]').exists()).toBe(false)
    widgets.drafts.mockRejectedValue(new Error('down'))
    const w = mount(WidgetDraftList)
    await flushPromises()
    expect(w.find('[data-test="widget-drafts"]').exists()).toBe(false)
  })

  it('lists each draft closed, and draws its card (which runs it) only when it is opened', async () => {
    const w = await mountList(draft(), draft({ build: 'b2', title: 'Clock', state: 'building' }))
    expect(w.findAll('[data-test="widget-draft-row"]')).toHaveLength(2)
    expect(w.find('[data-test="card"]').exists()).toBe(false)
    await w.get('[data-test="widget-draft-row-open"]').trigger('click')
    expect(w.findAll('[data-test="card"]').map((c) => c.text())).toEqual(['b1'])
  })

  it('goes on with a changed build, stays open, and goes back to the one before', async () => {
    const w = await mountList(draft())
    await w.get('[data-test="widget-draft-row-open"]').trigger('click')
    widgets.drafts.mockResolvedValue({ drafts: [draft({ build: 'b9', before: 'b1', change: 'blue' })], max: 12 })
    w.getComponent(Card).vm.$emit('changed', 'b9', 'blue')
    await flushPromises()
    expect(w.get('[data-test="card"]').text()).toBe('b9 b1')
    w.getComponent(Card).vm.$emit('back')
    await flushPromises()
    expect(w.get('[data-test="card"]').text()).toBe('b1')
  })

  it('discards after the question only, and reads the list again', async () => {
    const w = await mountList(draft())
    await w.get('[data-test="widget-draft-row-discard"]').trigger('click')
    useConfirm().handleCancel()
    await flushPromises()
    expect(widgets.discardDraft).not.toHaveBeenCalled()
    await w.get('[data-test="widget-draft-row-discard"]').trigger('click')
    widgets.drafts.mockResolvedValue({ drafts: [], max: 12 })
    useConfirm().handleConfirm()
    await flushPromises()
    expect(widgets.discardDraft).toHaveBeenCalledExactlyOnceWith('b1')
    expect(w.find('[data-test="widget-drafts"]').exists()).toBe(false)
  })

  it('reads the list again while one is being built, and stops when the page is left', async () => {
    vi.useFakeTimers()
    const w = await mountList(draft({ state: 'building' }))
    expect(widgets.drafts).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(widgets.drafts).toHaveBeenCalledTimes(2)
    w.unmount()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(widgets.drafts).toHaveBeenCalledTimes(2)
  })
})
