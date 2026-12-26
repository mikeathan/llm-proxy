import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { defineComponent, h, ref, type PropType } from 'vue'
import { fieldByLabel } from '../../helpers/fieldByLabel'
import type { APIKeyItem, ProviderType } from '../../../types/admin'
import type { EngineInfo } from '../../../types/llama'
import type { AvailableModel, Model, ModelEditorOpen } from '../../../types/model'

const models = {
  state: ref({ config: {} }),
  addModel: vi.fn(),
  updateModel: vi.fn(),
  removeModel: vi.fn(),
  removeAllModels: vi.fn(),
  fetchProviderModels: vi.fn(),
}
vi.mock('../../../composables/models/useModels', () => ({ useModels: () => models }))
const engine = { engine: ref<EngineInfo | null>(null), refresh: vi.fn() }
vi.mock('../../../composables/models/useEngineInfo', () => ({ useEngineInfo: () => engine }))
vi.mock('../../../services/modelTuneService', () => ({ ModelTuneService: { values: vi.fn(async () => ({ model: '', settings: [], args_from_defaults: false })), tune: vi.fn(async () => ({ tune: null, measurements: [], args: [], min_limit_minutes: 5, max_limit_minutes: 240 })) } }))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))

import { DEFAULT_CONFIG } from '../../../composables/models/useConfig'
import ModelEditorForm from '../../../components/models/ModelEditorForm.vue'
import ModelTune from '../../../components/models/ModelTune.vue'
import { filesNotAdded } from '../../../domain/models'

const KEYS: APIKeyItem[] = [{ id: 'k1', name: 'Personal', key: 'sk-...1111' }]
const CLOUD: Model[] = [
  { name: 'gpt', provider: 'openai', model_id: 'gpt-5', endpoint: '', active: false, ready: false, provider_config: { api_key_name: 'Personal' } } as Model,
]
const LOCAL: Model[] = [{ name: 'qwen', provider: 'local', filename: 'qwen.gguf', port: 8081, endpoint: '', active: false, ready: false } as Model]
const DISCOVERED: AvailableModel[] = [
  { name: 'llama', filename: 'llama.gguf', size_bytes: 4_000_000_000, metadata: { name: 'Llama 3', architecture: 'llama', quantization: 'Q4_K_M' } } as AvailableModel,
  { name: 'qwen', filename: 'qwen.gguf', size_bytes: 3_000_000_000 } as AvailableModel,
]

// The page opens the editor on a model (Edit), on a new model of a provider (Add model) or on a file found on disk; this host does the
// same with plain buttons, and drops the form when it closes (after a save, a removal or Cancel).
const Host = defineComponent({
  props: {
    provider: { type: String as PropType<ProviderType>, required: true },
    apiKeys: { type: Array as PropType<APIKeyItem[]>, required: true },
    models: { type: Array as PropType<Model[]>, required: true },
    availableModels: { type: Array as PropType<AvailableModel[]>, default: () => [] },
  },
  emits: ['refresh'],
  setup(props, { emit }) {
    const open = ref<ModelEditorOpen | null>(null)
    return () =>
      h('div', [
        h('button', { type: 'button', onClick: () => (open.value = { kind: 'add', provider: props.provider }) }, 'New model'),
        ...props.models.map((m) => h('button', { type: 'button', onClick: () => (open.value = { kind: 'edit', model: m }) }, `Edit ${m.name}`)),
        ...filesNotAdded(props.availableModels, props.models).map((f) => h('button', { type: 'button', onClick: () => (open.value = { kind: 'file', file: f }) }, `Add ${f.metadata?.name || f.name}`)),
        open.value
          ? h(ModelEditorForm, {
              key: JSON.stringify(open.value),
              provider: props.provider,
              apiKeys: props.apiKeys,
              models: props.models,
              availableModels: props.availableModels,
              open: open.value,
              onRefresh: () => emit('refresh'),
              onClose: () => (open.value = null),
            })
          : null,
      ])
  },
})

function mountCard(props: Record<string, unknown>) {
  const onRefresh = vi.fn()
  const w = mount(Host, { props: props as never, attrs: { onRefresh }, global: { stubs: { Icon: true, RouterLink: RouterLinkStub } } })
  const button = (name: RegExp) =>
    w.findAll('button').find((b) => name.test(b.text()) || name.test(b.attributes('aria-label') ?? '') || name.test(b.attributes('title') ?? ''))
  return { w, onRefresh, button }
}

// Characterised before the Settings redesign (plan D22), moved to the redesigned card, then to the Models page's side-panel editor
// (ADR-0090): the add / edit form and the removal flow.
describe('ModelEditorForm', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    models.state.value = { config: {} }
    confirm.mockResolvedValue(true)
    models.fetchProviderModels.mockResolvedValue([])
  })

  it('adds a cloud model once a key and a model ID are chosen', async () => {
    const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: CLOUD })
    await button(/^new model$/i)!.trigger('click')
    const submit = () => w.findAll('button').find((b) => /^add model$/i.test(b.text()))!
    expect(submit().attributes('disabled')).toBeDefined()
    await fieldByLabel(w, /api key/i).setValue('Personal')
    await fieldByLabel(w, /model id/i).setValue('gpt-5-mini')
    expect(submit().attributes('disabled')).toBeUndefined()
  })

  it('edits a model in place', async () => {
    const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: CLOUD })
    await button(/^edit gpt$/i)!.trigger('click')
    await fieldByLabel(w, /model id/i).setValue('gpt-5-mini')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ name: 'gpt', model_id: 'gpt-5-mini' }))
    expect(w.find('form').exists()).toBe(false)
  })

  it('takes what a tune found into the draft, and saves it only when the owner does', async () => {
    const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [{ ...LOCAL[0], default_args: true, args: ['--jinja'] }] })
    await button(/^edit qwen$/i)!.trigger('click')
    w.getComponent(ModelTune).vm.$emit('use', { args: ['--ubatch-size', '1024'], defaults: false })
    await flushPromises()
    expect(models.updateModel).not.toHaveBeenCalled()
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ args: ['--ubatch-size', '1024'], default_args: false }))
  })

  // The server finds a model by its name, so a changed name was always refused as unknown.
  it('shows the name but does not let it be changed', async () => {
    const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: CLOUD })
    await button(/^edit gpt$/i)!.trigger('click')
    expect((fieldByLabel(w, /^name$/i).element as HTMLInputElement).value).toBe('gpt')
    expect(fieldByLabel(w, /^name$/i).attributes('readonly')).toBeDefined()
  })

  it('stays open with what was typed when the server refuses a save, and says why', async () => {
    models.updateModel.mockRejectedValueOnce(new Error('the file is gone'))
    const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: CLOUD })
    await button(/^edit gpt$/i)!.trigger('click')
    await fieldByLabel(w, /model id/i).setValue('gpt-6')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.get('[data-test="save-error"]').text()).toContain('the file is gone')
    expect((fieldByLabel(w, /model id/i).element as HTMLInputElement).value).toBe('gpt-6')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.find('form').exists()).toBe(false)
  })

  it('says why the list of models could not be read, and still takes a typed ID', async () => {
    models.fetchProviderModels.mockRejectedValueOnce(new Error('401 bad key'))
    const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
    await button(/^new model$/i)!.trigger('click')
    await flushPromises()
    expect(w.get('[data-test="list-error"]').text()).toContain('401 bad key')
    await fieldByLabel(w, /model id/i).setValue('gpt-5')
    expect(w.findAll('button').find((b) => /^add model$/i.test(b.text()))!.attributes('disabled')).toBeUndefined()
  })

  describe('the arguments of a local model', () => {
    const DEFAULTS = ['--ctx-size', '4096']
    const edit = async (extra: Partial<Model>) => {
      models.state.value = { config: { providers: { local: { type: 'local', default_args: DEFAULTS } } } }
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [{ ...LOCAL[0], ...extra } as Model] })
      await button(/^edit qwen$/i)!.trigger('click')
      return w
    }
    const saved = async (w: Awaited<ReturnType<typeof edit>>) => {
      await w.get('form').trigger('submit')
      await flushPromises()
      return models.updateModel.mock.lastCall![0].args
    }
    const useDefaults = (w: Awaited<ReturnType<typeof edit>>, on: boolean) => w.get(on ? '[data-test="use-default-args"]' : '[data-test="own-args"]').trigger('click')

    it('shows the engine\'s, and does not save them as the model\'s own', async () => {
      const w = await edit({ args: DEFAULTS, default_args: true })
      expect(w.get('[data-test="engine-args"]').text()).toBe('--ctx-size 4096')
      expect(await saved(w)).toEqual([])
    })
    it('starts the model\'s own from what it runs with now', async () => {
      const w = await edit({ args: DEFAULTS, default_args: true })
      await useDefaults(w, false)
      await fieldByLabel(w, /context size/i).setValue('8192')
      expect(await saved(w)).toEqual(['--ctx-size', '8192'])
    })
    // The owner added a downloaded model, no defaults were set, and nothing on the page said how to give it arguments.
    it('offers to add arguments to a model that has none, when the engine has none either', async () => {
      models.state.value = { config: {} }
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [{ ...LOCAL[0], args: [], default_args: true } as Model] })
      await button(/^edit qwen$/i)!.trigger('click')
      expect(w.get('[data-test="engine-args"]').text()).toBe('None set')
      await button(/^add arguments$/i)!.trigger('click')
      await fieldByLabel(w, /context size/i).setValue('16384')
      expect(await saved(w)).toEqual(['--ctx-size', '16384'])
    })
    it('goes back to the engine\'s', async () => {
      const w = await edit({ args: ['--jinja'] })
      await useDefaults(w, true)
      expect(await saved(w)).toEqual([])
    })
    it('saves an argument with spaces and quotes as it was', async () => {
      const args = ['--chat-template-kwargs', '{"a": "b c"}']
      expect(await saved(await edit({ args }))).toEqual(args)
    })
  })

  it('removes a model after confirmation', async () => {
    const { button, onRefresh } = mountCard({ provider: 'openai', apiKeys: KEYS, models: CLOUD })
    await button(/^edit gpt$/i)!.trigger('click')
    await button(/^remove$/i)!.trigger('click')
    await flushPromises()
    expect(models.removeModel).toHaveBeenCalledWith('gpt')
    expect(onRefresh).toHaveBeenCalled()
  })

  it('fills the file name from a GGUF file found on disk', async () => {
    const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: LOCAL, availableModels: DISCOVERED })
    await button(/^add llama 3$/i)!.trigger('click')
    expect((fieldByLabel(w, /filename/i).element as HTMLInputElement).value).toBe('llama.gguf')
  })

  // A file in a subfolder is found by its full path; sending only its name made the server look in the model folder itself.
  describe('adding a file found on disk', () => {
    const IN_SUBFOLDER: AvailableModel[] = [
      { name: 'qwen3', filename: 'qwen3.gguf', resolved_path: '/models/qwen/qwen3.gguf', size_bytes: 1, metadata: { name: 'Qwen 3' } } as AvailableModel,
    ]

    it('sends the full path, so a file in a subfolder is found', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [], availableModels: IN_SUBFOLDER })
      await button(/^add qwen 3$/i)!.trigger('click')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.addModel).toHaveBeenCalledWith(expect.objectContaining({ filename: 'qwen3.gguf', path: '/models/qwen/qwen3.gguf' }))
    })

    it('opens on a file whose name a model in another folder has too', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], availableModels: IN_SUBFOLDER, models: [{ ...LOCAL[0], name: 'other', filename: 'qwen3.gguf', resolved_path: '/elsewhere/qwen3.gguf' }] })
      await button(/^Add Qwen 3$/)!.trigger('click')
      expect((fieldByLabel(w, /filename/i).element as HTMLInputElement).value).toBe('qwen3.gguf')
    })

    it('does not send the path once the file name was changed by hand', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [], availableModels: IN_SUBFOLDER })
      await button(/^add qwen 3$/i)!.trigger('click')
      await fieldByLabel(w, /filename/i).setValue('other.gguf')
      await w.get('form').trigger('submit')
      await flushPromises()
      const sent = models.addModel.mock.lastCall![0]
      expect(sent.filename).toBe('other.gguf')
      expect(sent.path).toBeUndefined()
    })

    it('does not carry a path from one add to the next', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [], availableModels: IN_SUBFOLDER })
      await button(/^add qwen 3$/i)!.trigger('click')
      await button(/^cancel$/i)!.trigger('click')
      await button(/^new model$/i)!.trigger('click')
      expect((fieldByLabel(w, /filename|gguf/i).element as HTMLInputElement).value).toBe('')
      await fieldByLabel(w, /filename|gguf/i).setValue('qwen3.gguf')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.addModel.mock.lastCall![0].path).toBeUndefined()
    })
  })

  // The full path of the file is shown, read-only, so a model kept in a subfolder of the model directory can be checked at a glance.
  describe('the full path of a local model', () => {
    const IN_SUBFOLDER: AvailableModel[] = [
      { name: 'sage', filename: 'Sage.gguf', resolved_path: '/models/sage-A1.5/Sage.gguf', size_bytes: 1, metadata: { name: 'Sage A1.5' } } as AvailableModel,
    ]
    const fullPath = (w: ReturnType<typeof mountCard>['w']) => fieldByLabel(w, /full path/i).element as HTMLInputElement

    it('shows the path of the file picked from the disk, read-only', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [], availableModels: IN_SUBFOLDER })
      await button(/^add sage a1\.5$/i)!.trigger('click')
      expect(fullPath(w).value).toBe('/models/sage-A1.5/Sage.gguf')
      expect(fullPath(w).readOnly).toBe(true)
    })

    it('shows no path once the file name was changed by hand, and none for a name typed from the start', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [], availableModels: IN_SUBFOLDER })
      await button(/^add sage a1\.5$/i)!.trigger('click')
      await fieldByLabel(w, /model filename/i).setValue('other.gguf')
      expect(fullPath(w).value).toBe('')
      await button(/^cancel$/i)!.trigger('click')
      await button(/^new model$/i)!.trigger('click')
      expect(fullPath(w).value).toBe('')
      expect(fullPath(w).readOnly).toBe(true)
    })

    it('shows where a configured model\'s file is when it is edited, read-only', async () => {
      const sage = { name: 'sage', provider: 'local', filename: 'Sage.gguf', port: 8081, endpoint: '', active: false, ready: false, resolved_path: '/models/sage-A1.5/Sage.gguf' } as Model
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [sage], availableModels: [] })
      await button(/^edit sage$/i)!.trigger('click')
      expect(fullPath(w).value).toBe('/models/sage-A1.5/Sage.gguf')
      expect(fullPath(w).readOnly).toBe(true)
    })

    it('does not send the shown path back when a model is saved after an edit', async () => {
      const sage = { name: 'sage', provider: 'local', filename: 'Sage.gguf', port: 8081, endpoint: '', active: false, ready: false, resolved_path: '/models/sage-A1.5/Sage.gguf' } as Model
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [sage], availableModels: [] })
      await button(/^edit sage$/i)!.trigger('click')
      await fieldByLabel(w, /^name$/i).setValue('sage2')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.updateModel.mock.lastCall![0].path).toBeUndefined()
    })
  })

  describe('adding a cloud model: API key default and model loading', () => {
    const TWO_KEYS: APIKeyItem[] = [
      { id: 'k1', name: 'Personal', key: 'sk-...1111' },
      { id: 'k2', name: 'Work', key: 'sk-...2222' },
    ]
    const reload = (w: ReturnType<typeof mountCard>['w']) =>
      w.findAll('button').find((b) => /reload the model list/i.test(b.attributes('aria-label') ?? ''))
    const scan = (w: ReturnType<typeof mountCard>['w']) =>
      w.findAll('button').find((b) => /scan endpoint/i.test(b.text()))

    it('preselects the first key and fetches once with it', async () => {
      const { w, button } = mountCard({ provider: 'openai', apiKeys: TWO_KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      expect((fieldByLabel(w, /api key/i).element as HTMLSelectElement).value).toBe('Personal')
      expect(models.fetchProviderModels).toHaveBeenCalledTimes(1)
      expect(models.fetchProviderModels).toHaveBeenCalledWith('openai', 'Personal')
    })

    it('leads to adding a key when there is none, and fetches nothing', async () => {
      const { w, button } = mountCard({ provider: 'openai', apiKeys: [], models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      expect(w.get('[data-test="needs-key"]').getComponent(RouterLinkStub).props('to')).toMatchObject({ params: { provider: 'openai' } })
      expect(models.fetchProviderModels).not.toHaveBeenCalled()
      expect(w.findAll('button').find((b) => /^add model$/i.test(b.text()))!.attributes('disabled')).toBeDefined()
    })

    it('fetches again with the newly chosen key', async () => {
      const { w, button } = mountCard({ provider: 'openai', apiKeys: TWO_KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      await fieldByLabel(w, /api key/i).setValue('Work')
      await flushPromises()
      expect(models.fetchProviderModels).toHaveBeenCalledTimes(2)
      expect(models.fetchProviderModels).toHaveBeenLastCalledWith('openai', 'Work')
    })

    it('does not fetch while the key is cleared, and disables Reload and Scan', async () => {
      models.fetchProviderModels.mockResolvedValue([{ id: 'gpt-5' }])
      const { w, button } = mountCard({ provider: 'openai', apiKeys: TWO_KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      expect(reload(w)!.attributes('disabled')).toBeUndefined()
      models.fetchProviderModels.mockClear()
      await fieldByLabel(w, /api key/i).setValue('')
      await flushPromises()
      expect(models.fetchProviderModels).not.toHaveBeenCalled()
      expect(reload(w)).toBeUndefined()
      expect(scan(w)!.attributes('disabled')).toBeDefined()
    })

    it('falls back to the first remaining key when the selected key is removed', async () => {
      const { w, button } = mountCard({ provider: 'openai', apiKeys: TWO_KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await fieldByLabel(w, /api key/i).setValue('Work')
      await flushPromises()
      models.fetchProviderModels.mockClear()
      await w.setProps({ apiKeys: TWO_KEYS.slice(0, 1) })
      await flushPromises()
      expect((fieldByLabel(w, /api key/i).element as HTMLSelectElement).value).toBe('Personal')
      expect(models.fetchProviderModels).toHaveBeenCalledWith('openai', 'Personal')
    })

    it('asks for a key when the last one is removed', async () => {
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      models.fetchProviderModels.mockClear()
      await w.setProps({ apiKeys: [] })
      await flushPromises()
      expect(w.find('[data-test="needs-key"]').exists()).toBe(true)
      expect(models.fetchProviderModels).not.toHaveBeenCalled()
    })

    it('shows the catalogue\'s own name beside the id, and finds a model by it', async () => {
      models.fetchProviderModels.mockResolvedValue([{ id: 'hy4' }, { id: 'hy4-flash', display_name: 'Hy4.1 flash' }])
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
      await button(/New model/)!.trigger('click')
      await flushPromises()
      const listed = () => w.findAll('select[size] option').map((o) => [o.attributes('value'), o.text()])
      expect(listed()).toEqual([['hy4', 'hy4'], ['hy4-flash', 'Hy4.1 flash · hy4-flash']])
      await w.find('input[type="search"]').setValue('4.1')
      expect(listed()).toEqual([['hy4-flash', 'Hy4.1 flash · hy4-flash']])
    })

    it('shows the model list as a multi-row listbox', async () => {
      models.fetchProviderModels.mockResolvedValue([{ id: 'gpt-5' }, { id: 'gpt-5-mini' }])
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      expect(fieldByLabel(w, /model id/i).attributes('size')).toBe('8')
    })
  })

  describe('temperature normalisation', () => {
    it('saves a cleared temperature as 0 when editing', async () => {
      const { w, button } = mountCard({
        provider: 'openai',
        apiKeys: KEYS,
        models: [{ ...CLOUD[0], temperature: 0.1, workload_class: 'cloud' } as Model],
      })
      await button(/^edit gpt$/i)!.trigger('click')
      expect(fieldByLabel(w, /temperature/i).attributes('placeholder')).toBe('Provider default')
      await fieldByLabel(w, /temperature/i).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ name: 'gpt', temperature: 0 }))
    })

    it('saves a cleared temperature as 0 when adding', async () => {
      models.fetchProviderModels.mockResolvedValue([{ id: 'gpt-5-mini' }])
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      await fieldByLabel(w, /model id/i).setValue('gpt-5-mini')
      await fieldByLabel(w, /temperature/i).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.addModel).toHaveBeenCalledWith(expect.objectContaining({ model_id: 'gpt-5-mini', temperature: 0 }))
    })

    it('keeps an explicit temperature', async () => {
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: CLOUD })
      await button(/^edit gpt$/i)!.trigger('click')
      await fieldByLabel(w, /temperature/i).setValue('0.4')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ temperature: 0.4 }))
    })

    it('shows a blank temperature with the "Server default" placeholder for an unset local model', async () => {
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [{ ...LOCAL[0], temperature: 0, workload_class: 'local' } as Model] })
      await button(/^edit qwen$/i)!.trigger('click')
      const field = fieldByLabel(w, /temperature/i)
      expect(field.attributes('placeholder')).toBe('Server default')
      expect((field.element as HTMLInputElement).value).not.toBe('0.1')
    })

    it('sends temperature 0 from provider_defaults when a cloud add form is left untouched', async () => {
      // Use a non-zero global fallback so the test proves the provider tier wins.
      models.state.value = {
        config: {
          agent_defaults: { ...DEFAULT_CONFIG.agent_defaults, temperature: 0.1 },
          provider_defaults: { openai: { ...DEFAULT_CONFIG.agent_defaults, temperature: 0 } },
        },
      } as never
      models.fetchProviderModels.mockResolvedValue([{ id: 'gpt-5-mini' }])
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      await fieldByLabel(w, /model id/i).setValue('gpt-5-mini')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.addModel).toHaveBeenCalledWith(expect.objectContaining({ model_id: 'gpt-5-mini', temperature: 0 }))
    })
  })

  describe('blank numeric tuning fields', () => {
    const FIELDS: [RegExp, string][] = [
      [/^max steps/i, 'max_steps'],
      [/context budget/i, 'context_budget'],
      [/^max tokens/i, 'max_tokens'],
      [/reasoning budget/i, 'reasoning_budget'],
      [/^temperature/i, 'temperature'],
      [/^timeout \(min\)/i, 'timeout_minutes'],
      [/per-tool timeout/i, 'tool_timeout_seconds'],
      [/filesystem timeout/i, 'filesystem_tool_timeout_seconds'],
      [/max plan duration/i, 'max_plan_duration_minutes'],
      [/max plan steps/i, 'max_plan_steps'],
      [/guardrail timeout \(sec\)/i, 'guardrail_timeout_seconds'],
      [/guardrail approval timeout/i, 'guardrail_approval_timeout_seconds'],
    ]
    // Distinctive provider-tier values so a pass proves the tier wins, not a fallback.
    const tier = Object.fromEntries(FIELDS.map(([, key], i) => [key, key === 'temperature' ? 0 : 100 + i]))
    const expectedCloud = { ...tier }
    const setProviderTier = () => {
      models.state.value = {
        config: { provider_defaults: { openai: { ...DEFAULT_CONFIG.agent_defaults, ...tier } } },
      } as never
    }

    it('saves a cleared cloud field as the provider tier value (temperature stays 0) when editing', async () => {
      setProviderTier()
      const filled = Object.fromEntries(FIELDS.map(([, key]) => [key, 7]))
      const { w, button } = mountCard({
        provider: 'openai',
        apiKeys: KEYS,
        models: [{ ...CLOUD[0], ...filled, workload_class: 'cloud' } as Model],
      })
      await button(/^edit gpt$/i)!.trigger('click')
      for (const [label] of FIELDS) await fieldByLabel(w, label).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ name: 'gpt', ...expectedCloud }))
    })

    it('saves cleared max_tokens and context_budget as the provider tier, not 0', async () => {
      models.state.value = {
        config: { provider_defaults: { openai: { ...DEFAULT_CONFIG.agent_defaults, max_tokens: 8192, context_budget: 50000 } } },
      } as never
      const { w, button } = mountCard({
        provider: 'openai',
        apiKeys: KEYS,
        models: [{ ...CLOUD[0], max_tokens: 1000, context_budget: 2000, workload_class: 'cloud' } as Model],
      })
      await button(/^edit gpt$/i)!.trigger('click')
      await fieldByLabel(w, /^max tokens/i).setValue('')
      await fieldByLabel(w, /context budget/i).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ max_tokens: 8192, context_budget: 50000 }))
    })

    it('saves 0 for a cleared cloud field when the tier value is not positive', async () => {
      models.state.value = {
        config: { provider_defaults: { openai: { ...DEFAULT_CONFIG.agent_defaults, max_tokens: 0 } } },
      } as never
      const { w, button } = mountCard({
        provider: 'openai',
        apiKeys: KEYS,
        models: [{ ...CLOUD[0], max_tokens: 1000, workload_class: 'cloud' } as Model],
      })
      await button(/^edit gpt$/i)!.trigger('click')
      await fieldByLabel(w, /^max tokens/i).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ max_tokens: 0 }))
    })

    it('saves every cleared numeric field as 0 for a local model when editing', async () => {
      setProviderTier()
      const local = FIELDS.filter(([, key]) => key !== 'context_budget' && key !== 'max_tokens' && key !== 'reasoning_budget')
      const filled = Object.fromEntries(local.map(([, key]) => [key, 7]))
      const { w, button } = mountCard({
        provider: 'local',
        apiKeys: [],
        models: [{ ...LOCAL[0], ...filled, workload_class: 'local' } as Model],
      })
      await button(/^edit qwen$/i)!.trigger('click')
      for (const [label] of local) await fieldByLabel(w, label).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      const zeros = Object.fromEntries(local.map(([, key]) => [key, 0]))
      expect(models.updateModel).toHaveBeenCalledWith(expect.objectContaining({ name: 'qwen', ...zeros }))
    })

    it('saves every cleared numeric field as 0 when adding a local model', async () => {
      const local = FIELDS.filter(([, key]) => key !== 'context_budget' && key !== 'max_tokens' && key !== 'reasoning_budget')
      const { w, button } = mountCard({ provider: 'local', apiKeys: [], models: [], availableModels: DISCOVERED })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      await fieldByLabel(w, /filename|gguf/i).setValue('llama.gguf')
      for (const [label] of local) await fieldByLabel(w, label).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      const zeros = Object.fromEntries(local.map(([, key]) => [key, 0]))
      expect(models.addModel).toHaveBeenCalledWith(expect.objectContaining({ filename: 'llama.gguf', ...zeros }))
    })

    it('saves a cleared cloud field as the provider tier value when adding', async () => {
      setProviderTier()
      models.fetchProviderModels.mockResolvedValue([{ id: 'gpt-5-mini' }])
      const { w, button } = mountCard({ provider: 'openai', apiKeys: KEYS, models: [] })
      await button(/^new model$/i)!.trigger('click')
      await flushPromises()
      await fieldByLabel(w, /model id/i).setValue('gpt-5-mini')
      for (const [label] of FIELDS) await fieldByLabel(w, label).setValue('')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(models.addModel).toHaveBeenCalledWith(expect.objectContaining({ model_id: 'gpt-5-mini', ...expectedCloud }))
    })
  })
})
