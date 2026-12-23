import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import LlamaArgsEditor from '../../../components/models/LlamaArgsEditor.vue'
import { fieldByLabel } from '../../helpers/fieldByLabel'
import type { EngineInfo } from '../../../types/llama'

const ENGINE: EngineInfo = {
  binary: '/bin/llama-server', version: '7', options: [
    { flags: ['-c', '--ctx-size'], value: 'N', default: '0', help: 'size of the prompt context', section: 'common' },
    { flags: ['-fa', '--flash-attn'], value: '[on|off|auto]', choices: ['on', 'off', 'auto'], default: 'auto', help: 'flash attention', section: 'common' },
    { flags: ['-lm', '--load-mode'], value: 'MODE', choices: ['none', 'mmap+mlock'], default: 'auto', help: 'loading', section: 'common' },
    { flags: ['--jinja', '--no-jinja'], help: 'use the jinja template engine', section: 'server' },
    { flags: ['--slot-save-path'], value: 'PATH', help: 'path to save slot kv cache', section: 'server' },
  ],
}

function mountEditor(start: string[], engine: EngineInfo | null = ENGINE) {
  const args = ref(start)
  const w = mount(defineComponent({ render: () => h(LlamaArgsEditor, { modelValue: args.value, engine, 'onUpdate:modelValue': (v: string[]) => (args.value = v) }) }), { global: { stubs: { Icon: true } } })
  const button = (name: RegExp) => w.findAll('button').find((b) => name.test(b.text()) || name.test(b.attributes('aria-label') ?? ''))!
  return { w, args, button }
}

describe('LlamaArgsEditor', () => {
  it('changes one field and leaves everything else as it was', async () => {
    const { w, args } = mountEditor(['--odd', 'x', '-c', '4096', '--jinja'], null)
    await fieldByLabel(w, /context size/i).setValue('8192')
    expect(args.value).toEqual(['--odd', 'x', '-c', '8192', '--jinja'])
    await fieldByLabel(w, /context size/i).setValue('')
    expect(args.value).toEqual(['--odd', 'x', '--jinja'])
  })

  it('offers the choices and the default of the installed version, and only the fields it has', async () => {
    const { w, args } = mountEditor([])
    const flash = fieldByLabel(w, /flash attention/i)
    expect(flash.findAll('option').map((o) => o.text())).toEqual(['Default (auto)', 'on', 'off', 'auto'])
    await flash.setValue('on')
    expect(args.value).toEqual(['--flash-attn', 'on'])
    expect(w.text()).not.toContain('CPU threads')
  })

  it('names an argument the installed version refuses, and replaces it when asked', async () => {
    const { w, args, button } = mountEditor(['--mlock', '-c', '1'])
    expect(w.text()).toContain('does not know --mlock')
    expect(args.value).toEqual(['--mlock', '-c', '1'])
    await button(/^use --load-mode/i).trigger('click')
    expect(args.value).toEqual(['--load-mode', 'mmap+mlock', '-c', '1'])
    expect(w.text()).not.toContain('does not know')
  })

  it('finds an option by what it does, adds it, takes its value and removes it', async () => {
    const { w, args, button } = mountEditor(['-c', '1'])
    await w.get('input[type="search"]').setValue('slot kv')
    await w.get('[data-test="found-options"] button').trigger('click')
    expect(args.value).toEqual(['-c', '1', '--slot-save-path'])
    await w.get('[aria-label="Value of --slot-save-path"]').setValue('/tmp/my slots')
    expect(args.value).toEqual(['-c', '1', '--slot-save-path', '/tmp/my slots'])
    await button(/^remove --slot-save-path$/i).trigger('click')
    expect(args.value).toEqual(['-c', '1'])
  })

  it('takes pasted text without rewriting it under the cursor, and follows a change made in a field', async () => {
    const { w, args } = mountEditor([])
    const text = fieldByLabel(w, /all arguments/i)
    await text.setValue(`--ctx-size   4096 --alias 'my model' `)
    expect(args.value).toEqual(['--ctx-size', '4096', '--alias', 'my model'])
    expect((text.element as HTMLTextAreaElement).value).toBe(`--ctx-size   4096 --alias 'my model' `)
    await fieldByLabel(w, /context size/i).setValue('1')
    expect((text.element as HTMLTextAreaElement).value).toBe(`--ctx-size 1\n--alias 'my model'`)
  })

  it('says why the arguments cannot be checked', () => {
    const { w } = mountEditor(['--mlock'], { ...ENGINE, options: [], error: 'missing libfoo.so' })
    expect(w.get('[data-test="no-options"]').text()).toContain('missing libfoo.so')
    expect(w.text()).not.toContain('does not know')
  })
})
