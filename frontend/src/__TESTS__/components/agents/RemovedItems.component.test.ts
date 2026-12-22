import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import RemovedItems from '../../../components/agents/RemovedItems.vue'
import { useConfirm } from '../../../composables/ui/useConfirm'

const changes = vi.hoisted(() => ({ list: vi.fn(), undo: vi.fn(), forget: vi.fn() }))
vi.mock('../../../services/agents/housekeepingService', () => ({ ChangesService: changes }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))
const gone = { at: '2026-12-22T09:00:00Z', kind: 'panel', name: 'globe', action: 'removed', undoable: true }

enableAutoUnmount(afterEach)
async function pressDelete() {
  changes.list.mockResolvedValue({ changes: [gone] })
  const w = mount(RemovedItems, { props: { kind: 'panel', label: 'panels' }, global: { stubs: { Icon: true } } })
  await flushPromises()
  await w.get('[data-test="removed-delete"]').trigger('click')
  return w
}

describe('RemovedItems: Delete for good', () => {
  beforeEach(() => vi.clearAllMocks())

  it('asks first, deletes the item by its kind and name, and the row goes', async () => {
    const w = await pressDelete()
    expect(useConfirm().options.value.title).toContain('globe')
    expect(changes.forget).not.toHaveBeenCalled()
    changes.list.mockResolvedValue({ changes: [] })
    useConfirm().handleConfirm()
    await flushPromises()
    expect(changes.forget).toHaveBeenCalledExactlyOnceWith('panel', 'globe')
    expect(w.find('[data-test="removed-row"]').exists()).toBe(false)
  })

  it('does nothing on Cancel, and says why when it was refused', async () => {
    await pressDelete()
    useConfirm().handleCancel()
    await flushPromises()
    expect(changes.forget).not.toHaveBeenCalled()
    changes.forget.mockRejectedValue(new Error('it is saved again: remove it first'))
    await pressDelete()
    useConfirm().handleConfirm()
    await flushPromises()
    expect(toast.error.mock.calls[0]![0]).toContain('saved again')
  })
})
