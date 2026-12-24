import { ACCENT_IDS, PRESET_IDS, RETIRED_PRESET_IDS } from '../../../types/theme'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { memoryStorage } from '../../helpers/memoryStorage'
import { fieldByLabel } from '../../helpers/fieldByLabel'
import type { createThemeController as CreateController } from '../../../composables/ui/useTheme'

// A real theme controller on in-memory storage and a detached root, so the
// page is tested against the actual validator and persistence.
let controller: ReturnType<typeof CreateController>
vi.mock('../../../composables/ui/useTheme', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../../composables/ui/useTheme')>()
  return { ...actual, useTheme: () => controller }
})
const download = vi.fn()
vi.mock('../../../utils/download', () => ({ downloadText: (...args: unknown[]) => download(...args) }))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

import { createThemeController } from '../../../composables/ui/useTheme'
import AppearanceSettings from '../../../components/settings/AppearanceSettings.vue'

const SEA = { id: 'sea', label: 'Sea', base: 'retro-dark', overrides: { 'accent-brand': '#ffa07a' } }
const LOW_CONTRAST = { id: 'murky', label: 'Murky', base: 'retro-dark', overrides: { 'text-muted': '#1a1a1a' } }

function setup(storage = memoryStorage()) {
  controller = createThemeController({ storage, root: document.createElement('html'), matchMedia: undefined })
  controller.start()
  const onDirty = vi.fn()
  const w = mount(AppearanceSettings, { attrs: { onDirtyChange: onDirty }, global: { stubs: { Icon: true } } })
  const button = (name: RegExp) =>
    w.findAll('button').find((b) => name.test(b.text()) || name.test(b.attributes('aria-label') ?? ''))
  const tab = (name: string) => w.findAll('[role="radiogroup"] [role="radio"]').find((b) => b.text() === name)!.trigger('click')
  /** A menu is drawn where its button is; its items are pressed there. */
  const act = async (theme: string, action: string) => {
    await tab('Yours')
    await w.get(`button[aria-label="Actions for ${theme}"]`).trigger('click')
    await w.findAll('[data-menu-item] button').find((b) => b.text() === action)!.trigger('click')
    await flushPromises()
  }
  return { w, onDirty, button, tab, act }
}

async function importFile(w: ReturnType<typeof setup>['w'], text: string, name = 'theme.json') {
  const input = w.get('input[type="file"]')
  Object.defineProperty(input.element, 'files', { value: [new File([text], name, { type: 'application/json' })], configurable: true })
  await input.trigger('change')
  await flushPromises()
}

describe('AppearanceSettings', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    confirm.mockResolvedValue(true)
  })

  const offered = (w: ReturnType<typeof setup>['w']) => w.findAll('input[type="radio"][name="theme"]').map((r) => r.attributes('value'))

  it('applies a theme as soon as it is picked, and shows it large', async () => {
    const { w, tab } = setup()
    await w.get('input[name="theme"][value="blueprint"]').setValue(true)
    expect(controller.current.value.themeId).toBe('blueprint')
    expect(w.get('[data-test="theme-sample"]').attributes('data-theme')).toBe('blueprint')
    await tab('Light')
    await w.get('input[name="theme"][value="retro-paper"]').setValue(true)
    expect(controller.current.value.themeId).toBe('retro-paper')
  })

  it('offers every theme that is not retired, by kind, and a retired one only while it is in use', async () => {
    const { w, tab } = setup()
    const seen: (string | undefined)[] = []
    for (const kind of ['Dark', 'Light', 'Blended']) {
      await tab(kind)
      expect(offered(w)).toContain({ Dark: 'slate', Light: 'porcelain', Blended: 'aurora' }[kind])
      seen.push(...offered(w))
    }
    expect(seen.sort()).toEqual(PRESET_IDS.filter((id) => !RETIRED_PRESET_IDS.includes(id)).sort())
    await tab('Dark')
    expect(offered(w)).not.toContain('retro-plum')
    controller.selectPreset('retro-plum')
    await flushPromises()
    expect(offered(w)).toContain('retro-plum')
  })

  it('opens on the kind of the theme in use', async () => {
    const storage = memoryStorage()
    const first = createThemeController({ storage, root: document.createElement('html'), matchMedia: undefined })
    first.selectPreset('neon')
    await flushPromises()
    const { w } = setup(storage)
    expect(offered(w)).toContain('neon')
  })

  it('surprises with a theme that is not the one in use, and shows its kind', async () => {
    const { w, button } = setup()
    for (let i = 0; i < 12; i++) {
      const before = controller.current.value.themeId
      await button(/^surprise me$/i)!.trigger('click')
      const now = controller.current.value.themeId
      expect(now).not.toBe(before)
      expect(RETIRED_PRESET_IDS).not.toContain(now)
      expect(offered(w)).toContain(now)
    }
  })

  describe('accent', () => {
    const radio = (w: ReturnType<typeof setup>['w'], value: string) => w.get(`input[type="radio"][name="accent"][value="${value}"]`)

    it('offers the theme\'s own accent and every swatch, with the theme\'s own chosen to begin with', () => {
      const { w } = setup()
      const values = w.findAll('input[type="radio"][name="accent"]').map((r) => r.attributes('value'))
      expect(values).toEqual(['default', ...ACCENT_IDS])
      expect((radio(w, 'default').element as HTMLInputElement).checked).toBe(true)
    })

    it('applies a swatch as soon as it is picked, and goes back to the theme\'s own', async () => {
      const { w } = setup()
      await radio(w, 'sky').setValue(true)
      expect(controller.accent.value).toEqual({ kind: 'named', id: 'sky' })
      expect(controller.current.value.overrides['accent-brand']).toBeDefined()
      expect((radio(w, 'sky').element as HTMLInputElement).checked).toBe(true)
      await radio(w, 'default').setValue(true)
      expect(controller.accent.value).toBeNull()
      expect(controller.current.value.overrides).toEqual({})
    })

    it('takes any colour from the colour picker', async () => {
      const { w } = setup()
      await w.get('input[type="color"][aria-label="Custom accent colour"]').setValue('#2f9e44')
      expect(controller.accent.value).toEqual({ kind: 'custom', hex: '#2f9e44' })
    })

    it('says it is the custom theme\'s business while one is in use, and offers no choice', async () => {
      const { w } = setup()
      controller.saveCustomTheme(SEA)
      controller.selectCustom('sea')
      await flushPromises()
      expect(w.find('input[name="accent"]').exists()).toBe(false)
      expect(w.text()).toMatch(/your own theme sets its own accent/i)
    })
  })

  it('follows the system setting until a theme is chosen', async () => {
    const { w } = setup()
    const follow = fieldByLabel(w, /follow the system/i)
    expect((follow.element as HTMLInputElement).checked).toBe(true)
    await follow.setValue(false)
    expect(controller.selection.value).toEqual({ kind: 'preset', id: 'retro-dark-soft' })
    await follow.setValue(true)
    expect(controller.selection.value).toBeNull()
  })

  it('says there is no theme of your own yet', async () => {
    const { w, tab } = setup()
    await tab('Yours')
    expect(w.text()).toContain('No themes of your own yet')
  })

  it('copies the theme in use into the editor, saves it and lists it under Yours', async () => {
    const { w, button } = setup()
    await button(/^copy this theme$/i)!.trigger('click')
    expect(w.text()).toContain('New theme')
    await fieldByLabel(w, /^Accent$/).setValue('#ffa07a')
    await button(/^save theme$/i)!.trigger('click')
    expect(controller.customThemes.value.map((t) => t.label)).toEqual(['Retro dark · soft copy'])
    expect(w.text()).not.toContain('New theme')
    expect(offered(w)).toEqual(['retro-dark-soft-copy'])
  })

  it('copies a theme of your own with its colours', async () => {
    const { w, act } = setup()
    controller.saveCustomTheme(SEA)
    await flushPromises()
    await act('Sea', 'Duplicate')
    expect((fieldByLabel(w, /^Accent$/).element as HTMLInputElement).value).toBe('#ffa07a')
    expect((fieldByLabel(w, /^name$/i).element as HTMLInputElement).value).toBe('Sea copy')
  })

  it('uses, exports and deletes a theme of your own', async () => {
    const { w, tab, act } = setup()
    controller.saveCustomTheme(SEA)
    await tab('Yours')
    await w.get('input[name="theme"][value="sea"]').setValue(true)
    expect(controller.selection.value).toEqual({ kind: 'custom', id: 'sea' })
    expect(w.get('[data-test="theme-sample"]').attributes('style')).toContain('--accent-brand: 255 160 122')

    await act('Sea', 'Export')
    expect(download).toHaveBeenCalledWith('sea.theme.json', expect.stringContaining('"accent-brand": "#ffa07a"'), 'application/json')

    confirm.mockResolvedValueOnce(false)
    await act('Sea', 'Delete')
    expect(controller.customThemes.value).toHaveLength(1)
    await act('Sea', 'Delete')
    expect(controller.customThemes.value).toHaveLength(0)
    expect(controller.selection.value).toEqual({ kind: 'preset', id: 'retro-dark' })
  })

  it('imports a valid theme file', async () => {
    const { w } = setup()
    await importFile(w, JSON.stringify(SEA))
    expect(controller.customThemes.value.map((t) => t.id)).toEqual(['sea'])
    expect(toast.success).toHaveBeenCalled()
  })

  it('rejects a bad theme file with the reason, changing nothing', async () => {
    const { w } = setup()
    await importFile(w, JSON.stringify({ ...SEA, overrides: { canvas: 'url(https://example.com)' } }), 'evil.json')
    expect(w.get('[data-test="import-error"]').text()).toMatch(/evil\.json/)
    expect(w.get('[data-test="import-error"]').text()).toMatch(/not a valid colour/)
    expect(controller.customThemes.value).toHaveLength(0)

    await importFile(w, '{ nope')
    expect(w.get('[data-test="import-error"]').text()).toMatch(/not valid JSON/)
  })

  it('asks before an import replaces a theme with the same id', async () => {
    const { w } = setup()
    controller.saveCustomTheme(SEA)
    confirm.mockResolvedValueOnce(false)
    await importFile(w, JSON.stringify({ ...SEA, label: 'Sea 2' }))
    expect(controller.customThemes.value[0]!.label).toBe('Sea')
  })

  it('opens an imported theme with contrast failures in the editor for acknowledgement', async () => {
    const { w, button } = setup()
    await importFile(w, JSON.stringify(LOW_CONTRAST))
    expect(controller.customThemes.value).toHaveLength(0)
    expect(w.find('[data-test="contrast-warning"]').exists()).toBe(true)
    await fieldByLabel(w, /save anyway/i).setValue(true)
    await button(/^save theme$/i)!.trigger('click')
    expect(controller.customThemes.value.map((t) => t.id)).toEqual(['murky'])
  })

  it('reports an open editor with edits to the page guard', async () => {
    const { w, button, onDirty, act } = setup()
    controller.saveCustomTheme(SEA)
    await flushPromises()
    await act('Sea', 'Edit')
    await fieldByLabel(w, /^name$/i).setValue('Sea two')
    expect(onDirty).toHaveBeenLastCalledWith(true)
    await button(/^cancel$/i)!.trigger('click')
    expect(onDirty).toHaveBeenLastCalledWith(false)
  })
})
