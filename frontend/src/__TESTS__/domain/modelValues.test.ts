import { describe, expect, it } from 'vitest'
import { decidedRows, defaultsLine, valuesSummary } from '../../domain/modelValues'
import type { ModelValues } from '../../types/modelTune'

const VALUES: ModelValues = {
  model: 'Qwen', args_from_defaults: false,
  settings: [
    { setting: 'context', in_force: '262144', source: 'file', file: '262144', may_shrink: true },
    { setting: 'temperature', in_force: '0.7', source: 'app', app: '0.7', arguments: '0.2', file: '1', default: '0.80' },
    { setting: 'top_k', in_force: '20', source: 'file', file: '20', default: '40' },
    { setting: 'min_p', in_force: '0.05', source: 'server', default: '0.05' },
    { setting: 'brand_new', in_force: '', source: 'server' },
  ],
}

describe('model values', () => {
  it('names the value that holds, who set it and what the others say', () => {
    const [context, temperature, topK] = decidedRows(VALUES)
    expect(temperature).toEqual({ setting: 'temperature', label: 'Temperature', value: '0.7', from: 'Saved here', others: 'Argument 0.2 · Model file 1 · llama-server 0.80' })
    expect(topK).toMatchObject({ value: '20', from: 'Model file', others: 'llama-server 40' })
    expect(context).toMatchObject({ value: '262144 or less, to fit the free memory', others: '—' })
  })
  it('lists what is left to llama-server, an unknown setting by its id', () => {
    expect(defaultsLine(VALUES)).toBe('Min P 0.05 · brand_new')
  })
  it('counts who decides, and says when the arguments are the engine’s', () => {
    expect(valuesSummary(VALUES)).toBe('Saved here 1 · Model file 2')
    const engine: ModelValues = { ...VALUES, args_from_defaults: true, settings: [{ setting: 'top_p', in_force: '0.9', source: 'arguments', arguments: '0.9' }] }
    expect(valuesSummary(engine)).toBe('Engine argument 1')
    expect(decidedRows(engine)[0]!.from).toBe('Engine argument')
  })
})
