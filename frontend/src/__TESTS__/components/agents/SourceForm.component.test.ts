import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import SourceForm from '../../../components/agents/SourceForm.vue'
import { blankSourceForm } from '../../../domain/sources'
import type { HttpSource, SourceForm as Form, SourceTestAnswer } from '../../../types/panels'

const saved = (over: Partial<HttpSource> = {}): HttpSource => ({
  name: 'jellyfin', url: 'http://192.168.50.10:8096', host: '192.168.50.10:8096', enabled: true, auth_kind: 'header', auth_header: 'Authorization',
  has_secret: true, reads: [{ name: 'counts', from: '', path: '/Items/Counts' }], tool: 'source__jellyfin', ...over,
})

// A parent that keeps the form, as the page does, so typing is reflected back.
function mountForm(props: { form?: Partial<Form>; current?: HttpSource; test?: SourceTestAnswer | null; testedRead?: string } = {}) {
  const model = ref<Form>({ ...blankSourceForm(), ...props.form })
  const w = mount(SourceForm, {
    props: {
      modelValue: model.value, current: props.current, saving: false, testing: false, test: props.test ?? null, testedRead: props.testedRead ?? '', error: '',
      'onUpdate:modelValue': (f: Form) => { model.value = f; void w.setProps({ modelValue: f }) },
    },
    global: { stubs: { Icon: true } },
  })
  return { w, model }
}

describe('SourceForm', () => {
  it('cannot be saved until it has a name, an address and every read has a name and a path', async () => {
    const { w } = mountForm()
    expect(w.get('[data-test="source-save"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="source-name"]').setValue('jellyfin')
    await w.get('[data-test="source-url"]').setValue('http://192.168.50.10:8096')
    await w.get('[data-test="source-read-path"]').setValue('/Items/Counts')
    expect(w.get('[data-test="source-save"]').attributes('disabled')).toBeUndefined()
    await w.get('[data-test="source-read-add"]').trigger('click')
    expect(w.findAll('[data-test="source-read"]')).toHaveLength(2)
    expect(w.get('[data-test="source-save"]').attributes('disabled')).toBeDefined()
  })

  it('tests one read by its name, with the stored key on an edit', async () => {
    const { w } = mountForm({ form: { name: 'jellyfin', url: 'http://192.168.50.10:8096', auth_kind: 'header', auth_header: 'Authorization', reads: [{ name: 'counts', from: '', path: '/Items/Counts', about: '', fields: [] }] }, current: saved() })
    await w.get('[data-test="source-read-test"]').trigger('click')
    expect(w.emitted('test')).toEqual([['counts']])
  })

  it('adds a value picked from the answer, with a label from its key', async () => {
    const test: SourceTestAnswer = { ok: true, read: 'counts', answer: { MovieCount: 117, SeriesCount: 2 } }
    const { w, model } = mountForm({ form: { name: 'jellyfin', url: 'http://x', reads: [{ name: 'counts', from: '', path: '/Items/Counts', about: '', fields: [] }] }, test, testedRead: 'counts' })
    const leaves = w.findAll('[data-test="answer-leaf"]')
    expect(leaves.map((l) => l.text())).toEqual([expect.stringContaining('117'), expect.stringContaining('2')])
    await leaves[0]!.trigger('click')
    await leaves[0]!.trigger('click')
    expect(model.value.reads[0]!.fields).toEqual([{ label: 'Movie count', path: 'MovieCount', unit: '' }])
  })

  it('shows a warning, not a success, when a read answered without any of its values', () => {
    const test: SourceTestAnswer = { ok: true, read: 'counts', warning: 'none of the values is in the answer', values: [{ label: 'x', value: null, missing: true }] }
    const { w } = mountForm({ form: { name: 'j', url: 'http://x', reads: [{ name: 'counts', from: '', path: '/', about: '', fields: [] }] }, test, testedRead: 'counts' })
    expect(w.get('[data-test="source-test"]').attributes('data-tone')).toBe('warning')
    expect(w.text()).toContain('none of the values')
  })

  it('names the unit the service sends in a plain box, with no divide box and no menu', async () => {
    const { w, model } = mountForm({ form: { name: 'jellyfin', url: 'http://192.168.50.10:8096', reads: [{ name: 'movies', from: '', path: '/m', about: '', fields: [{ label: 'Runtime', path: 'Items[*].RunTimeTicks', unit: '' }] }] } })
    expect(w.find('[data-test="source-field-divide"]').exists()).toBe(false)
    expect(w.find('select').exists()).toBe(false)
    expect(w.get('[data-test="source-unit-hint"]').text()).toContain('ticks')
    await w.get('[data-test="source-field-unit"]').setValue('ticks')
    expect(model.value.reads[0]!.fields[0]).toEqual({ label: 'Runtime', path: 'Items[*].RunTimeTicks', unit: 'ticks' })
  })
})
