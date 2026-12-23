import { describe, expect, it } from 'vitest'
import { argProblems, argValue, formatArgs, groupArgs, optionDefault, otherArgs, parseArgs, removeArg, searchOptions, setArgValue } from '../../domain/llamaArgs'
import type { LlamaOption } from '../../types/llama'

const option = (flags: string[], value?: string, extra: Partial<LlamaOption> = {}): LlamaOption => ({ flags, value, help: '', section: 'common', ...extra })
const OPTIONS: LlamaOption[] = [
  option(['-c', '--ctx-size'], 'N', { help: 'size of the prompt context' }),
  option(['-n', '--predict', '--n-predict'], 'N'),
  option(['-lm', '--load-mode'], 'MODE', { choices: ['auto', 'none', 'mmap', 'mlock', 'mmap+mlock'], help: 'model loading mode' }),
  option(['--jinja', '--no-jinja']),
  option(['--chat-template-kwargs'], 'STRING'),
  option(['--host'], 'HOST'),
]
const CTX = ['-c', '--ctx-size']

describe('reading and writing arguments as text', () => {
  it.each([
    ['--ctx-size 4096  --jinja\n', ['--ctx-size', '4096', '--jinja']],
    [`--chat-template-kwargs '{"reasoning_effort":"low"}'`, ['--chat-template-kwargs', '{"reasoning_effort":"low"}']],
    [String.raw`-a "my \"best\" model"`, ['-a', 'my "best" model']],
    [String.raw`-a my\ model`, ['-a', 'my model']],
    [`-a ''`, ['-a', '']],
    ['--ctx-size 4096 \\\n  --jinja', ['--ctx-size', '4096', '--jinja']],
    [String.raw`-md C:\models\a.gguf`, ['-md', String.raw`C:\models\a.gguf`]],
  ])('reads %s', (text, args) => expect(parseArgs(text)).toEqual(args))

  it.each([
    [['--ctx-size', '4096', '--jinja']],
    [['--chat-template-kwargs', '{"reasoning_effort":"low"}']],
    [['--chat-template-kwargs', String.raw`"{\"reasoning_effort\":\"low\"}"`]],
    [['-a', "it's \"mine\""]],
    [['-a', '', '-n', '-1']],
    [['-a', 'two\nlines']],
    [['-md', String.raw`C:\models\a.gguf`]],
    [['-a', String.raw`ends with \ `]],
  ])('gives back what it wrote: %j', (args) => expect(parseArgs(formatArgs(args))).toEqual(args))

  it('writes one flag on each line', () => {
    expect(formatArgs(['--ctx-size', '4096', '--jinja', '-n', '-1'])).toBe('--ctx-size 4096\n--jinja\n-n -1')
  })
})

describe('one argument', () => {
  it('reads a value under any spelling, the last one winning as in llama-server', () => {
    expect(argValue(['-c', '1', '--ctx-size', '2'], CTX)).toBe('2')
    expect(argValue(['--jinja'], CTX)).toBe('')
  })
  it('changes the value in place, keeping the spelling, the order and what it does not know', () => {
    expect(setArgValue(['--odd', 'x', '-c', '1', '--jinja'], CTX, '8')).toEqual(['--odd', 'x', '-c', '8', '--jinja'])
  })
  it('adds a missing one, and removes every copy when cleared', () => {
    expect(setArgValue(['--jinja'], CTX, '8')).toEqual(['--jinja', '--ctx-size', '8'])
    expect(setArgValue(['-c', '1', '--jinja', '--ctx-size', '2'], CTX, ' ')).toEqual(['--jinja'])
    expect(setArgValue(['-c', '1', '--jinja', '--ctx-size', '2'], CTX, '3')).toEqual(['--jinja', '--ctx-size', '3'])
  })
  it('keeps a negative number with its flag', () => {
    expect(groupArgs(['-n', '-1', '--jinja'])).toEqual([{ flag: '-n', values: ['-1'] }, { flag: '--jinja', values: [] }])
  })
  it('lists and removes the ones that have no field of their own', () => {
    const args = ['-c', '1', '--jinja', '-n', '-1']
    const rest = otherArgs(args, [{ flags: CTX, label: '', hint: '' }])
    expect(rest.map((r) => r.arg.flag)).toEqual(['--jinja', '-n'])
    expect(removeArg(args, rest[0]!.index)).toEqual(['-c', '1', '-n', '-1'])
  })
})

describe('what would stop the model or not do what it says', () => {
  const first = (args: string[], options = OPTIONS) => argProblems(args, options)[0]

  it('is quiet about good arguments', () => {
    expect(argProblems(['-c', '4096', '--no-jinja', '-lm', 'none', '--chat-template-kwargs', '{"a":1}'], OPTIONS)).toEqual([])
  })
  it('offers the new spelling of arguments llama-server dropped', () => {
    expect(first(['--mlock', '-c', '1'])!.fix!.args).toEqual(['--load-mode', 'mmap+mlock', '-c', '1'])
    expect(first(['-c', '1', '--no-mmap'])!.fix!.args).toEqual(['-c', '1', '--load-mode', 'none'])
  })
  it('splits --flag=value, which llama-server refuses', () => {
    expect(first(['--ctx-size=4096'])!.fix!.args).toEqual(['--ctx-size', '4096'])
  })
  it('names an unknown argument only when the installed options are known', () => {
    expect(first(['--no-such', '5'])).toMatchObject({ fix: { args: [] } })
    expect(argProblems(['--no-such', '--mlock'], [])).toEqual([])
  })
  it('refuses what the app sets itself, whatever is known about the program', () => {
    expect(first(['--host', '0.0.0.0', '-c', '1'], [])!.fix!.args).toEqual(['-c', '1'])
    expect(argProblems(['--host', '0.0.0.0'], OPTIONS)).toHaveLength(1)
  })
  it('sees quote marks that were saved as part of the value', () => {
    expect(first(['--chat-template-kwargs', String.raw`"{\"reasoning_effort\":\"low\"}"`])!.fix!.args).toEqual(['--chat-template-kwargs', '{"reasoning_effort":"low"}'])
    expect(first(['--chat-template-kwargs', `'{"a":1}'`], [])!.fix!.args).toEqual(['--chat-template-kwargs', '{"a":1}'])
  })
  it('sees a repeated argument, a missing value and a stray word', () => {
    expect(first(['-c', '1', '--ctx-size', '2'])!.fix!.args).toEqual(['--ctx-size', '2'])
    expect(first(['-c', '--jinja'])!.message).toContain('needs a value')
    expect(first(['llama-server', '-c', '1'])!.fix!.args).toEqual(['-c', '1'])
    expect(first(['--jinja', 'yes'])!.fix!.args).toEqual(['--jinja'])
  })
})

describe('finding an option to add', () => {
  it.each([['-1, -1 = auto', 'auto'], ['0, 0 = loaded from model', 'loaded from model'], ['0.10, 1.0 = disabled', '0.10, 1.0 = disabled'], ['f16', 'f16']])('reads the default %s as %s', (given, shown) => {
    expect(optionDefault(option(['-x'], 'N', { default: given }))).toBe(shown)
  })
  it('matches flags before descriptions and leaves out what is set, managed or has a field', () => {
    expect(searchOptions(OPTIONS, 'mode', [], []).map((o) => o.flags[0])).toEqual(['-lm'])
    expect(searchOptions(OPTIONS, 'mode', ['-lm', 'none'], [])).toEqual([])
    expect(searchOptions(OPTIONS, 'host', [], [])).toEqual([])
    expect(searchOptions(OPTIONS, 'context', [], [{ flags: CTX, label: '', hint: '' }])).toEqual([])
    expect(searchOptions(OPTIONS, ' ', [], [])).toEqual([])
  })
})
