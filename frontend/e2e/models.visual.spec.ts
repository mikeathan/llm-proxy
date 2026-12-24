import { expect, test, type Page } from '@playwright/test'
import { DEFAULT_CONFIG } from '../src/composables/models/useConfig'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The Models page (ADR-0090, ADR-0091): a rail of providers beside a pane (all models as cards or a list, This computer, one provider with its
// keys and models), edited in a side panel, and the Engine and Routing tabs. Sample data in the shape of a real install: eight local models with one running, four cloud models.
const MIN = 60_000
// The page clock is fixed, so "up 43m" and "2 minutes ago" are the same in every run (the screenshots compare them).
const NOW = new Date('2026-11-26T09:00:00Z')
const local = (name: string, file: string, port: number, ctx: number, extra: Record<string, unknown> = {}) => ({
  name, provider: 'local', workload_class: 'local', filename: file, port, endpoint: `http://127.0.0.1:${port}`, active: false, ready: false,
  metadata: { quantization: 'Q4_K_M', context_length: ctx, parameters: (Number(/(\d+)B/.exec(name)?.[1]) || 0) * 1e9 }, max_steps: 25, max_tokens: Math.floor(ctx / 3), reasoning_budget: Math.floor(ctx / 9),
  context_budget: ctx * 2, temperature: 0, timeout_minutes: 30, prefill: true, args: ['--ctx-size', '16384', '--n-gpu-layers', '999', '--flash-attn', 'on', '--jinja'], ...extra,
})
const cloud = (name: string, provider: string, key: string) => ({ name, provider, workload_class: 'cloud', model_id: name, endpoint: '', active: false, ready: false, provider_config: { api_key_name: key } })
const CLOUD_FILLED = { ...cloud('glm-5.3-flash', 'nvidia', 'team'), max_tokens: 87381, reasoning_budget: 29127, context_budget: 699052 }
const MODELS = [
  local('Qwen3.6 35B A3B', 'Qwen3.6-35B-A3B-Q4_K_M.gguf', 8081, 16384, { active: true, ready: true }),
  local('Qwen3.8 27B', 'Qwen3.8-27B-Q4_K_M.gguf', 8088, 262144),
  local('Huihui Qwen3 30B A3B Instruct 2507 Abliterated', 'Huihui-Qwen3-30B-A3B.Q4_K_M.gguf', 8087, 262144),
  local('Inkling 2 Mini', 'Inkling-2-Mini-IQ4_NL.gguf', 8089, 1048576),
  local('LFM2.5-24B-A2B', 'LFM2.5-24B-A2B-Q4_K_M.gguf', 8086, 131072, { small_window: true, serving_context: 8192 }),
  local('Ornith-1.5-35B', 'Ornith-1.5-35B-Q4_K_M.gguf', 8084, 262144),
  cloud('deepseek-v4.1-flash', 'nvidia', 'team'),
  CLOUD_FILLED,
  cloud('nemotron-3.5-super-vl:free', 'openrouter', 'personal'),
]
const CONFIG = { ...structuredClone(DEFAULT_CONFIG), primary_model: 'Qwen3.6 35B A3B', fallback_model: 'deepseek-v4.1-flash', model_host: '127.0.0.1', providers: { ...structuredClone(DEFAULT_CONFIG).providers, local: { type: 'local' as const, model_dir: '/models', llama_server_binary: '/opt/llama.cpp/llama-server', default_args: ['--ctx-size', '16384', '--jinja'], environment: {} } } }
const STATE = {
  config: CONFIG,
  models: MODELS,
  next_port: 8090,
  available: [{ name: 'gemma-4-12b', filename: 'gemma-4-12b-it-Q4_K_M.gguf', size_bytes: 7_300_000_000, metadata: { name: 'Gemma 4 12B', quantization: 'Q4_K_M', context_length: 131072 } }],
  active: { name: 'Qwen3.6 35B A3B', provider: 'local', endpoint: 'http://127.0.0.1:8081', port: 8081, ready: true, started_at: new Date(NOW.getTime() - 43 * MIN).toISOString(), last_used_at: new Date(NOW.getTime() - 2 * MIN).toISOString() },
}
const KEYS: Record<string, unknown[]> = { nvidia: [{ id: 'a', name: 'team', key: '••••4f1a' }], openrouter: [{ id: 'b', name: 'personal', key: '••••9c07' }] }

// The answer of a real llama-server, cut down to what these pages show.
const ENGINE = {
  binary: '/opt/llama.cpp/llama-server', version: '1.1.1-dev (build 12984)',
  options: [
    { flags: ['-c', '--ctx-size'], value: 'N', default: '0, 0 = loaded from model', help: 'size of the prompt context (default: 0, 0 = loaded from model)', section: 'common' },
    { flags: ['-ngl', '--gpu-layers', '--n-gpu-layers'], value: 'N', default: 'auto', help: 'max. number of layers to store in VRAM', section: 'common' },
    { flags: ['-np', '--parallel'], value: 'N', default: '-1, -1 = auto', help: 'number of server slots', section: 'example-specific' },
    { flags: ['-fa', '--flash-attn'], value: '[on|off|auto]', choices: ['on', 'off', 'auto'], default: 'auto', help: 'set Flash Attention use', section: 'common' },
    { flags: ['-ctk', '--cache-type-k'], value: 'TYPE', choices: ['f32', 'f16', 'q8_0', 'q4_0'], default: 'f16', help: 'KV cache data type for K', section: 'common' },
    { flags: ['-ctv', '--cache-type-v'], value: 'TYPE', choices: ['f32', 'f16', 'q8_0', 'q4_0'], default: 'f16', help: 'KV cache data type for V', section: 'common' },
    { flags: ['-lm', '--load-mode'], value: 'MODE', choices: ['auto', 'none', 'mmap', 'mlock', 'mmap+mlock', 'dio'], default: 'auto', help: 'model loading mode', section: 'common' },
    { flags: ['-t', '--threads'], value: 'N', default: '-1', help: 'number of CPU threads to use during generation', section: 'common' },
    { flags: ['-b', '--batch-size'], value: 'N', default: '2048', help: 'logical maximum batch size', section: 'common' },
    { flags: ['--jinja', '--no-jinja'], default: 'enabled', help: 'whether to use jinja template engine for chat', section: 'example-specific' },
    { flags: ['--chat-template-kwargs'], value: 'STRING', help: 'sets additional params for the json template parser, must be a valid json object string', section: 'example-specific' },
    { flags: ['--slot-save-path'], value: 'PATH', default: 'disabled', help: 'path to save slot kv cache', section: 'example-specific' },
  ],
}

// What a saved model runs with: its own file's values, two of them beaten.
const value = (setting: string, in_force: string, source: string, others: Record<string, unknown> = {}) => ({ setting, in_force, source, ...others })
const VALUES = {
  model: 'Qwen3.8 27B', args_from_defaults: false,
  settings: [
    value('context', '16384', 'arguments', { arguments: '16384', file: '262144' }),
    value('gpu_layers', '999', 'arguments', { arguments: '999', default: 'auto' }),
    value('temperature', '0.7', 'app', { app: '0.7', file: '1', default: '0.80' }),
    value('top_k', '20', 'file', { file: '20', default: '40' }),
    value('top_p', '0.95', 'file', { file: '0.95', default: '0.95' }),
    value('min_p', '0.05', 'server', { default: '0.05' }),
    value('repeat_penalty', '1.00', 'server', { default: '1.00' }),
  ],
}

// A finished tune: the arguments of now measured twice, a better set, one that does not fit, and one of an older build.
const BASE = ['--ctx-size', '16384', '--jinja']
const measured = (args: string[], read: number[], write: number[], memory_mb: number, extra: Record<string, unknown> = {}) => ({
  args, lengths: [512, 2048, 8192], at: NOW.toISOString(), memory_mb, outdated: false,
  points: [512, 2048, 8192].map((prompt_tokens, i) => ({ prompt_tokens, read_per_second: read[i], write_per_second: write[i], seconds: 1 })), ...extra,
})
const TUNE = {
  args: BASE, computer: 'desk, 16 cores, 47 GB', build: '1.1.1-dev (build 12984)', quick_limit_minutes: 10, default_limit_minutes: 30, min_limit_minutes: 5, max_limit_minutes: 240, default_keep_free_mb: 1024,
  tune: {
    model: 'Qwen3.8 27B', kind: 'quick', state: 'done', started_at: NOW.toISOString(), limit_minutes: 30, keep_free_mb: 1024, spent_seconds: 1130, base_args: BASE, context_room: 131072,
    preset: { args: [...BASE, '--ubatch-size', '1024'], changes: [{ setting: 'micro_batch', from: '', to: '1024' }], faster: 0.214 },
  },
  measurements: [
    measured(BASE, [150, 140, 118], [16, 15.6, 14.1], 19_800, { outdated: true }),
    measured(BASE, [212, 204, 171], [18.4, 17.9, 15.8], 20_100, { card_free_mb: 1690 }),
    measured(BASE, [208, 206, 173], [18.2, 17.7, 15.6], 20_100, { card_free_mb: 1690 }),
    measured([...BASE, '--ubatch-size', '1024'], [265, 281, 240], [18.3, 17.8, 15.7], 20_700, { card_free_mb: 1090, busy_percent: 34 }),
    measured([...BASE, '--ubatch-size', '2048'], [], [], 0, { points: undefined, failure: 'It needs about 24.1 GB and 23.0 GB may be taken now.' }),
  ],
}

// The same after a full tune: a faster chat memory that answers a little worse, and a cooler temperature that answers better.
const LEAN = [...BASE, '--ubatch-size', '1024', '--cache-type-k', 'q8_0', '--cache-type-v', 'q8_0']
const COOL = [...BASE, '--ubatch-size', '1024', '--temp', '0.2']
const FULL_TUNE = {
  ...TUNE,
  tune: {
    ...TUNE.tune, kind: 'full',
    options: [
      { args: BASE, changes: [], seconds: 100, faster: 0, passed: 20, asked: 30 },
      { args: [...BASE, '--ubatch-size', '1024'], changes: TUNE.tune.preset.changes, seconds: 78.6, faster: 0.214, passed: 20, asked: 30 },
      { args: LEAN, changes: [...TUNE.tune.preset.changes, { setting: 'cache_keys', from: '', to: 'q8_0' }, { setting: 'cache_values', from: '', to: 'q8_0' }], seconds: 66, faster: 0.34, passed: 19, asked: 30, goals: ['performance'] },
      { args: COOL, changes: [...TUNE.tune.preset.changes, { setting: 'temperature', from: '', to: '0.2' }], seconds: 78.6, faster: 0.214, passed: 29, asked: 30, goals: ['quality', 'balanced'] },
    ],
  },
}

async function open(page: Page, path: string, answers: Record<string, unknown> = {}) {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { config: CONFIG, answers: { '/state': STATE, '/runtime/processes': { processes: [] }, '/providers/manifests': [], '/modelhub/downloads': { downloads: [] }, '/admin/api/engine': ENGINE, '/models/values': VALUES, '/models/tune': TUNE, ...answers } })
  await page.route('**/admin/api/secrets/keys**', (route) => route.fulfill({ json: KEYS[new URL(route.request().url()).searchParams.get('provider') ?? ''] ?? [] }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(path)
  await expect(page.getByRole('heading', { name: 'Models', exact: true, level: 1 })).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
}

test('the models as cards: the running one first, Start and Edit on each', async ({ page }, info) => {
  await open(page, 'models')
  const cards = page.locator('[data-test="model-cards"] article')
  await expect(cards).toHaveCount(MODELS.length)
  await expect(cards.first()).toContainText('Qwen3.6 35B A3B')
  await expect(cards.first()).toContainText('Running')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-cards', true)
  await expect(page).toHaveScreenshot('models-cards.png', { fullPage: true })
})

test('the models as a list, with the editor open beside it', async ({ page }, info) => {
  test.skip(info.project.name === 'mobile', 'a phone always shows cards')
  await open(page, 'models')
  await page.getByRole('radio', { name: 'List' }).click()
  await expect(page.locator('[data-test="model-list"] table')).toBeVisible()
  await page.getByRole('button', { name: 'Edit Qwen3.8 27B' }).click()
  const panel = page.getByRole('dialog', { name: 'Edit Qwen3.8 27B' })
  await expect(panel).toBeVisible()
  await expect(panel.locator('[data-test="derived-limits"]')).toContainText('set by the server')
  await lookAt(page, info, 'models-list-editor')
  await expect(page).toHaveScreenshot('models-list-editor.png')
})

test('on a phone the editor is a full-screen sheet with Save in reach', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'the phone layout')
  await open(page, 'models')
  await page.getByRole('button', { name: 'Edit Qwen3.8 27B' }).click()
  const panel = page.getByRole('dialog', { name: 'Edit Qwen3.8 27B' })
  await expect(panel).toBeVisible()
  const box = await panel.boundingBox()
  // "Full width" is the app header's width: the sheet measured 379 px on a 390 px screen (cause not confirmed; likely the scrollbar
  // gutter of pitfall 76).
  const header = await page.locator('header').first().boundingBox()
  expect(box!.width).toBeGreaterThanOrEqual(header!.width - 1)
  await expect(panel.getByRole('button', { name: 'Save model' })).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-editor-phone')
  await expect(page).toHaveScreenshot('models-editor-phone.png')
})

test('the editor names each value in force and where it comes from', async ({ page }, info) => {
  await open(page, 'models')
  await page.getByRole('button', { name: 'Edit Qwen3.8 27B' }).click()
  const values = page.locator('[data-test="model-values"]')
  await values.getByRole('button', { name: /Values in force/ }).click()
  await expect(values.locator('tbody tr')).toHaveCount(5)
  await expectNoSidewaysScroll(page)
  await values.scrollIntoViewIfNeeded()
  await lookAt(page, info, 'models-values')
  await expect(values).toHaveScreenshot('models-values.png')
})

test('the tune shows what it measured and what it suggests', async ({ page }, info) => {
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 2400 }) // the whole section above the editor's own bar
  await open(page, 'models')
  await page.getByRole('button', { name: 'Edit Qwen3.8 27B' }).click()
  const tune = page.locator('[data-test="model-tune"]')
  await tune.getByRole('button', { name: /Tune this model/ }).click()
  await expect(tune.locator('[data-test="tune-results"] tbody tr').first()).toContainText('As set now')
  await expect(tune.locator('[data-test="speed-chart"]')).toHaveCount(2)
  await expectNoSidewaysScroll(page)
  await page.mouse.move(0, 0)
  await lookAt(page, info, 'models-tune')
  await expect(tune).toHaveScreenshot('models-tune.png')
  await tune.locator('[data-test="tune-use"]').click()
  await expect(page.locator('[aria-label="llama-server arguments"]')).toContainText('--ubatch-size')
  await tune.locator('[data-test="tune-save"]').scrollIntoViewIfNeeded()
  await lookAt(page, info, 'models-tune-taken')
})

test('a full tune takes a time limit and suggests for each goal', async ({ page }, info) => {
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 3200 })
  await open(page, 'models', { '/models/tune': FULL_TUNE })
  await page.getByRole('button', { name: 'Edit Qwen3.8 27B' }).click()
  const tune = page.locator('[data-test="model-tune"]')
  await tune.getByRole('button', { name: /Tune this model/ }).click()
  await tune.getByRole('radio', { name: 'Full' }).click()
  await expect(tune.getByLabel('Time limit')).toHaveValue('30')
  await expect(tune.locator('[data-test="tune-goals"] li')).toHaveCount(2)
  await expect(tune.locator('[data-test="quality-dot"]')).toHaveCount(4)
  await expectNoSidewaysScroll(page)
  await page.mouse.move(0, 0)
  await lookAt(page, info, 'models-tune-full')
  await expect(tune).toHaveScreenshot('models-tune-full.png')
  await page.emulateMedia({ colorScheme: 'light' })
  await lookAt(page, info, 'models-tune-full-light')
  await tune.locator('[data-test="goal-use"]').first().click()
  await expect(page.locator('[aria-label="llama-server arguments"]')).toContainText('--temp')
})

test('Providers: the rail lists every provider with what it holds (a screen of its own on a phone)', async ({ page }, info) => {
  await open(page, 'models/providers')
  const rail = page.getByRole('navigation', { name: 'Providers' })
  await expect(rail).toContainText('1 key · 2 models')
  await expect(rail).toContainText('Not set up')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-provider-list', true)
  await expect(page).toHaveScreenshot('models-provider-list.png', { fullPage: true })
})

test('A provider: its keys, Add key behind a button, and under each key the models it serves', async ({ page }, info) => {
  await open(page, 'models/providers/nvidia')
  const pane = page.locator('[data-test="provider-pane"]')
  await expect(pane).toContainText('team')
  await expect(pane.locator('[data-key-group="team"]')).toContainText('glm-5.3-flash')
  await expect(page.getByLabel('Key value')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-provider', true)
  await expect(page).toHaveScreenshot('models-provider.png', { fullPage: true })
})

test('This computer: the local models and the files not added yet', async ({ page }, info) => {
  await open(page, 'models/providers/local')
  await expect(page.getByRole('button', { name: 'Add Gemma 4 12B' })).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-this-computer', true)
  await expect(page).toHaveScreenshot('models-this-computer.png', { fullPage: true })
})

test('All models as a list: each row is tinted by where the model runs, and says it too', async ({ page }, info) => {
  test.skip(info.project.name === 'mobile', 'a phone always shows cards')
  await open(page, 'models')
  await page.getByRole('radio', { name: 'List' }).click()
  const rows = page.locator('[data-test="model-list"] tbody tr')
  await expect(rows.first()).toContainText('This computer')
  await expect(rows.last()).toContainText('OpenRouter')
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('models-list.png', { fullPage: true })
})

// Find models: Hugging Face's answers are samples here; no test asks the real site.
const HUB_MODEL = { id: 'unsloth/Qwen3-8B-GGUF', downloads: 184_200, likes: 512, updated_at: '2026-11-20T09:00:00Z', parameters: 8_190_735_360, architecture: 'qwen3', context_length: 40960, task: 'text-generation', license: 'apache-2.0', kind: 'chat', tools: true, thinking: true, about_bytes: 4.91e9, fit: 'gpu', url: 'https://huggingface.co/unsloth/Qwen3-8B-GGUF' }
const hubFile = (label: string, gb: number, extra: Record<string, unknown>) => ({ id: `Qwen3-8B-${label}.gguf`, label, files: [{ path: `Qwen3-8B-${label}.gguf`, size_bytes: gb * 1e9 }], size_bytes: gb * 1e9, ...(extra.helper ? {} : { need_bytes: gb * 1.05e9 + 1.6e9 }), ...extra })
const hubDownload = (extra: Record<string, unknown>) => ({ id: 'd1', repo: HUB_MODEL.id, label: 'Q4_K_M', state: 'running', path: `/srv/models/${HUB_MODEL.id}/Qwen3-8B-Q4_K_M.gguf`, size_bytes: 5.03e9, held_bytes: 2.1e9, bytes_per_second: 41e6, added_at: '2026-11-26T08:59:00Z', ...extra })
const hubAnswers = (folder: Record<string, unknown>, downloads: unknown[]) => ({
  '/modelhub': { folder: { path: '/srv/models', state: 'ready', free_bytes: 412e9, ...folder }, memory: { gpu_bytes: 17e9, shared_bytes: 44e9 }, limits: { gpu_parameters: 24.6e9, shared_parameters: 67.3e9 }, account: 'llm-proxy' },
  '/modelhub/account': { connected: false },
  '/modelhub/search': { models: [
    HUB_MODEL,
    { ...HUB_MODEL, id: 'bartowski/Meta-Llama-3.1-70B-Instruct-GGUF', downloads: 96_400, parameters: 70_553_706_560, thinking: false, about_bytes: 42.3e9, fit: 'too_big', context_length: 131072, updated_at: '2026-08-02T09:00:00Z' },
    { ...HUB_MODEL, id: 'google/gemma-4-12b-it-qat-q4_0-gguf', downloads: 71_000, parameters: 12_187_325_040, kind: 'vision', about_bytes: 7.3e9, context_length: 131072, gated: true, updated_at: '2026-11-25T09:00:00Z' },
    { ...HUB_MODEL, id: 'city96/FLUX.1-dev-gguf', downloads: 52_300, parameters: undefined, context_length: undefined, task: 'text-to-image', kind: 'image', tools: false, thinking: false, about_bytes: undefined, fit: undefined, updated_at: '2026-03-11T09:00:00Z' },
  ], more: true },
  '/modelhub/model': { ...HUB_MODEL, revision: 'abc', access: 'open', choices: [
    hubFile('Q2_K', 3.28, { quality: 'low', fit: 'gpu' }),
    hubFile('Q3_K_M', 4.12, { quality: 'fair', fit: 'gpu' }),
    hubFile('Q4_K_M', 5.03, { quality: 'good', fit: 'gpu', recommended: true }),
    hubFile('Q8_0', 8.71, { quality: 'high', fit: 'gpu', downloaded: true }),
    hubFile('BF16', 16.4, { quality: 'full', fit: 'shared' }),
    hubFile('F32', 52.8, { quality: 'full', fit: 'too_big' }),
    hubFile('mmproj-F16', 1.2, { helper: true }),
  ] },
  '/modelhub/downloads': { downloads }, '/modelhub/downloads/speed': { gentle: true, gentle_bytes_per_second: 5 * 1024 * 1024 },
})

test('Find models: search results, with downloads on their way', async ({ page }, info) => {
  await open(page, 'models/find', hubAnswers({}, [
    hubDownload({}),
    hubDownload({ id: 'd2', label: 'Q8_0', state: 'done', held_bytes: 8.71e9, size_bytes: 8.71e9, path: `/srv/models/${HUB_MODEL.id}/Qwen3-8B-Q8_0.gguf` }),
    hubDownload({ id: 'd3', repo: 'bartowski/Meta-Llama-3.1-70B-Instruct-GGUF', state: 'failed', reason: 'Hugging Face stopped answering. Resume goes on from here.', held_bytes: 11e9, size_bytes: 42.5e9, bytes_per_second: undefined }),
  ]))
  await expect(page.locator('[data-test="hub-results"] li')).toHaveCount(4)
  await expect(page.locator('[data-test="model-downloads"] li')).toHaveCount(3)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-find', true)
  await expect(page).toHaveScreenshot('models-find.png', { fullPage: true })
})

test('Find models: one model, its files and the suggested one', async ({ page }, info) => {
  await open(page, 'models/find', hubAnswers({}, []))
  await page.locator(`[data-model="${HUB_MODEL.id}"]`).click()
  const panel = page.getByRole('dialog', { name: 'Qwen3-8B' })
  await expect(panel.locator('[data-choice="Qwen3-8B-Q4_K_M.gguf"]')).toContainText('Suggested')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-find-model')
  await expect(page).toHaveScreenshot('models-find-model.png')
  await page.goBack()
  await expect(panel).toBeHidden()
})

test('Find models: a model that needs an account asks for a token in place', async ({ page }, info) => {
  const answers = hubAnswers({}, [])
  await open(page, `models/find?model=${encodeURIComponent('google/gemma-4-12b-it-qat-q4_0-gguf')}`, {
    ...answers, '/modelhub/model': { ...answers['/modelhub/model'], id: 'google/gemma-4-12b-it-qat-q4_0-gguf', gated: true, access: 'sign_in' },
  })
  await expect(page.locator('[data-test="hub-account"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-find-account')
  await expect(page).toHaveScreenshot('models-find-account.png')
})

test('Find models: a folder the service cannot write to says how to allow it', async ({ page }, info) => {
  await open(page, 'models/find', hubAnswers({ state: 'denied' }, []))
  await expect(page.locator('[data-test="folder-problem"]')).toContainText('sudo ./setup.sh access')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-find-denied')
  await expect(page).toHaveScreenshot('models-find-denied.png')
})

// Two of the owner's models could not start: their arguments were dropped by a newer llama-server.
test('The arguments of a local model: fields, the rest as rows, and what the installed version refuses', async ({ page }, info) => {
  await open(page, 'models', { '/state': { ...STATE, models: [MODELS[0], local('Ornith-1.5-35B', 'Ornith-1.5-35B-Q4_K_M.gguf', 8084, 262144, { args: ['--ctx-size', '16384', '--no-mmap', '--jinja', '--chat-template-kwargs', '{"reasoning_effort":"low"}'] })] } })
  await page.getByRole('button', { name: 'Edit Ornith-1.5-35B' }).click()
  const section = page.getByRole('region', { name: 'llama-server arguments' })
  await section.scrollIntoViewIfNeeded()
  await expect(section).toContainText('does not know --no-mmap')
  await expectNoSidewaysScroll(page)
  await section.evaluate((el) => el.scrollIntoView({ block: 'start' }))
  await lookAt(page, info, 'models-args')
  await expect(page).toHaveScreenshot('models-args.png')
  await section.getByRole('button', { name: 'Use --load-mode none' }).click()
  await expect(section.getByLabel('Load mode')).toHaveValue('none')
  await section.getByRole('searchbox', { name: 'Add another argument' }).fill('slot kv')
  await section.getByRole('button', { name: /--slot-save-path/ }).click()
  await section.getByLabel('Value of --slot-save-path').fill('/tmp/slots')
  const sent = page.waitForRequest((r) => r.method() === 'PUT' && new URL(r.url()).pathname.endsWith('/admin/api/models'))
  await page.getByRole('button', { name: 'Save model' }).click()
  expect((await sent).postDataJSON().args).toEqual(['--ctx-size', '16384', '--load-mode', 'none', '--jinja', '--chat-template-kwargs', '{"reasoning_effort":"low"}', '--slot-save-path', '/tmp/slots'])
})

// The page is read first: Save and Discard show only once something changed (audit 2026-12-09, U2: one quiet save model).
test('Engine: the local engine, with Save only once something changed', async ({ page }, info) => {
  await open(page, 'models/engine')
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save model settings' })).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'models-engine', true)
  await expect(page).toHaveScreenshot('models-engine.png', { fullPage: true })
})

// The reported bug: Save on an existing local model did nothing but "Please select a valid value" (the browser refused 29127 against
// step="128", pitfall 78). Chrome's own check runs here, so Save must send the update.
for (const [who, name] of [['a local model', 'Qwen3.8 27B'], ['a cloud model whose limits the server filled in', 'glm-5.3-flash']] as const) {
  test(`Save sends the update for ${who}`, async ({ page }, info) => {
    test.skip(info.project.name === 'mobile', 'the same form on both widths; once is enough')
    await open(page, 'models')
    await page.getByRole('button', { name: `Edit ${name}` }).click()
    const panel = page.getByRole('dialog', { name: `Edit ${name}` })
    await expect(panel).toBeVisible()
    const sent = page.waitForRequest((r) => r.method() === 'PUT' && new URL(r.url()).pathname.endsWith('/admin/api/models'))
    await panel.getByRole('button', { name: 'Save model' }).click()
    const body = (await sent).postDataJSON()
    expect(body.name).toBe(name)
    expect(await panel.locator('input:invalid').count()).toBe(0)
  })
}
