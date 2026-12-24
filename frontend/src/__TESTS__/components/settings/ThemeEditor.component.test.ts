import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ThemeEditor from '../../../components/settings/ThemeEditor.vue'
import { EDITABLE_TOKENS, draftFromPreset } from '../../../theme/themeDraft'
import { TOKEN_LABELS } from '../../../constants/appearance'
import { fieldByLabel } from '../../helpers/fieldByLabel'
import type { ThemeDraft } from '../../../types/theme'

// The page owns saving (useTheme); the editor's contract is what it emits.
function mountEditor(initial: ThemeDraft = draftFromPreset('retro-dark', 'Sea', []), isNew = true) {
  const onSave = vi.fn()
  const onCancel = vi.fn()
  const onDirty = vi.fn()
  const w = mount(ThemeEditor, {
    props: { initial, isNew, takenIds: ['amber'] },
    attrs: { onSave, onCancel, onDirtyChange: onDirty },
    global: { stubs: { Icon: true } },
  })
  const save = () => w.findAll('button').find((b) => /^save theme$/i.test(b.text()))!
  const part = (name: string) => w.findAll('[role="radio"]').find((b) => b.text() === name)!.trigger('click')
  return { w, onSave, onCancel, onDirty, save, part }
}

describe('ThemeEditor', () => {
  it('starts with the few main colours in plain words, and has a field for every editable token under All', async () => {
    const { w, part } = mountEditor()
    expect(w.findAll('input[data-token]').length).toBeLessThan(8)
    expect(w.findAll('label').some((l) => l.text().includes('--'))).toBe(false)
    await part('All')
    expect(w.findAll('input[data-token]')).toHaveLength(EDITABLE_TOKENS.length)
    expect(w.text()).toContain('--canvas')
    expect((fieldByLabel(w, /^Page$/).element as HTMLInputElement).value).toMatch(/^#[0-9a-f]{6}$/)
  })

  it('has a plain name for every editable token', () => {
    expect(EDITABLE_TOKENS.filter((name) => !TOKEN_LABELS[name])).toEqual([])
  })

  it('takes a colour from the picker beside the field', async () => {
    const { w } = mountEditor()
    await w.get('input[type="color"][aria-label="Pick a colour: Page"]').setValue('#102030')
    expect((fieldByLabel(w, /^Page$/).element as HTMLInputElement).value).toBe('#102030')
  })

  it('still says what is wrong when the field is on another part', async () => {
    const { w, part } = mountEditor()
    await fieldByLabel(w, /^Page$/).setValue('nope')
    await part('Shape')
    expect(w.get('[data-test="theme-errors"]').text()).toMatch(/Page.*not a valid colour/)
  })

  it('saves a new theme with only the changed tokens, named after its label', async () => {
    const { w, onSave, save } = mountEditor()
    await fieldByLabel(w, /^name$/i).setValue('Deep sea')
    await fieldByLabel(w, /^Accent$/).setValue('#ffa07a')
    await save().trigger('click')
    expect(onSave).toHaveBeenCalledWith({
      input: { id: 'deep-sea', label: 'Deep sea', base: 'retro-dark', overrides: { 'accent-brand': '#ffa07a' } },
      acknowledgeContrast: false,
    })
  })

  it('keeps the id of an existing theme when it is renamed', async () => {
    const existing = { ...draftFromPreset('retro-dark', 'Amber', []), id: 'amber' }
    const { w, onSave, save, onDirty } = mountEditor(existing, false)
    expect(save().attributes('disabled')).toBeDefined()
    await fieldByLabel(w, /^name$/i).setValue('Amber glow')
    expect(onDirty).toHaveBeenLastCalledWith(true)
    await save().trigger('click')
    expect(onSave.mock.lastCall![0].input).toMatchObject({ id: 'amber', label: 'Amber glow' })
  })

  it('rejects a value that is not valid for its token, and never previews it', async () => {
    const { w, save } = mountEditor()
    await fieldByLabel(w, /^Page$/).setValue('url(https://example.com/x.png)')
    expect(w.text()).toContain('is not a valid colour')
    expect(fieldByLabel(w, /^Page$/).attributes('aria-invalid')).toBe('true')
    expect(save().attributes('disabled')).toBeDefined()
    expect(w.get('[data-test="theme-preview"]').attributes('style') ?? '').not.toContain('url(')
  })

  it('lists failing contrast pairs and saves only once they are acknowledged', async () => {
    const { w, onSave, save, part } = mountEditor()
    await part('Text')
    await fieldByLabel(w, /^Quiet text$/).setValue('#1a1a1a')
    const warning = w.get('[data-test="contrast-warning"]')
    expect(warning.text()).toMatch(/Quiet text on Page/)
    expect(warning.text()).toMatch(/4\.5:1/)
    expect(save().attributes('disabled')).toBeDefined()
    await fieldByLabel(w, /save anyway/i).setValue(true)
    await save().trigger('click')
    expect(onSave.mock.lastCall![0].acknowledgeContrast).toBe(true)
  })

  it('previews edits on a scoped sample, not the page', async () => {
    const { w } = mountEditor()
    await fieldByLabel(w, /^Accent$/).setValue('#ff0000')
    const preview = w.get('[data-test="theme-preview"]')
    expect(preview.attributes('data-theme')).toBe('retro-dark')
    expect(preview.attributes('style')).toContain('--accent-brand: 255 0 0')
    expect(document.documentElement.style.getPropertyValue('--accent-brand')).toBe('')
  })

  it('cancels on request', async () => {
    const { w, onCancel } = mountEditor()
    await w.findAll('button').find((b) => /^cancel$/i.test(b.text()))!.trigger('click')
    expect(onCancel).toHaveBeenCalledTimes(1)
  })
})
