import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ModelCard from '../../../components/models/ModelCard.vue'
import type { Model } from '../../../types/model'

const BASE = { name: 'inkling', provider: 'local', filename: 'inkling.gguf', port: 8089, endpoint: '', active: false, ready: false, workload_class: 'local' } as Model

function mountCard(model: Model) {
  return mount(ModelCard, {
    props: { model, providerLabel: 'Local', role: null },
    global: { stubs: { Icon: true } },
  })
}

describe('ModelCard', () => {
  it('says where a model runs in words, beside the tint', () => {
    const here = mountCard(BASE).get('article')
    expect(here.attributes('data-place')).toBe('local')
    expect(here.text()).toContain('This computer · port 8089')
    const cloud = mountCard({ ...BASE, provider: 'nvidia', port: undefined, provider_config: { api_key_name: 'team' } } as Model).get('article')
    expect(cloud.attributes('data-place')).toBe('cloud')
    expect(cloud.text()).toContain('key team')
  })

  it('marks a small window, and says on request what it means and how to lift it', async () => {
    const note = mountCard({ ...BASE, small_window: true }).find('[data-test="small-window"]')
    expect(note.text()).toBe('Small window')
    await note.get('button').trigger('click')
    expect(note.text()).toContain('core tools')
    expect(note.text()).toContain('--ctx-size 16384')
  })

  it('shows the window the model is started with, not the one it was trained for', () => {
    const metadata = { context_length: 262144 } as Model['metadata']
    expect(mountCard({ ...BASE, metadata, serving_context: 16384 }).text()).toMatch(/16(\.4)?k context/i)
    expect(mountCard({ ...BASE, metadata }).text()).toMatch(/262(\.1)?k context/i)
  })

  it('says nothing for a model with room for every tool', () => {
    expect(mountCard(BASE).find('[data-test="small-window"]').exists()).toBe(false)
  })
})
