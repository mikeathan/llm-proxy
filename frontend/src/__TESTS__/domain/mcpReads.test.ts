import { describe, expect, it } from 'vitest'
import { blankReadForm, formOfRead, parseArgs, readOfForm, argsTemplate } from '../../domain/mcpReads'

describe('parseArgs', () => {
  it('takes nothing, or one object, and refuses the rest', () => {
    expect(parseArgs('')).toBeUndefined()
    expect(parseArgs('  ')).toBeUndefined()
    expect(parseArgs('{"metric":"cpu"}')).toEqual({ metric: 'cpu' })
    expect(parseArgs('[1]')).toBeNull()
    expect(parseArgs('5')).toBeNull()
    expect(parseArgs('{')).toBeNull()
    expect(parseArgs('null')).toBeNull()
  })
})

describe('readOfForm', () => {
  it('names the first problem, in the order name, tool, arguments', () => {
    expect(readOfForm({ ...blankReadForm(), tool: 'q' })).toEqual({ problem: 'name' })
    expect(readOfForm({ ...blankReadForm(), name: 'Bad Name', tool: 'q' })).toEqual({ problem: 'name' })
    expect(readOfForm({ ...blankReadForm(), name: 'cpu' })).toEqual({ problem: 'tool' })
    expect(readOfForm({ ...blankReadForm('q'), name: 'cpu', argsText: '[1]' })).toEqual({ problem: 'args' })
  })

  it('builds the read, leaving out what is empty', () => {
    expect(readOfForm({ ...blankReadForm('q'), name: 'cpu' })).toEqual({ read: { name: 'cpu', tool: 'q' } })
    const got = readOfForm({ name: 'cpu', tool: 'q', argsText: '{"m":1}', about: ' load ', fields: [{ label: '', path: 'data.cpu', unit: '%' }] })
    expect(got).toEqual({ read: { name: 'cpu', tool: 'q', args: { m: 1 }, about: 'load', fields: [{ label: 'data.cpu', path: 'data.cpu', unit: '%' }] } })
  })

  it('needs no name for a test', () => {
    expect(readOfForm({ ...blankReadForm('q') }, false)).toEqual({ read: { name: 'try', tool: 'q' } })
  })

  it('round-trips a saved read through the form', () => {
    const read = { name: 'cpu', tool: 'q', args: { m: 1 }, about: 'load' }
    expect(readOfForm(formOfRead(read))).toEqual({ read })
  })
})

describe('argsTemplate', () => {
  it('is one JSON object of the required arguments, each with an empty value of its type', () => {
    const text = argsTemplate([
      { name: 'target_name', required: true, type: 'string' },
      { name: 'metrics', required: true, type: 'array' },
      { name: 'limit', required: true, type: 'integer' },
      { name: 'aggregation', type: 'string' },
    ])
    expect(JSON.parse(text)).toEqual({ target_name: '', metrics: [], limit: 0 })
  })

  it('is empty for a tool with no required argument', () => {
    expect(argsTemplate([{ name: 'type', type: 'string' }])).toBe('')
    expect(argsTemplate(undefined)).toBe('')
  })
})
