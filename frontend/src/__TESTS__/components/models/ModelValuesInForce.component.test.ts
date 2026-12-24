import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { ModelValues } from '../../../types/modelTune'

const api = vi.hoisted(() => ({ values: vi.fn() }))
vi.mock('../../../services/modelTuneService', () => ({ ModelTuneService: api }))
import ModelValuesInForce from '../../../components/models/ModelValuesInForce.vue'

const VALUES: ModelValues = {
  model: 'Qwen 3', args_from_defaults: true,
  settings: [
    { setting: 'temperature', in_force: '0.7', source: 'app', app: '0.7', file: '1', default: '0.80' },
    { setting: 'top_k', in_force: '20', source: 'file', file: '20', default: '40' },
    { setting: 'min_p', in_force: '0.05', source: 'server', default: '0.05' },
  ],
}

async function open() {
  const w = mount(ModelValuesInForce, { props: { model: 'Qwen 3' }, global: { stubs: { Icon: true } } })
  await flushPromises()
  await w.find('button').trigger('click')
  return w
}

describe('ModelValuesInForce', () => {
  beforeEach(() => vi.clearAllMocks())

  it('names each value in force and where it comes from', async () => {
    api.values.mockResolvedValue(VALUES)
    const w = await open()
    expect(api.values).toHaveBeenCalledWith('Qwen 3')
    const rows = w.findAll('tbody tr').map((r) => r.text())
    expect(rows).toHaveLength(2)
    expect(rows[0]).toMatch(/Temperature.*0\.7.*Saved here.*Model file 1/s)
    expect(rows[1]).toMatch(/Top K.*20.*Model file.*llama-server 40/s)
    expect(w.text()).toContain('Min P 0.05')
  })
  it('says what is missing when the file or llama-server cannot be read', async () => {
    api.values.mockResolvedValue({ ...VALUES, file_error: "The model's file could not be read.", engine_error: 'no llama-server is set' })
    const w = await open()
    expect(w.find('[data-test="file-error"]').text()).toContain('could not be read')
    expect(w.find('[data-test="engine-error"]').text()).toContain('no llama-server is set')
  })
  it('shows why when nothing could be read', async () => {
    api.values.mockRejectedValue(new Error('unknown model'))
    expect((await open()).find('[role="alert"]').text()).toContain('unknown model')
  })
})
