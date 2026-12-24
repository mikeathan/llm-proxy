import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../../../../router'
import FindModels from '../../../../components/models/find/FindModels.vue'
import ModelDownloadList from '../../../../components/models/find/ModelDownloadList.vue'
import { ModelHubService } from '../../../../services/modelHubService'
import type { HubModelDetails, ModelDownload, ModelHubOverview } from '../../../../types/modelHub'

vi.mock('../../../../services/modelHubService', () => ({
  ModelHubService: { overview: vi.fn(), search: vi.fn(), model: vi.fn(), downloads: vi.fn(), start: vi.fn(), pause: vi.fn(), resume: vi.fn(), remove: vi.fn(), file: vi.fn(), account: vi.fn(), connect: vi.fn(), disconnect: vi.fn(), pauseAll: vi.fn(), resumeAll: vi.fn(), clearFinished: vi.fn(), deleteFile: vi.fn(), speed: vi.fn(async () => null), setSpeed: vi.fn() },
}))
const confirm = vi.fn()
vi.mock('../../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))

const api = vi.mocked(ModelHubService)
const QWEN = { id: 'unsloth/Qwen3-8B-GGUF', downloads: 1200, likes: 3, updated_at: '2026-12-01T00:00:00Z', url: 'https://huggingface.co/unsloth/Qwen3-8B-GGUF', parameters: 8.2e9 }
const DETAILS: HubModelDetails = {
  ...QWEN, revision: 'abc', access: 'open',
  choices: [
    { id: 'Qwen3-8B-Q4_K_M.gguf', label: 'Q4_K_M', files: [{ path: 'Qwen3-8B-Q4_K_M.gguf', size_bytes: 5e9 }], size_bytes: 5e9, quality: 'good', fit: 'gpu', recommended: true },
    { id: 'Qwen3-8B-BF16.gguf', label: 'BF16', files: [{ path: 'Qwen3-8B-BF16.gguf', size_bytes: 16e9 }], size_bytes: 16e9, quality: 'full', fit: 'too_big' },
    { id: 'mmproj.gguf', label: 'mmproj', files: [{ path: 'mmproj.gguf', size_bytes: 1e9 }], size_bytes: 1e9, helper: true },
  ],
}
const READY: ModelHubOverview = { folder: { path: '/models', state: 'ready', free_bytes: 1e12 }, memory: { gpu_bytes: 16e9, shared_bytes: 60e9 }, account: 'svc' }
const running = (x: Partial<ModelDownload> = {}): ModelDownload => ({ id: 'd1', repo: QWEN.id, label: 'Q4_K_M', state: 'running', path: `/models/${QWEN.id}/Qwen3-8B-Q4_K_M.gguf`, size_bytes: 100, held_bytes: 40, added_at: '', ...x })

async function open(path = '/models/find') {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const w = mount(FindModels, { props: { models: [] }, global: { plugins: [router], stubs: { Icon: true, teleport: true } } })
  await flushPromises()
  return { w, router }
}

describe('Find models', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.overview.mockResolvedValue(READY)
    api.search.mockResolvedValue({ models: [QWEN], more: false })
    api.model.mockResolvedValue(DETAILS)
    api.downloads.mockResolvedValue([])
    api.start.mockResolvedValue(running())
    api.account.mockResolvedValue({ connected: false })
  })
  afterEach(() => vi.useRealTimers())

  it('lists popular models at once, and searches after a pause in typing', async () => {
    vi.useFakeTimers()
    const { w, router } = await open()
    expect(api.search).toHaveBeenCalledExactlyOnceWith({ q: '', sort: 'downloads', limit: 24, open: false, kind: '', size: '' })
    await w.get('input').setValue('qwen')
    await w.get('input').setValue('qwen 8b')
    await vi.advanceTimersByTimeAsync(400)
    expect(api.search).toHaveBeenCalledTimes(2)
    expect(api.search).toHaveBeenLastCalledWith({ q: 'qwen 8b', sort: 'downloads', limit: 24, open: false, kind: '', size: '' })
    expect(router.currentRoute.value.query.q).toBe('qwen 8b')
    w.unmount()
  })
  it('looks further when a page held nothing that fits but the hub has more', async () => {
    api.search.mockResolvedValue({ models: [], more: true })
    const { w } = await open('/models/find?size=small')
    await w.findAll('button').find((b) => b.text() === 'Look further')!.trigger('click')
    await flushPromises()
    expect(api.search).toHaveBeenLastCalledWith(expect.objectContaining({ size: 'small', limit: 48 }))
    w.unmount()
  })

  it('narrows by what a model does and by what fits here, keeps it in the address, and clears it', async () => {
    api.overview.mockResolvedValue({ ...READY, limits: { gpu_parameters: 24.5e9, shared_parameters: 92e9 } })
    api.search.mockResolvedValue({ models: [], more: false })
    const { w, router } = await open('/models/find?q=qwen&kind=vision')
    expect(api.search).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'qwen', kind: 'vision', size: '' }))
    const size = w.get('select[aria-label="Size"]')
    expect(size.text()).toContain('Fits the GPU · up to 24B')
    await size.setValue('gpu')
    await flushPromises()
    expect(api.search).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'vision', size: 'gpu' }))
    expect(router.currentRoute.value.query).toEqual({ q: 'qwen', kind: 'vision', size: 'gpu' })
    await w.findAll('button').find((b) => b.text() === 'Clear filters')!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'qwen' })
    w.unmount()
  })
  it('says when the downloads cannot be read, and reads them again on request', async () => {
    api.downloads.mockRejectedValueOnce(new Error('no answer'))
    const { w } = await open()
    const notice = w.get('[data-test="downloads-error"]')
    expect(notice.text()).toContain('No answer.')
    await notice.get('button').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="downloads-error"]').exists()).toBe(false)
    w.unmount()
  })
  it('a model with terms leads to copies of it that need no account', async () => {
    api.model.mockResolvedValue({ ...DETAILS, id: 'google/gemma-3-1b-it-qat-q4_0-gguf', access: 'sign_in' })
    const { w, router } = await open('/models/find?model=google/gemma-3-1b-it-qat-q4_0-gguf')
    await w.findAll('button').find((b) => b.text().includes('Find copies'))!.trigger('click')
    await flushPromises()
    expect(api.search).toHaveBeenLastCalledWith({ q: 'gemma-3-1b-it', sort: 'downloads', limit: 24, open: true, kind: '', size: '' })
    expect(router.currentRoute.value.query).toEqual({ q: 'gemma-3-1b-it' })
    w.unmount()
  })
  it('opens a model in the address, marks the suggested file and downloads it', async () => {
    const { w, router } = await open()
    await w.get(`[data-model="${QWEN.id}"]`).trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.model).toBe(QWEN.id)
    const row = w.get('[data-choice="Qwen3-8B-Q4_K_M.gguf"]')
    expect(row.text()).toContain('Suggested')
    expect(w.get('[data-choice="Qwen3-8B-BF16.gguf"]').text()).toContain('Too big')
    await row.get('button').trigger('click')
    await flushPromises()
    expect(api.start).toHaveBeenCalledWith(QWEN.id, 'Qwen3-8B-Q4_K_M.gguf')
    expect(w.get('[data-choice="Qwen3-8B-Q4_K_M.gguf"]').text()).toContain('40%')
    w.unmount()
  })
  it('a long list starts with the suggested file; the other sizes are one press away', async () => {
    const many = Array.from({ length: 8 }, (_, i) => ({ ...DETAILS.choices[1]!, id: `q${i}.gguf`, label: `Q${i}` }))
    api.model.mockResolvedValue({ ...DETAILS, choices: [...many, ...DETAILS.choices] })
    const { w } = await open(`/models/find?model=${QWEN.id}`)
    expect(w.get('[data-test="first-choices"]').findAll('li').map((l) => l.attributes('data-choice'))).toEqual(['Qwen3-8B-Q4_K_M.gguf'])
    const more = w.findAll('button').find((b) => b.text().includes('Other sizes'))!
    expect(more.attributes('aria-expanded')).toBe('false')
    await more.trigger('click')
    expect(more.attributes('aria-expanded')).toBe('true')
    expect(w.find('[data-choice="q0.gguf"]').exists()).toBe(true)
    w.unmount()
  })
  it('without access to the folder, says how to give it and offers no download', async () => {
    api.overview.mockResolvedValue({ ...READY, folder: { path: '/models', state: 'denied', free_bytes: 0 } })
    const { w } = await open(`/models/find?model=${QWEN.id}`)
    expect(w.get('[data-test="folder-problem"]').text()).toContain('sudo ./setup.sh access')
    expect(w.get('[data-choice="Qwen3-8B-Q4_K_M.gguf"] button').attributes('disabled')).toBeDefined()
    w.unmount()
  })
  it('a model that needs an account asks for a token, and can be downloaded once connected', async () => {
    api.model.mockResolvedValueOnce({ ...DETAILS, gated: true, access: 'sign_in' }).mockResolvedValue({ ...DETAILS, gated: true })
    api.connect.mockRejectedValueOnce(new Error('Hugging Face does not accept the access token')).mockResolvedValue({ connected: true, name: 'owner' })
    const { w } = await open(`/models/find?model=${QWEN.id}`)
    const download = () => w.get('[data-choice="Qwen3-8B-Q4_K_M.gguf"] button')
    expect(download().attributes('disabled')).toBeDefined()
    const form = w.get('[data-test="hub-account"] form')
    await form.get('input').setValue(' hf_token12345 ')
    await form.trigger('submit')
    await flushPromises()
    expect(form.text()).toContain('does not accept the access token.')
    await form.trigger('submit')
    await flushPromises()
    expect(api.connect).toHaveBeenLastCalledWith('hf_token12345')
    expect(download().attributes('disabled')).toBeUndefined()
    expect(w.text()).toContain('owner')
    expect(w.html()).not.toContain('hf_token12345')
    w.unmount()
  })
  it('a model whose terms are not accepted can be checked again', async () => {
    api.model.mockResolvedValueOnce({ ...DETAILS, access: 'terms' }).mockResolvedValue(DETAILS)
    const { w } = await open(`/models/find?model=${QWEN.id}`)
    expect(w.get('[data-test="hub-model"]').text()).toContain("Accept this model's terms first")
    await w.findAll('button').find((b) => b.text() === 'Check again')!.trigger('click')
    await flushPromises()
    expect(w.get('[data-choice="Qwen3-8B-Q4_K_M.gguf"] button').attributes('disabled')).toBeUndefined()
    w.unmount()
  })
  it('a downloaded file is added from the panel, which closes', async () => {
    api.downloads.mockResolvedValue([running({ state: 'done' })])
    api.file.mockResolvedValue({ name: 'q', filename: 'q.gguf' } as never)
    const { w, router } = await open(`/models/find?model=${QWEN.id}`)
    await w.get('[data-choice="Qwen3-8B-Q4_K_M.gguf"] button').trigger('click')
    await flushPromises()
    expect(w.emitted('add')).toEqual([[{ name: 'q', filename: 'q.gguf' }]])
    expect(router.currentRoute.value.query.model).toBeUndefined()
    w.unmount()
  })
})

describe('ModelDownloadList', () => {
  const list = (d: ModelDownload | ModelDownload[], added: string[] = []) =>
    mount(ModelDownloadList, { props: { downloads: [d].flat(), busyIds: new Set<string>(), addedPaths: new Set(added) }, global: { stubs: { Icon: true } } })
  beforeEach(() => vi.clearAllMocks())

  it('asks before deleting what has arrived, and keeps it on no', async () => {
    const w = list(running())
    confirm.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const cancel = w.get('button[aria-label^="Cancel"]')
    await cancel.trigger('click')
    await flushPromises()
    expect(w.emitted('remove')).toBeUndefined()
    await cancel.trigger('click')
    await flushPromises()
    expect(w.emitted('remove')).toEqual([['d1']])
  })
  it('a finished model is added once, and a helper part never', () => {
    const done = running({ state: 'done', held_bytes: 100 })
    expect(list(done).text()).toContain('Add to my models')
    expect(list(done, [done.path]).text()).toContain('Added')
    expect(list({ ...done, helper: true }).text()).not.toContain('Add to my models')
  })
  it('offers an action on all of them only where it saves presses', () => {
    expect(list(running()).text()).not.toContain('Pause all')
    const w = list([running(), running({ id: 'd2', state: 'queued' }), running({ id: 'd3', state: 'done' })])
    expect(w.text()).toContain('Pause all')
    expect(w.text()).not.toContain('Resume all')
    expect(w.text()).toContain('Clear finished')
  })
  it('deletes a finished file after asking, and never offers it for one that is a model', async () => {
    const done = running({ state: 'done' })
    const w = list(done)
    confirm.mockResolvedValueOnce(true)
    await w.get('button[aria-label^="Delete the file"]').trigger('click')
    await flushPromises()
    expect(w.emitted('delete-file')).toEqual([['d1']])
    expect(list(done, [done.path]).find('button[aria-label^="Delete the file"]').exists()).toBe(false)
  })
  it('a failed one says why and can go on', () => {
    const w = list(running({ state: 'failed', reason: 'The disk is full.' }))
    expect(w.text()).toContain('The disk is full.')
    expect(w.text()).toContain('Resume')
  })
})
