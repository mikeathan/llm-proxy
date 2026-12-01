import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const stopModel = vi.fn()
const fetchState = vi.fn()
vi.mock('../../../services/admin/adminService', () => ({ AdminApiService: { stopModel: () => stopModel(), fetchState: () => fetchState() } }))

async function mountButton() {
  const { default: Button } = await import('../../../components/models/StopRunningModelButton.vue')
  return mount(Button, { props: { name: 'Inkling 2 Mini' }, global: { stubs: { Icon: true } } })
}

describe('StopRunningModelButton', () => {
  beforeEach(() => {
    confirm.mockReset()
    stopModel.mockReset().mockResolvedValue(undefined)
    fetchState.mockReset().mockResolvedValue({ models: [], config: {}, next_port: 9000 })
  })

  it('asks first, naming the model, then stops it', async () => {
    confirm.mockResolvedValue(true)
    const w = await mountButton()
    await w.get('[data-test="stop-running-model"]').trigger('click')
    await flushPromises()
    expect(confirm).toHaveBeenCalledOnce()
    expect(confirm.mock.calls[0]?.[0].message).toContain('Inkling 2 Mini')
    expect(stopModel).toHaveBeenCalledOnce()
  })

  it('does nothing when the owner cancels', async () => {
    confirm.mockResolvedValue(false)
    const w = await mountButton()
    await w.get('[data-test="stop-running-model"]').trigger('click')
    await flushPromises()
    expect(stopModel).not.toHaveBeenCalled()
  })

  it('names the model for a screen reader', async () => {
    const w = await mountButton()
    expect(w.text()).toContain('Inkling 2 Mini')
  })
})
